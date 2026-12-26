package sandbox

import (
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gexec/gexec/pkg/dispatch"
	"github.com/google/shlex"
)

const (
	secretMountDir = "/var/run/secrets/gexec"
	configMountDir = "/etc/gexec"
	workspaceDir   = "/workspace"
)

func secretMountPath(name string) string {
	return secretMountDir + "/" + name
}

func configMountPath(name string) string {
	return configMountDir + "/" + name
}

func vaultSecretKey(i int, kind string) string {
	if kind == "script" {
		return fmt.Sprintf("vault_%d_script.sh", i)
	}

	return fmt.Sprintf("vault_%d_password", i)
}

// buildEntrypointScript renders the single shell script the job pod's
// container runs: checkout (if any) followed by the resolved tool
// invocation. This intentionally mirrors pkg/executor/resolve.go's and
// pkg/executor/checkout.go's conventions in shell-script form rather than
// sharing code directly with them — the kubernetes backend has no
// filesystem to run Go's os/exec against ahead of time, it has to produce
// text that runs inside the pod instead. Keep the two in sync by hand if
// those conventions change.
func buildEntrypointScript(payload dispatch.JobAssignPayload) (string, error) {
	var b strings.Builder

	b.WriteString("#!/bin/sh\nset -e\n\n")

	repoDir := workspaceDir

	if payload.Repository != nil {
		repoDir = workspaceDir + "/repo"
		b.WriteString(buildCheckoutScript(payload.Repository, payload.Branch, repoDir))
		b.WriteString("\n")
	}

	toolScript, err := buildToolScript(payload, repoDir)

	if err != nil {
		return "", err
	}

	b.WriteString(toolScript)

	return b.String(), nil
}

func buildCheckoutScript(repo *dispatch.RepositorySpec, branchOverride, repoDir string) string {
	branch := repo.Branch

	if branchOverride != "" {
		branch = branchOverride
	}

	var b strings.Builder

	if repo.Credential != nil {
		switch repo.Credential.Kind {
		case "shell":
			b.WriteString(sshCheckoutPreamble())
		case "login":
			b.WriteString(askpassCheckoutPreamble())
		}
	}

	args := []string{"git", "clone", "--depth", "1"}

	if branch != "" {
		args = append(args, "--branch", branch)
	}

	args = append(args, repo.URL, repoDir)

	shown := append([]string(nil), args...)
	shown[len(shown)-2] = redactURL(repo.URL)

	b.WriteString(commandLine(args, shown))
	b.WriteString("\n")

	return b.String()
}

// sshCheckoutPreamble points git at the private key and pinned known_hosts
// file buildJobResources already placed in the mounted Secret. Never
// disables host-key verification (no StrictHostKeyChecking=no) — the
// known_hosts file was populated via a real ssh-keyscan on the runner host
// (pkg/sandbox/kubernetes.go's sshKeyscan), same trust-on-first-use posture
// as pkg/executor/checkout.go.
func sshCheckoutPreamble() string {
	return fmt.Sprintf(
		"export GIT_SSH_COMMAND=%s\n",
		shellQuote(fmt.Sprintf(
			"ssh -i %s -o IdentitiesOnly=yes -o UserKnownHostsFile=%s -o StrictHostKeyChecking=yes",
			secretMountPath("checkout_id"),
			secretMountPath("known_hosts"),
		)),
	)
}

// askpassCheckoutPreamble writes a tiny local askpass helper (mirroring
// pkg/executor/checkout.go's askpassCredentialEnv) that reads the mounted
// username/password files rather than embedding the credential in the
// script text or the clone URL.
func askpassCheckoutPreamble() string {
	return fmt.Sprintf(
		"cat > /tmp/askpass.sh <<'EOF'\n#!/bin/sh\ncase \"$1\" in\n*sername*) cat %s ;;\n*) cat %s ;;\nesac\nEOF\nchmod 700 /tmp/askpass.sh\nexport GIT_ASKPASS=/tmp/askpass.sh\nexport GIT_TERMINAL_PROMPT=0\n",
		secretMountPath("checkout_username"),
		secretMountPath("checkout_password"),
	)
}

func buildToolScript(payload dispatch.JobAssignPayload, repoDir string) (string, error) {
	extraArgs, err := shlex.Split(payload.Arguments)

	if err != nil {
		return "", fmt.Errorf("failed to parse template arguments: %w", err)
	}

	switch payload.Executor {
	case "ansible":
		return buildAnsibleScript(payload, repoDir, extraArgs)
	case "terraform", "opentofu":
		return buildTerraformScript(payload, repoDir, extraArgs)
	case "asdf":
		return buildAsdfScript(payload, repoDir, extraArgs)
	default:
		return "", fmt.Errorf("unsupported executor: %q", payload.Executor)
	}
}

