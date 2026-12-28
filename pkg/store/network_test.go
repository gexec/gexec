package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gexec/gexec/pkg/config"
	"github.com/stretchr/testify/require"
)

// networkDatabase reads the database of a throwaway container from the
// settings that `mise run test:container up postgres` or `up mariadb` prints.
// Without an address the networked tests are skipped.
func networkDatabase(t *testing.T) config.Database {
	t.Helper()

	address := os.Getenv("GEXEC_DATABASE_ADDRESS")

	if address == "" {
		t.Skip("GEXEC_DATABASE_ADDRESS is not set, no database container to test against")
	}

	options := map[string]string{}

	for _, pair := range strings.Split(os.Getenv("GEXEC_DATABASE_OPTIONS"), ",") {
		if key, value, ok := strings.Cut(pair, "="); ok {
			options[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}

	return config.Database{
		Driver:   os.Getenv("GEXEC_DATABASE_DRIVER"),
		Address:  address,
		Port:     os.Getenv("GEXEC_DATABASE_PORT"),
		Username: os.Getenv("GEXEC_DATABASE_USERNAME"),
		Password: os.Getenv("GEXEC_DATABASE_PASSWORD"),
		Name:     os.Getenv("GEXEC_DATABASE_NAME"),
		Options:  options,
	}
}

func TestMigrationsRoundTripOnTheNetworkedDatabase(t *testing.T) {
	migrationsRoundTrip(t, networkDatabase(t))
}

func TestMigrationsRoundTripOnSQLite(t *testing.T) {
	migrationsRoundTrip(t, config.Database{
		Driver:  "sqlite3",
		Name:    filepath.Join(t.TempDir(), "gexec.sqlite3"),
		Options: map[string]string{"_pragma": "journal_mode(DELETE)"},
	})
}

// migrationsRoundTrip migrates up, rolls back to nothing and migrates up again.
func migrationsRoundTrip(t *testing.T, database config.Database) {
	t.Helper()

	ctx := context.Background()

	storage, err := NewStore(
		database,
		config.Scim{},
		config.Encrypt{Passphrase: "0123456789abcdef0123456789abcdef"},
		nil,
		nil,
		nil,
	)
	require.NoError(t, err)

	_, err = storage.Open()
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = storage.Close() })

	rollbackAll := func() int {
		rolled := 0

		for {
			group, err := storage.Rollback(ctx)
			require.NoError(t, err)

			if group.IsZero() {
				return rolled
			}

			rolled += len(group.Migrations)
		}
	}

	// A database that an earlier run left migrated starts empty again.
	rollbackAll()

	group, err := storage.Migrate(ctx)
	require.NoError(t, err)
	require.False(t, group.IsZero(), "an empty database has something to migrate")

	rolled := rollbackAll()
	require.NotZero(t, rolled)

	group, err = storage.Migrate(ctx)
	require.NoError(t, err)
	require.Len(t, group.Migrations, rolled, "everything that was rolled back is migrated again")
}
