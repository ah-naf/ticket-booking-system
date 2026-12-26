package nginx_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/docker/docker/api/types/container"
	"github.com/testcontainers/testcontainers-go"
	tcexec "github.com/testcontainers/testcontainers-go/exec"
	"github.com/testcontainers/testcontainers-go/wait"
)

const image = "nginxinc/nginx-unprivileged:1.27-alpine"

// hostIP is the address a container uses to reach this machine. Docker's host-gateway name can
// resolve to an IPv6 address too, which makes nginx treat one name as two peers.
var hostIP = sync.OnceValues(func() (string, error) {
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image: image,
			HostConfigModifier: func(hc *container.HostConfig) {
				hc.ExtraHosts = append(hc.ExtraHosts, "upstream.test:host-gateway")
			},
		},
		Started: true,
	})
	if err != nil {
		return "", err
	}
	defer c.Terminate(ctx)
	r, err := c.CopyFileFromContainer(ctx, "/etc/hosts")
	if err != nil {
		return "", err
	}
	b, _ := io.ReadAll(r)
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) == 2 && f[1] == "upstream.test" && !strings.Contains(f[0], ":") {
			return f[0], nil
		}
	}
	return "", errors.New("no IPv4 host-gateway address in /etc/hosts")
})

func hostIPv4(t *testing.T) string {
	t.Helper()
	ip, err := hostIP()
	if err != nil {
		t.Fatal(err)
	}
	return ip
}

type seen struct {
	Method, URI string
	Header      http.Header
}

type upstream struct {
	srv  *httptest.Server
	host string
	mu   sync.Mutex
	seen []seen
}

// newUpstream listens on all interfaces so the nginx container can reach it through the host.
func newUpstream(t *testing.T, h http.HandlerFunc) *upstream {
	t.Helper()
	u := &upstream{host: hostIPv4(t)}
	u.srv = httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u.mu.Lock()
		u.seen = append(u.seen, seen{r.Method, r.RequestURI, r.Header.Clone()})
		u.mu.Unlock()
		h(w, r)
	}))
	l, err := net.Listen("tcp", "0.0.0.0:0")
	if err != nil {
		t.Fatal(err)
	}
	u.srv.Listener.Close()
	u.srv.Listener = l
	u.srv.Start()
	t.Cleanup(u.srv.Close)
	return u
}

func named(t *testing.T, name string) *upstream {
	return newUpstream(t, func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, name) })
}

func hang(t *testing.T) *upstream {
	return newUpstream(t, func(w http.ResponseWriter, r *http.Request) { <-r.Context().Done() })
}

func (u *upstream) addr() string {
	_, port, _ := net.SplitHostPort(u.srv.Listener.Addr().String())
	return u.host + ":" + port
}

func (u *upstream) hits() []seen {
	u.mu.Lock()
	defer u.mu.Unlock()
	return append([]seen(nil), u.seen...)
}

func deadAddr(t *testing.T) string {
	t.Helper()
	u := named(t, "dead")
	a := u.addr()
	u.srv.Close()
	return a
}

type gateway struct {
	url string
	c   testcontainers.Container
}

func startGateway(t *testing.T, env map[string]string) *gateway {
	t.Helper()
	ctx := context.Background()
	e := map[string]string{"RATE_LIMIT_RPS": "1000", "RATE_LIMIT_BURST": "1000"}
	for k, v := range env {
		e[k] = v
	}
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        image,
			ExposedPorts: []string{"8080/tcp"},
			Env:          e,
			Files: []testcontainers.ContainerFile{
				{HostFilePath: "default.conf.template", ContainerFilePath: "/etc/nginx/templates/default.conf.template", FileMode: 0o644},
				{HostFilePath: "16-gateway.envsh", ContainerFilePath: "/docker-entrypoint.d/16-gateway.envsh", FileMode: 0o755},
			},
			WaitingFor: wait.ForHTTP("/healthz").WithPort("8080/tcp").WithStartupTimeout(60 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Terminate(ctx) })
	host, err := c.Host(ctx)
	if err != nil {
		t.Fatal(err)
	}
	port, err := c.MappedPort(ctx, "8080/tcp")
	if err != nil {
		t.Fatal(err)
	}
	return &gateway{url: "http://" + host + ":" + port.Port(), c: c}
}

