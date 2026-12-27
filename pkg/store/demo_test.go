package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/gexec/gexec/pkg/authz"
	"github.com/gexec/gexec/pkg/config"
	"github.com/gexec/gexec/pkg/model"
	"github.com/oklog/ulid/v2"
	"github.com/stretchr/testify/require"
)

func newDemoStore(t *testing.T) *Store {
	t.Helper()

	dir := t.TempDir()

	checker, err := authz.New(config.Authz{
		Driver:  "sqlite3",
		Name:    filepath.Join(dir, "authz.sqlite3"),
		Options: map[string]string{"_pragma": "journal_mode(DELETE)"},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = checker.Close() })

	storage, err := NewStore(
		config.Database{
			Driver:  "sqlite3",
			Name:    filepath.Join(dir, "gexec.sqlite3"),
			Options: map[string]string{"_pragma": "journal_mode(DELETE)"},
		},
		config.Scim{},
		config.Encrypt{Passphrase: "0123456789abcdef0123456789abcdef"},
		nil,
		checker,
		nil,
	)
	require.NoError(t, err)

	_, err = storage.Open()
	require.NoError(t, err)
	t.Cleanup(func() { _, _ = storage.Close() })

	_, err = storage.Migrate(context.Background())
	require.NoError(t, err)

	return storage
}

func TestDemo(t *testing.T) {
	ctx := context.Background()
	storage := newDemoStore(t)

	require.NoError(t, storage.Admin("admin", "secret", "admin@localhost", config.PasswordPolicyInitial))

	admin, err := storage.Users.Show(ctx, "admin")
	require.NoError(t, err)

	require.NoError(t, storage.Demo(ctx, admin))
	require.ErrorIs(t, storage.Demo(ctx, admin), ErrDemoExists)

	storage = storage.WithPrincipal(admin)

	users, _, err := storage.Users.List(ctx, model.ListParams{})
	require.NoError(t, err)
	require.Len(t, users, 1+len(demoUsers))

	groups, _, err := storage.Groups.List(ctx, model.ListParams{})
	require.NoError(t, err)
	require.Len(t, groups, len(demoGroups))

	projects, _, err := storage.Projects.List(ctx, model.ListParams{})
	require.NoError(t, err)
	require.Len(t, projects, len(demoProjects))

	project, err := storage.Projects.Show(ctx, "demo")
	require.NoError(t, err)

	template, err := storage.Templates.Show(ctx, project, "ping-site")
	require.NoError(t, err)
	require.Len(t, template.Surveys, 2)
	require.Len(t, template.Vaults, 1)
	require.Equal(t, DemoRepository, template.Repository.URL)

	inventory, err := storage.Inventories.Show(ctx, project, "customized")
	require.NoError(t, err)
	require.Equal(t, "[customized]\nlocalhost ansible_connection=local\n", inventory.Content)

	schedules, _, err := storage.Schedules.List(ctx, project.ID, model.ListParams{})
	require.NoError(t, err)
	require.Len(t, schedules, 2)

	runners, _, err := storage.Runners.List(ctx, project.ID, model.ListParams{})
	require.NoError(t, err)
	require.Len(t, runners, 1)

	byToken, err := storage.Runners.ShowByTokenHash(ctx, model.HashToken(DemoRunnerToken))
	require.NoError(t, err)
	require.Equal(t, runners[0].ID, byToken.ID)

	executions, _, err := storage.Executions.List(ctx, project.ID, model.ListParams{})
	require.NoError(t, err)
	require.Len(t, executions, len(demoRuns))

	for _, id := range []string{admin.ID, project.ID, template.ID, runners[0].ID, executions[0].ID, schedules[0].ID} {
		_, err := ulid.ParseStrict(id)
		require.NoError(t, err, "id %q", id)
	}

	statuses := map[model.ExecutionStatus]int{}

	for _, row := range executions {
		statuses[row.Status]++
	}

	require.Positive(t, statuses[model.ExecutionStatusSuccess])
	require.Positive(t, statuses[model.ExecutionStatusFailure])
	require.Positive(t, statuses[model.ExecutionStatusWaiting])

	finished := executions[0]

	for _, row := range executions {
		if row.Status == model.ExecutionStatusSuccess {
			finished = row

			break
		}
	}

	chunks, err := storage.Executions.Outputs(ctx, project, finished)
	require.NoError(t, err)
	require.NotEmpty(t, chunks)
	require.Contains(t, chunks[0].Content, "Cloning", "output is returned in chronological order")

	var outputs int64

	outputs, err = storage.handle.NewSelect().Model((*model.Output)(nil)).Count(ctx)
	require.NoError(t, err)
	require.Positive(t, outputs)

	events, err := storage.handle.NewSelect().Model((*model.Event)(nil)).Count(ctx)
	require.NoError(t, err)
	require.Positive(t, events)

	ok, err := storage.Authz().Check(ctx, "user:"+admin.ID, "admin", "project:"+project.ID)
	require.NoError(t, err)
	require.True(t, ok)
}