func buildAnsibleScript(payload dispatch.JobAssignPayload, repoDir string, extraArgs []string) (string, error) {
	args := []string{"ansible-playbook"}

	if payload.Inventory != nil {
		if payload.Inventory.Kind == "file" {
			inventoryPath, err := joinRepoPath(repoDir, payload.Inventory.Content)

			if err != nil {
				return "", err
			}

			args = append(args, "-i", relativeRepoPath(repoDir, inventoryPath))
		} else {
			args = append(args, "-i", configMountPath("inventory.ini"))
		}
	}

	args = append(args, "-e", "@"+secretMountPath("vars.json"))

	if payload.Limit != "" {
		args = append(args, "--limit", payload.Limit)
	}

	for i, vault := range payload.Vaults {
		args = append(args, "--vault-password-file", secretMountPath(vaultSecretKey(i, vault.Kind)))
	}

	playbook, err := joinRepoPath(repoDir, payload.Path)

	if err != nil {
		return "", err
	}

	args = append(args, relativeRepoPath(repoDir, playbook))
	args = append(args, extraArgs...)

	var b strings.Builder

	fmt.Fprintf(&b, "cd %s\n", shellQuote(repoDir))
	b.WriteString(commandLine(args, args))
	b.WriteString("\n")

	return b.String(), nil
}

// buildTerraformScript handles both "terraform" and "opentofu" executors —
// same CLI shape, different binary name, mirroring
// pkg/executor/resolve.go's resolveTerraform. Cloud-provider authentication
// is expected via the job's own "env"-kind environment values, same
// limitation as the other backends.
func buildTerraformScript(payload dispatch.JobAssignPayload, repoDir string, extraArgs []string) (string, error) {
	binary := "terraform"

	if payload.Executor == "opentofu" {
		binary = "tofu"
	}

	dir, err := joinRepoPath(repoDir, payload.Path)

	if err != nil {
		return "", err
	}

	var b strings.Builder

	fmt.Fprintf(&b, "cd %s\n", shellQuote(dir))
	b.WriteString(commandLine([]string{binary, "init", "-input=false"}, nil))
	b.WriteString("\n")

	applyArgs := append([]string{binary, "apply", "-auto-approve", "-input=false"}, extraArgs...)
	b.WriteString(commandLine(applyArgs, nil))
	b.WriteString("\n")

	return b.String(), nil
}

// buildAsdfScript mirrors pkg/executor/resolve.go's resolveAsdf — the least
// specified of the four executors, see that function's doc comment for the
// same caveat (not validated against a real asdf installation).
func buildAsdfScript(payload dispatch.JobAssignPayload, repoDir string, extraArgs []string) (string, error) {
	script, err := joinRepoPath(repoDir, payload.Path)

	if err != nil {
		return "", err
	}

	var b strings.Builder

	fmt.Fprintf(&b, "cd %s\n", shellQuote(repoDir))
	b.WriteString("asdf install\n")
	b.WriteString(commandLine(append([]string{script}, extraArgs...), nil))
	b.WriteString("\n")

	return b.String(), nil
}

// joinRepoPath joins repoDir and rel, rejecting any rel that would escape
// repoDir via ".." traversal. Unlike pkg/executor's resolveWithinRoot, this
// can't verify against a real filesystem — the repository doesn't exist yet
// on the runner, it's checked out inside the pod — so it's a textual check
// only: reject an absolute path or one containing a ".." segment.
func joinRepoPath(repoDir, rel string) (string, error) {
	if rel == "" {
		return repoDir, nil
	}

	if path.IsAbs(rel) {
		return "", fmt.Errorf("path %q must be relative", rel)
	}

	cleaned := path.Clean(rel)

	if cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", fmt.Errorf("path %q escapes the workspace root", rel)
	}

	return path.Join(repoDir, cleaned), nil
}

// shellQuote wraps s in single quotes for safe inclusion in the generated
// shell script, escaping any embedded single quotes. Every value that
// originates from job/template configuration is quoted this way before
// being embedded in script text — none of it is ever interpolated
// unquoted.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// commandLine renders the shell line running args, preceded by a printf that
// echoes it into the job output like the host executor does. shown, if set,
// replaces args in the echoed text, e.g. to hide a password in a URL.
func commandLine(args, shown []string) string {
	if shown == nil {
		shown = args
	}

	return "printf '%s\\n' " + shellQuote("$ "+displayCommand(shown)) + "\n" + joinQuoted(args)
}

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// displayCommand renders args like a human would type them, quoting only
// where needed, matching what pkg/executor prints for host-side commands.
func displayCommand(args []string) string {
	parts := make([]string, 0, len(args))

	for _, arg := range args {
		if shellSafe.MatchString(arg) {
			parts = append(parts, arg)

			continue
		}

		parts = append(parts, shellQuote(arg))
	}

	return strings.Join(parts, " ")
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

func joinQuoted(args []string) string {
	quoted := make([]string, 0, len(args))

	for _, arg := range args {
		quoted = append(quoted, shellQuote(arg))
	}

	return strings.Join(quoted, " ")
}

// relativeRepoPath renders a path within the repository relative to the
// repository directory the script changes into, for shorter command lines.
func relativeRepoPath(repoDir, target string) string {
	rel, err := filepath.Rel(repoDir, target)

	if err != nil {
		return target
	}

	return rel
}