var client = &http.Client{
	Timeout:       15 * time.Second,
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

func (g *gateway) do(t *testing.T, method, path string, headers map[string]string) (*http.Response, string) {
	t.Helper()
	req, err := http.NewRequest(method, g.url+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	b, _ := io.ReadAll(resp.Body)
	return resp, string(b)
}

func errorCode(t *testing.T, body string) string {
	t.Helper()
	var e struct {
		Error struct{ Code, Message string }
	}
	if err := json.Unmarshal([]byte(body), &e); err != nil || e.Error.Code == "" || e.Error.Message == "" {
		t.Fatalf("not the standard error shape: %q", body)
	}
	return e.Error.Code
}

func TestRoutes(t *testing.T) {
	ups := map[string]*upstream{}
	env := map[string]string{}
	for name, key := range map[string]string{"event": "EVENT_ADDRS", "booking": "BOOKING_ADDRS", "search": "SEARCH_ADDRS", "payment": "PAYMENT_ADDRS", "waitingroom": "WAITINGROOM_ADDRS"} {
		ups[name] = named(t, name)
		env[key] = ups[name].addr()
	}
	gw := startGateway(t, env)

	routed := []struct{ method, path, want string }{
		{"GET", "/events/1", "event"},
		{"POST", "/events", "event"},
		{"PUT", "/events/1", "event"},
		{"GET", "/events/1/seats", "booking"},
		{"POST", "/holds", "booking"},
		{"DELETE", "/holds/A12", "booking"},
		{"POST", "/bookings", "booking"},
		{"GET", "/bookings/9", "booking"},
		{"POST", "/queue/1/join", "waitingroom"},
		{"GET", "/queue/1/status", "waitingroom"},
		{"GET", "/search?q=rock", "search"},
		{"POST", "/webhooks/stripe", "payment"},
	}
	for _, c := range routed {
		t.Run(c.method+" "+c.path, func(t *testing.T) {
			resp, body := gw.do(t, c.method, c.path, nil)
			if resp.StatusCode != 200 || body != c.want {
				t.Fatalf("got %d %q, want 200 %q", resp.StatusCode, body, c.want)
			}
			h := ups[c.want].hits()
			if got := h[len(h)-1].URI; got != c.path {
				t.Fatalf("upstream saw %q, want %q", got, c.path)
			}
		})
	}

	// Never reach an upstream: unknown paths, near misses, and every spelling of /internal.
	notFound := []struct{ method, path string }{
		{"GET", "/"},
		{"GET", "/nope"},
		{"GET", "/eventsfoo"},
		{"GET", "/holdsfoo"},
		{"GET", "/bookingsfoo"},
		{"GET", "/search/x"},
		{"GET", "/webhooks"},
		{"POST", "/webhooks/stripe/x"},
		{"GET", "/internal"},
		{"GET", "/internal/events"},
		{"GET", "/internal/queue/1/enabled"},
		{"POST", "/internal/payments"},
		{"GET", "//internal/events"},
		{"GET", "/events/../internal/events"},
		{"GET", "/events/%2e%2e/internal/events"},
		{"GET", "/events/..%2finternal/events"},
	}
	before := 0
	for _, u := range ups {
		before += len(u.hits())
	}
	for _, c := range notFound {
		t.Run("404 "+c.method+" "+c.path, func(t *testing.T) {
			resp, body := gw.do(t, c.method, c.path, nil)
			if resp.StatusCode != 404 || errorCode(t, body) != "not_found" {
				t.Fatalf("got %d %q", resp.StatusCode, body)
			}
			if ct := resp.Header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
				t.Fatalf("content-type %q", ct)
			}
		})
	}
	after := 0
	for _, u := range ups {
		after += len(u.hits())
	}
	if after != before {
		t.Fatalf("%d request(s) reached an upstream", after-before)
	}
}

func TestHealthzAnsweredByNginx(t *testing.T) {
	gw := startGateway(t, nil)
	resp, body := gw.do(t, "GET", "/healthz", nil)
	if resp.StatusCode != 200 || body != `{"status":"ok"}` {
		t.Fatalf("got %d %q", resp.StatusCode, body)
	}
}

func TestRequestID(t *testing.T) {
	up := newUpstream(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Request-Id", "from-upstream")
	})
	gw := startGateway(t, map[string]string{"EVENT_ADDRS": up.addr()})
	generated := regexp.MustCompile(`^[0-9a-f]{32}$`)

	cases := []struct {
		name, in string
		keep     bool
	}{
		{"kept", "abc-123_X.9", true},
		{"generated when missing", "", false},
		{"generated when junk", "has spaces;and<junk>", false},
		{"generated when too long", strings.Repeat("a", 129), false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h := map[string]string{}
			if c.in != "" {
				h["X-Request-Id"] = c.in
			}
			resp, _ := gw.do(t, "GET", "/events/1", h)
			got := resp.Header.Values("X-Request-Id")
			if len(got) != 1 {
				t.Fatalf("response has %d X-Request-Id headers: %v", len(got), got)
			}
			hits := up.hits()
			if sent := hits[len(hits)-1].Header.Get("X-Request-Id"); sent != got[0] {
				t.Fatalf("upstream saw %q, client got %q", sent, got[0])
			}
			if c.keep && got[0] != c.in || !c.keep && !generated.MatchString(got[0]) {
				t.Fatalf("id %q", got[0])
			}
		})
	}

	t.Run("on answers nginx makes itself", func(t *testing.T) {
		for _, p := range []string{"/healthz", "/nope"} {
			resp, _ := gw.do(t, "GET", p, map[string]string{"X-Request-Id": "mine"})
			if got := resp.Header.Values("X-Request-Id"); len(got) != 1 || got[0] != "mine" {
				t.Fatalf("%s: %v", p, got)
			}
		}
	})
}

