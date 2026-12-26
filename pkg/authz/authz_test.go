package authz

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/gexec/gexec/pkg/config"
	"github.com/stretchr/testify/require"
)

func newTestChecker(t *testing.T) Checker {
	t.Helper()

	checker, err := New(config.Authz{
		Driver:  "sqlite3",
		Name:    filepath.Join(t.TempDir(), "authz.sqlite3"),
		Options: map[string]string{"_pragma": "journal_mode(DELETE)"},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = checker.Close() })

	return checker
}

func TestEmbeddedCheckWriteDelete(t *testing.T) {
	c := newTestChecker(t)
	ctx := context.Background()

	require.NoError(t, c.Ready(ctx))

	ok, err := c.Check(ctx, "user:alice", "admin", "project:p1")
	require.NoError(t, err)
	require.False(t, ok)

	tuple := TupleKey{Subject: "user:alice", Relation: "owner", Object: "project:p1"}
	require.NoError(t, c.Write(ctx, tuple))
	require.NoError(t, c.Write(ctx, tuple), "re-writing is idempotent")

	// owner implies admin and user
	for _, rel := range []string{"owner", "admin", "user"} {
		ok, err = c.Check(ctx, "user:alice", rel, "project:p1")
		require.NoError(t, err)
		require.True(t, ok, rel)
	}

	objs, err := c.ListObjects(ctx, "user:alice", "user", "project")
	require.NoError(t, err)
	require.Contains(t, objs, "project:p1")

	read, err := c.Read(ctx, "project:p1", "owner")
	require.NoError(t, err)
	require.Len(t, read, 1)

	byUser, err := c.ReadByUser(ctx, "user:alice", "project", "owner")
	require.NoError(t, err)
	require.Len(t, byUser, 1)

	require.NoError(t, c.Delete(ctx, tuple))
	require.NoError(t, c.Delete(ctx, tuple), "re-deleting is idempotent")

	ok, err = c.Check(ctx, "user:alice", "owner", "project:p1")
	require.NoError(t, err)
	require.False(t, ok)
}

func TestEmbeddedGroupMembership(t *testing.T) {
	c := newTestChecker(t)
	ctx := context.Background()

	require.NoError(t, c.Write(ctx,
		TupleKey{Subject: "user:bob", Relation: "user", Object: "group:g1"},
		TupleKey{Subject: "group:g1#user", Relation: "user", Object: "project:p2"},
	))

	ok, err := c.Check(ctx, "user:bob", "user", "project:p2")
	require.NoError(t, err)
	require.True(t, ok)

	all, err := c.ReadAll(ctx)
	require.NoError(t, err)
	require.Len(t, all, 2)
}
