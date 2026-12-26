package dispatch

import (
	"testing"

	"github.com/gexec/gexec/pkg/model"
	"github.com/stretchr/testify/require"
)

func TestDispatchSubject(t *testing.T) {
	require.NotEqual(t, dispatchSubject("a"), dispatchSubject("b"))
	require.Contains(t, dispatchSubject("runner1"), "runner1")
}

func TestBuildCredentialSpec(t *testing.T) {
	require.Nil(t, buildCredentialSpec(nil))
	require.Nil(t, buildCredentialSpec(&model.Credential{Kind: "empty"}))

	shell := buildCredentialSpec(&model.Credential{
		Kind: "shell",
		Shell: model.CredentialShell{
			Username:   "root",
			Password:   "pw",
			PrivateKey: "key",
		},
	})
	require.Equal(t, &CredentialSpec{Kind: "shell", Username: "root", Password: "pw", PrivateKey: "key"}, shell)

	login := buildCredentialSpec(&model.Credential{
		Kind:  "login",
		Login: model.CredentialLogin{Username: "u", Password: "p"},
	})
	require.Equal(t, &CredentialSpec{Kind: "login", Username: "u", Password: "p"}, login)
}

func TestBuildRepositoryAndInventorySpec(t *testing.T) {
	require.Nil(t, buildRepositorySpec(nil))
	require.Nil(t, buildInventorySpec(nil))

	repo := buildRepositorySpec(&model.Repository{URL: "https://x/y.git", Branch: "main"})
	require.Equal(t, "https://x/y.git", repo.URL)
	require.Equal(t, "main", repo.Branch)
	require.Nil(t, repo.Credential)

	inv := buildInventorySpec(&model.Inventory{
		Kind:       "static",
		Content:    "[all]\nhost",
		Credential: &model.Credential{Kind: "login", Login: model.CredentialLogin{Username: "u"}},
	})
	require.Equal(t, "static", inv.Kind)
	require.Equal(t, "u", inv.Credential.Username)
	require.Nil(t, inv.Become)
}

func TestBuildEnvironmentSpec(t *testing.T) {
	require.Nil(t, buildEnvironmentSpec(nil))

	spec := buildEnvironmentSpec(&model.Environment{
		Secrets: []*model.EnvironmentSecret{{Kind: "env", Name: "TOKEN", Content: "s3cret"}},
		Values: []*model.EnvironmentValue{
			{Kind: "var", Name: "region", Content: "eu"},
			{Kind: "env", Name: "TOKEN", Content: "override"},
			{Kind: "other", Name: "ignored", Content: "x"},
		},
	})

	require.Equal(t, map[string]string{"region": "eu"}, spec.Vars)
	require.Equal(t, map[string]string{"TOKEN": "override"}, spec.Env, "values are applied after secrets")
}

func TestBuildVaultSpecs(t *testing.T) {
	require.Empty(t, buildVaultSpecs(nil))

	specs := buildVaultSpecs([]*model.TemplateVault{
		{
			Name: "a",
			Kind: "password",
			Credential: &model.Credential{
				Kind:  "login",
				Login: model.CredentialLogin{Password: "loginpw"},
			},
		},
		{
			Name: "b",
			Kind: "password",
			Credential: &model.Credential{
				Kind:  "shell",
				Shell: model.CredentialShell{Password: "shellpw"},
			},
		},
		{Name: "c", Kind: "password"},
		{Name: "d", Kind: "script", Script: "echo hi"},
	})

	require.Len(t, specs, 4)
	require.Equal(t, "loginpw", specs[0].Password)
	require.Equal(t, "shellpw", specs[1].Password)
	require.Empty(t, specs[2].Password)
	require.Equal(t, "echo hi", specs[3].Script)
}