func TestClientIP(t *testing.T) {
	const spoofed = "203.0.113.7"
	cases := []struct {
		name, trusted string
		believed      bool
	}{
		{"no trusted proxies", "", false},
		{"peer outside trusted range", "192.0.2.0/24", false},
		{"peer inside trusted range", "192.0.2.0/24, 0.0.0.0/0", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			up := named(t, "ok")
			gw := startGateway(t, map[string]string{"EVENT_ADDRS": up.addr(), "TRUSTED_PROXIES": c.trusted})
			gw.do(t, "GET", "/events/1", map[string]string{"X-Forwarded-For": spoofed})
			h := up.hits()[0].Header
			real, fwd := h.Get("X-Real-IP"), h.Get("X-Forwarded-For")
			if real == "" || real != fwd {
				t.Fatalf("X-Real-IP %q, X-Forwarded-For %q", real, fwd)
			}
			if (real == spoofed) != c.believed {
				t.Fatalf("client IP %q, believed spoofed header = %v, want %v", real, real == spoofed, c.believed)
			}
		})
	}
}

func TestUpstreamDown(t *testing.T) {
	gw := startGateway(t, map[string]string{"EVENT_ADDRS": deadAddr(t)})
	for _, path := range []string{"/events/1", "/search?q=x"} { // refused, and a placeholder that was never set
		resp, body := gw.do(t, "GET", path, nil)
		if resp.StatusCode != 502 || errorCode(t, body) != "bad_gateway" {
			t.Fatalf("%s: got %d %q", path, resp.StatusCode, body)
		}
	}
}

func TestUpstreamTimeout(t *testing.T) {
	gw := startGateway(t, map[string]string{"EVENT_ADDRS": hang(t).addr(), "PROXY_READ_TIMEOUT": "1s"})
	start := time.Now()
	resp, body := gw.do(t, "GET", "/events/1", nil)
	if resp.StatusCode != 504 || errorCode(t, body) != "gateway_timeout" {
		t.Fatalf("got %d %q", resp.StatusCode, body)
	}
	if d := time.Since(start); d > 5*time.Second {
		t.Fatalf("took %s, read timeout not applied", d)
	}
}

func TestPostIsNotRetried(t *testing.T) {
	bookA, bookB := hang(t), hang(t)
	evA, evB := hang(t), hang(t)
	gw := startGateway(t, map[string]string{
		"BOOKING_ADDRS":      bookA.addr() + "," + bookB.addr(),
		"EVENT_ADDRS":        evA.addr() + " " + evB.addr(),
		"PROXY_READ_TIMEOUT": "1s",
	})

	if resp, _ := gw.do(t, "POST", "/bookings", nil); resp.StatusCode != 504 {
		t.Fatalf("POST got %d", resp.StatusCode)
	}
	if n := len(bookA.hits()) + len(bookB.hits()); n != 1 {
		t.Fatalf("POST reached %d instances, want 1", n)
	}

	// Control: the same failure on a GET is retried on the other instance.
	if resp, _ := gw.do(t, "GET", "/events/1", nil); resp.StatusCode != 504 {
		t.Fatalf("GET got %d", resp.StatusCode)
	}
	if n := len(evA.hits()) + len(evB.hits()); n != 2 {
		t.Fatalf("GET reached %d instances, want 2", n)
	}
}

