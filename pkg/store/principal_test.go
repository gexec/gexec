package store

import (
	"sync"
	"testing"

	"github.com/gexec/gexec/pkg/model"
	"github.com/stretchr/testify/require"
)

func TestWithPrincipalDoesNotLeakIntoTheOriginalStore(t *testing.T) {
	storage := newDemoStore(t)

	alice := &model.User{ID: "alice"}
	bob := &model.User{ID: "bob"}

	forAlice := storage.WithPrincipal(alice)
	forBob := storage.WithPrincipal(bob)

	require.Nil(t, storage.principal)
	require.Same(t, alice, forAlice.principal)
	require.Same(t, bob, forBob.principal)

	// The domain stores of a view act with the principal of that view, and
	// the views share the connection.
	require.Same(t, forAlice, forAlice.Executions.client)
	require.Same(t, forBob, forBob.Executions.client)
	require.Same(t, storage, storage.Executions.client)
	require.Same(t, storage.Handle(), forAlice.Handle())
}

func TestWithPrincipalIsSafeToCallConcurrently(t *testing.T) {
	storage := newDemoStore(t)

	var wg sync.WaitGroup

	for i := range 50 {
		wg.Add(1)

		go func() {
			defer wg.Done()

			user := &model.User{ID: string(rune('a' + i%26))}
			view := storage.WithPrincipal(user)

			require.Same(t, user, view.Schedules.client.principal)
		}()
	}

	wg.Wait()

	require.Nil(t, storage.principal)
}
