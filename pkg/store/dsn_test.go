package store

import (
	"testing"

	"github.com/gexec/gexec/pkg/config"
	"github.com/stretchr/testify/require"
)

func TestMariaDBDefaultsToUTC(t *testing.T) {
	for name, tc := range map[string]struct {
		options map[string]string
		loc     string
	}{
		"default":  {nil, "UTC"},
		"explicit": {map[string]string{"loc": "Europe/Berlin"}, "Europe/Berlin"},
	} {
		t.Run(name, func(t *testing.T) {
			storage, err := NewStore(
				config.Database{Driver: "mariadb", Address: "db", Name: "gexec", Username: "u", Options: tc.options},
				config.Scim{},
				config.Encrypt{},
				nil,
				nil,
				nil,
			)
			require.NoError(t, err)
			require.Equal(t, tc.loc, storage.meta.Get("loc"))
			require.Equal(t, "True", storage.meta.Get("parseTime"))
		})
	}
}
