package sandbox

import (
	"strings"
	"testing"

	"github.com/gexec/gexec/pkg/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewBubblewrapMissingBinary(t *testing.T) {
	_, err := newBubblewrap(config.Sandbox{Bubblewrap: config.SandboxBubblewrap{Binary: "gexec-bubblewrap-does-not-exist"}})

	require.Error(t, err)
	assert.Contains(t, err.Error(), "gexec-bubblewrap-does-not-exist")
}

func TestBubblewrapBuildArgsNetworkShared(t *testing.T) {
	b := &bubblewrap{binary: "bwrap", network: true}

	args := b.buildArgs(Spec{
		WorkDir: "/tmp/workdir",
		Command: "ansible-playbook",
		Args:    []string{"site.yml"},
		Env:     map[string]string{"FOO": "bar"},
	})

	assert.Contains(t, args, "--die-with-parent")
	assert.NotContains(t, args, "--unshare-net")
	assertHasSequence(t, args, "--bind", "/tmp/workdir", "/tmp/workdir")
	assertHasSequence(t, args, "--chdir", "/tmp/workdir")
	assertHasSequence(t, args, "--setenv", "PATH", bubblewrapPath)
	assertHasSequence(t, args, "--setenv", "HOME", "/tmp/workdir")
	assertHasSequence(t, args, "--setenv", "FOO", "bar")

	// everything after "--" is the sandboxed command itself, untouched.
	for i, arg := range args {
		if arg == "--" {
			require.Greater(t, len(args), i+1)
			assert.Equal(t, []string{"ansible-playbook", "site.yml"}, args[i+1:])

			return
		}
	}

	t.Fatal("expected a \"--\" separator before the sandboxed command")
}

func TestBubblewrapBuildArgsNetworkIsolated(t *testing.T) {
	b := &bubblewrap{binary: "bwrap", network: false}

	args := b.buildArgs(Spec{WorkDir: "/tmp/workdir", Command: "terraform", Args: []string{"apply"}})

	assert.Contains(t, args, "--unshare-net")
}

// assertHasSequence asserts that want appears as a contiguous, ordered
// subsequence somewhere in got.
func assertHasSequence(t *testing.T, got []string, want ...string) {
	t.Helper()

	for i := 0; i+len(want) <= len(got); i++ {
		if sliceEqual(got[i:i+len(want)], want) {
			return
		}
	}

	t.Fatalf("expected sequence %v to appear in %v", want, got)
}

func sliceEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}

	return true
}

func TestBubblewrapBuildArgsBindsTheWholeWorkspace(t *testing.T) {
	b := &bubblewrap{binary: "bwrap", network: true}

	args := b.buildArgs(Spec{Root: "/tmp/job", WorkDir: "/tmp/job/repo", Command: "ansible-playbook"})

	require.Contains(t, strings.Join(args, " "), "--bind /tmp/job /tmp/job --chdir /tmp/job/repo")
	assert.NotContains(t, strings.Join(args, " "), "--bind /tmp/job/repo")
}
