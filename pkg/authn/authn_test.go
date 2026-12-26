package authn

import (
	"testing"

	"github.com/gexec/gexec/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Several providers are active at once.
func TestNewLoadsSeveralProviders(t *testing.T) {
	identity, err := New(WithProviders([]config.AuthProvider{
		{Driver: "github", Name: "one", ClientID: "id-one", ClientSecret: "secret-one"},
		{Driver: "gitlab", Name: "two", ClientID: "id-two", ClientSecret: "secret-two"},
	}))
	require.NoError(t, err)
	require.Len(t, identity.Providers, 2)

	assert.Equal(t, "secret-one", identity.Providers["one"].Config.ClientSecret)
	assert.Equal(t, "secret-two", identity.Providers["two"].Config.ClientSecret)
}

func TestNewRejectsInvalidProviders(t *testing.T) {
	_, err := New(WithProviders([]config.AuthProvider{{Driver: "nope", Name: "x"}}))
	assert.Error(t, err)
}

func TestNewWithoutProviders(t *testing.T) {
	identity, err := New()
	require.NoError(t, err)
	assert.Empty(t, identity.Providers)
}
