//go:build authz

package authz

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"os"
	"strings"
	"testing"

	"github.com/gexec/gexec/pkg/config"
	"github.com/stretchr/testify/require"
	"github.com/uptrace/bun/driver/pgdriver"
)

// networkConfig returns the datastore of `task be:test:authz`: a database of
// its own for every test in the PostgreSQL or MariaDB server that the
// GEXEC_AUTHZ_* settings name, since a test expects an empty datastore. The
// user of these settings creates and drops databases. Without GEXEC_TEST_AUTHZ
// the tests use a SQLite file and never a server.
func networkConfig(t *testing.T) (config.Authz, bool) {
	t.Helper()

	if os.Getenv("GEXEC_TEST_AUTHZ") == "" {
		return config.Authz{}, false
	}

	options := map[string]string{}

	for _, pair := range strings.Split(os.Getenv("GEXEC_AUTHZ_OPTIONS"), ",") {
		if key, value, ok := strings.Cut(pair, "="); ok {
			options[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}

	cfg := config.Authz{
		Driver:   os.Getenv("GEXEC_AUTHZ_DRIVER"),
		Address:  os.Getenv("GEXEC_AUTHZ_ADDRESS"),
		Port:     os.Getenv("GEXEC_AUTHZ_PORT"),
		Username: os.Getenv("GEXEC_AUTHZ_USERNAME"),
		Password: os.Getenv("GEXEC_AUTHZ_PASSWORD"),
		Name:     os.Getenv("GEXEC_AUTHZ_NAME"),
		Options:  options,
	}

	engine, uri, err := embeddedDSN(cfg)
	require.NoError(t, err)

	suffix := make([]byte, 8)
	_, err = rand.Read(suffix)
	require.NoError(t, err)

	name := "authz_" + hex.EncodeToString(suffix)

	var (
		admin *sql.DB
		drop  string
	)

	switch engine {
	case "postgres":
		admin = sql.OpenDB(pgdriver.NewConnector(pgdriver.WithDSN(uri)))
		drop = "DROP DATABASE IF EXISTS " + name + " WITH (FORCE)"
	case "mysql":
		admin, err = sql.Open("mysql", uri)
		require.NoError(t, err)

		drop = "DROP DATABASE IF EXISTS " + name
	default:
		require.Failf(t, "the networked authorization tests need a database server", "driver %q", cfg.Driver)
	}

	_, err = admin.ExecContext(t.Context(), "CREATE DATABASE "+name)
	require.NoError(t, err)

	t.Cleanup(func() {
		// The test context is over by now, and so are the connections of the
		// engine unless a test forgot to close it.
		_, _ = admin.Exec(drop)
		_ = admin.Close()
	})

	cfg.Name = name

	return cfg, true
}
