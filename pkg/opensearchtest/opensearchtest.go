// Package opensearchtest gives tests a throwaway OpenSearch node. It needs Docker.
package opensearchtest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/wait"
)

var (
	once sync.Once
	url  string
	err  error
)

// URL returns the address of one node that all tests in the process share, starting it on first use.
// Starting takes about 20 seconds, so tests must clean up the indexes they create. The testcontainers
// reaper removes the container when the test binary exits.
func URL(t *testing.T) string {
	t.Helper()
	once.Do(func() { url, err = start() })
	if err != nil {
		t.Fatal(err)
	}
	return url
}

func start() (string, error) {
	ctx := context.Background()
	c, err := testcontainers.GenericContainer(ctx, testcontainers.GenericContainerRequest{
		ContainerRequest: testcontainers.ContainerRequest{
			Image:        "opensearchproject/opensearch:2.19.3",
			ExposedPorts: []string{"9200/tcp"},
			Env: map[string]string{
				"discovery.type":          "single-node",
				"DISABLE_SECURITY_PLUGIN": "true",
				"OPENSEARCH_JAVA_OPTS":    "-Xms512m -Xmx512m",
			},
			WaitingFor: wait.ForHTTP("/_cluster/health?wait_for_status=yellow&timeout=5s").WithPort("9200/tcp").WithStartupTimeout(120 * time.Second),
		},
		Started: true,
	})
	if err != nil {
		return "", err
	}
	return c.PortEndpoint(ctx, "9200/tcp", "http")
}