func TestMultipleAddressesShareLoad(t *testing.T) {
	a, b := named(t, "a"), named(t, "b")
	gw := startGateway(t, map[string]string{"EVENT_ADDRS": a.addr() + "," + b.addr()})
	for i := 0; i < 10; i++ {
		gw.do(t, "GET", "/events/1", nil)
	}
	if len(a.hits()) == 0 || len(b.hits()) == 0 {
		t.Fatalf("a=%d b=%d", len(a.hits()), len(b.hits()))
	}
}

func TestDeadInstanceDoesNotFailRequests(t *testing.T) {
	live := named(t, "live")
	gw := startGateway(t, map[string]string{"EVENT_ADDRS": deadAddr(t) + "," + live.addr()})
	for i := 0; i < 10; i++ {
		if resp, _ := gw.do(t, "GET", "/events/1", nil); resp.StatusCode != 200 {
			t.Fatalf("request %d got %d", i, resp.StatusCode)
		}
	}
	if n := len(live.hits()); n != 10 {
		t.Fatalf("live instance served %d, want 10", n)
	}
}

func TestRenderedConfig(t *testing.T) {
	gw := startGateway(t, map[string]string{
		"EVENT_ADDRS":     "10.0.0.1:8081,10.0.0.2:8081",
		"TRUSTED_PROXIES": "10.0.0.0/16,fd00::/8",
		"MAX_FAILS":       "3",
	})
	run := func(cmd ...string) string {
		code, r, err := gw.c.Exec(context.Background(), cmd, tcexec.Multiplexed())
		if err != nil {
			t.Fatal(err)
		}
		out, _ := io.ReadAll(r)
		if code != 0 {
			t.Fatalf("%v exited %d: %s", cmd, code, out)
		}
		return string(out)
	}
	run("nginx", "-t")
	dump := run("nginx", "-T")
	for _, want := range []string{"server 10.0.0.1:8081 max_fails=3 fail_timeout=10s;", "server 10.0.0.2:8081 max_fails=3", "set_real_ip_from 10.0.0.0/16;", "set_real_ip_from fd00::/8;", "zone=perip:10m rate=1000r/s;"} {
		if !strings.Contains(dump, want) {
			t.Errorf("rendered config lacks %q", want)
		}
	}
}

func TestRateLimit(t *testing.T) {
	up := named(t, "ok")
	gw := startGateway(t, map[string]string{"EVENT_ADDRS": up.addr(), "RATE_LIMIT_RPS": "1", "RATE_LIMIT_BURST": "2"})

	for i := 0; i < 3; i++ { // 1 + burst of 2
		if resp, _ := gw.do(t, "GET", "/events/1", nil); resp.StatusCode != 200 {
			t.Fatalf("request %d got %d", i, resp.StatusCode)
		}
	}
	resp, body := gw.do(t, "GET", "/events/1", nil)
	if resp.StatusCode != 429 || errorCode(t, body) != "rate_limited" {
		t.Fatalf("got %d %q", resp.StatusCode, body)
	}
	if resp.Header.Get("Retry-After") == "" {
		t.Fatal("no Retry-After")
	}
	if got := resp.Header.Values("X-Request-Id"); len(got) != 1 {
		t.Fatalf("X-Request-Id: %v", got)
	}
	if n := len(up.hits()); n != 3 {
		t.Fatalf("upstream saw %d, want 3", n)
	}

	if resp, _ := gw.do(t, "GET", "/healthz", nil); resp.StatusCode != 200 {
		t.Fatalf("healthz limited: %d", resp.StatusCode)
	}

	time.Sleep(1500 * time.Millisecond)
	if resp, _ := gw.do(t, "GET", "/events/1", nil); resp.StatusCode != 200 {
		t.Fatalf("after wait got %d", resp.StatusCode)
	}
}

func TestRateLimitKey(t *testing.T) {
	cases := []struct {
		name, trusted string
		shared        bool
	}{
		{"trusted peer: each client IP has its own bucket", "0.0.0.0/0", false},
		{"untrusted peer: spoofed header shares the socket IP bucket", "", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			gw := startGateway(t, map[string]string{"RATE_LIMIT_RPS": "1", "RATE_LIMIT_BURST": "1", "TRUSTED_PROXIES": c.trusted})
			for i := 0; i < 3; i++ { // exhaust the first IP: 1 + burst of 1, then 429
				gw.do(t, "GET", "/events/1", map[string]string{"X-Forwarded-For": "198.51.100.1"})
			}
			resp, _ := gw.do(t, "GET", "/events/1", map[string]string{"X-Forwarded-For": "198.51.100.2"})
			if (resp.StatusCode == 429) != c.shared {
				t.Fatalf("second IP got %d, shared bucket = %v", resp.StatusCode, c.shared)
			}
		})
	}
}
