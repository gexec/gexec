package executor

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/gexec/gexec/pkg/dispatch"
)

// checkout clones repo into repoDir. This is the one step of job
// preparation that isn't sandboxed — it only ever invokes the trusted git
// binary, never code from the repository itself.
func checkout(ctx context.Context, workDir, repoDir string, repo *dispatch.RepositorySpec, branch string, output func(line string)) error {
	args := []string{"clone", "--depth", "1"}

	if branch != "" {
		args = append(args, "--branch", branch)
	}

	args = append(args, repo.URL, repoDir)

	shown := append([]string(nil), args...)
	shown[len(shown)-2] = redactURL(repo.URL)

	output(formatCommand("git", shown))

	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Env = os.Environ()

	if repo.Credential != nil {
		switch repo.Credential.Kind {
		case "shell":
			env, cleanup, err := sshCredentialEnv(workDir, repo.URL, repo.Credential)

			if err != nil {
				return err
			}

			defer cleanup()

			cmd.Env = append(cmd.Env, env...)
		case "login":
			env, cleanup, err := askpassCredentialEnv(workDir, repo.Credential)

			if err != nil {
				return err
			}

			defer cleanup()

			cmd.Env = append(cmd.Env, env...)
		}
	}

	return runAndStream(cmd, output)
}

// sshCredentialEnv prepares a private key file and a per-job known_hosts
// file pinned via ssh-keyscan, returning the GIT_SSH_COMMAND env needed to
// use them. This is trust-on-first-use for this one job's connection, not a
// permanent host-key store — an attacker-in-the-middle during the keyscan
// itself isn't caught, but every connection after that is verified against
// the pinned key, which is a real improvement over disabling verification
// outright (never use StrictHostKeyChecking=no here).
func sshCredentialEnv(workDir, repoURL string, cred *dispatch.CredentialSpec) ([]string, func(), error) {
	host, err := parseSSHHost(repoURL)

	if err != nil {
		return nil, nil, err
	}

	keyPath := filepath.Join(workDir, "checkout_id")

	if err := os.WriteFile(keyPath, []byte(cred.PrivateKey), 0o600); err != nil {
		return nil, nil, fmt.Errorf("failed to write checkout private key: %w", err)
	}

	knownHostsPath := filepath.Join(workDir, "checkout_known_hosts")

	scanCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	keys, err := exec.CommandContext(scanCtx, "ssh-keyscan", "-T", "5", host).Output()

	if err != nil {
		_ = os.Remove(keyPath)

		return nil, nil, fmt.Errorf("ssh-keyscan failed for %s: %w", host, err)
	}

	if len(keys) == 0 {
		_ = os.Remove(keyPath)

		return nil, nil, fmt.Errorf("ssh-keyscan returned no host keys for %s", host)
	}

	if err := os.WriteFile(knownHostsPath, keys, 0o600); err != nil {
		_ = os.Remove(keyPath)

		return nil, nil, fmt.Errorf("failed to write known_hosts: %w", err)
	}

	sshCommand := fmt.Sprintf(
		"ssh -i %s -o IdentitiesOnly=yes -o UserKnownHostsFile=%s -o StrictHostKeyChecking=yes",
		keyPath,
		knownHostsPath,
	)

	cleanup := func() {
		_ = os.Remove(keyPath)
		_ = os.Remove(knownHostsPath)
	}

	return []string{"GIT_SSH_COMMAND=" + sshCommand}, cleanup, nil
}

// askpassCredentialEnv prepares a GIT_ASKPASS helper script for an HTTPS
// login credential. The credential itself travels via environment
// variables the child process inherits, never interpolated into the script
// file's text and never embedded in the clone URL — avoids it appearing in
// process argv (visible via ps) or on disk in any readable form beyond the
// env var itself.
func askpassCredentialEnv(workDir string, cred *dispatch.CredentialSpec) ([]string, func(), error) {
	scriptPath := filepath.Join(workDir, "askpass.sh")

	script := "#!/bin/sh\ncase \"$1\" in\n*sername*) printf '%s' \"$GEXEC_GIT_USERNAME\" ;;\n*) printf '%s' \"$GEXEC_GIT_PASSWORD\" ;;\nesac\n"

	if err := os.WriteFile(scriptPath, []byte(script), 0o700); err != nil {
		return nil, nil, fmt.Errorf("failed to write askpass helper: %w", err)
	}

	env := []string{
		"GIT_ASKPASS=" + scriptPath,
		"GIT_TERMINAL_PROMPT=0",
		"GEXEC_GIT_USERNAME=" + cred.Username,
		"GEXEC_GIT_PASSWORD=" + cred.Password,
	}

	cleanup := func() {
		_ = os.Remove(scriptPath)
	}

	return env, cleanup, nil
}

// parseSSHHost extracts the host portion from either scp-like
// ("git@host:path") or ssh:// repository URLs.
func parseSSHHost(repoURL string) (string, error) {
	if strings.HasPrefix(repoURL, "ssh://") {
		parsed, err := url.Parse(repoURL)

		if err != nil {
			return "", fmt.Errorf("failed to parse repository URL: %w", err)
		}

		if parsed.Hostname() == "" {
			return "", fmt.Errorf("repository URL %q has no host", repoURL)
		}

		return parsed.Hostname(), nil
	}

	at := strings.Index(repoURL, "@")

	if at == -1 {
		return "", fmt.Errorf("could not parse SSH host from repository URL %q", repoURL)
	}

	rest := repoURL[at+1:]
	colon := strings.Index(rest, ":")

	if colon == -1 {
		return "", fmt.Errorf("could not parse SSH host from repository URL %q", repoURL)
	}

	return rest[:colon], nil
}

// redactURL hides a password embedded in a repository URL so it never ends up
// in the job output.
func redactURL(raw string) string {
	parsed, err := url.Parse(raw)

	if err != nil || parsed.User == nil {
		return raw
	}

	return parsed.Redacted()
}
