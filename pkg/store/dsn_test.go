package store

import (
	"context"
	"errors"
	"testing"

	"github.com/gexec/gexec/pkg/authz"
	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/model"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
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

func TestListingFailsWhenTheAuthorizationBackendFails(t *testing.T) {
	ctrl := gomock.NewController(t)
	checker := authz.NewMockChecker(ctrl)
	checker.EXPECT().ListObjects(gomock.Any(), gomock.Any(), gomock.Any(), "project").Return(nil, errors.New("down")).Times(2)

	storage := newDemoStore(t)
	storage.authz = checker

	scoped := storage.WithPrincipal(&model.User{ID: "member"})

	_, _, err := scoped.Projects.List(context.Background(), model.ListParams{})
	require.ErrorIs(t, err, authz.ErrUndecidable)

	_, _, err = scoped.Events.List(context.Background(), "", model.ListParams{})
	require.ErrorIs(t, err, authz.ErrUndecidable)
}
