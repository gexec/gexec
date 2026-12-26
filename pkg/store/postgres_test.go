package store

import (
	"net/url"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPostgresDSN(t *testing.T) {
	meta := url.Values{"sslmode": []string{"disable"}}

	require.Equal(t,
		"postgres://gexec:gexec@postgres:5432/gexec?sslmode=disable",
		postgresDSN("gexec", "gexec", "postgres", "5432", "gexec", meta),
	)

	require.Equal(t,
		"postgres://gexec@db.example.com:5433/gexec?sslmode=disable",
		postgresDSN("gexec", "", "db.example.com", "5433", "gexec", meta),
		"no password",
	)

	require.Equal(t,
		"postgres://us%2Fer:p%40ss%3Aword%2F@postgres:5432/gexec?sslmode=disable",
		postgresDSN("us/er", "p@ss:word/", "postgres", "5432", "gexec", meta),
		"special characters of credentials are escaped",
	)

	require.Equal(t,
		"postgres://gexec:gexec@[::1]:5432/gexec?sslmode=disable",
		postgresDSN("gexec", "gexec", "::1", "5432", "gexec", meta),
		"IPv6 hosts",
	)
}
