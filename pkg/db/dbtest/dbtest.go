// Package dbtest gives tests a throwaway Postgres built the same way as the local one: init.sh creates the roles
// and schemas. It needs Docker.
package dbtest

import (
	"context"
	"fmt"
	"io/fs"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/testcontainers/testcontainers-go"
	"github.com/testcontainers/testcontainers-go/modules/postgres"
	"github.com/testcontainers/testcontainers-go/wait"

	"ticketbooking/pkg/db"
)

var services = []string{"event", "booking", "payment", "notification"}

// New starts Postgres, applies migrations as the given service's role and returns a pool for that role.
// The container stops when the test ends. migrations is laid out as for db.Migrate.
func New(t *testing.T, service string, migrations fs.FS) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	hostPort := start(t)
	pool, err := db.Open(ctx, url(hostPort, service), service)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := db.Migrate(ctx, pool, migrations); err != nil {
		t.Fatal(err)
	}
	return pool
}

func start(t *testing.T) (hostPort string) {
	t.Helper()
	ctx := context.Background()
	_, file, _, _ := runtime.Caller(0)
	initScript := filepath.Join(filepath.Dir(file), "../../../deploy/docker/postgres/init.sh")
	env := map[string]string{}
	for _, s := range services {
		env[strings.ToUpper(s)+"_DB_PASSWORD"] = s
	}
	c, err := postgres.Run(ctx, "postgres:16",
		postgres.WithDatabase("ticketbooking"),
		postgres.WithInitScripts(initScript),
		testcontainers.WithEnv(env),
		testcontainers.WithWaitStrategy(wait.ForLog("database system is ready to accept connections").WithOccurrence(2).WithStartupTimeout(60*time.Second)),
	)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Terminate(ctx) })
	host, err := c.Host(ctx)
	if err != nil {
		t.Fatal(err)
	}
	port, err := c.MappedPort(ctx, "5432/tcp")
	if err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("%s:%s", host, port.Port())
}

func url(hostPort, service string) string {
	return fmt.Sprintf("postgres://%s:%s@%s/ticketbooking", service, service, hostPort)
}
