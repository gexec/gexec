package migrations

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// Identifiers are ULIDs with 26 characters, a column of the previous width
// would reject them on databases enforcing the length.
func TestMigrationsUseColumnsWideEnoughForULIDs(t *testing.T) {
	files, err := filepath.Glob("*.go")
	require.NoError(t, err)
	require.NotEmpty(t, files)

	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}

		content, err := os.ReadFile(file)
		require.NoError(t, err)

		require.False(t, strings.Contains(string(content), "varchar(20)"), "%s still has a 20 character column", file)
	}
}
