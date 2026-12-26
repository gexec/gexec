package executor

import (
	"bufio"
	"os/exec"
	"regexp"
	"strings"
)

var shellSafe = regexp.MustCompile(`^[A-Za-z0-9_@%+=:,./-]+$`)

// formatCommand renders a command line the way it could be pasted into a
// shell, prefixed with a "$ " prompt, for printing into the job output.
// Only the command and its arguments are shown, never its environment, which
// is where secrets are passed.
func formatCommand(name string, args []string) string {
	parts := make([]string, 0, len(args)+1)

	for _, part := range append([]string{name}, args...) {
		if shellSafe.MatchString(part) {
			parts = append(parts, part)

			continue
		}

		parts = append(parts, "'"+strings.ReplaceAll(part, "'", `'\''`)+"'")
	}

	return "$ " + strings.Join(parts, " ") + "\n"
}

// runAndStream runs cmd to completion, streaming its combined stdout+stderr
// through output line-by-line as it's produced.
func runAndStream(cmd *exec.Cmd, output func(line string)) error {
	stdout, err := cmd.StdoutPipe()

	if err != nil {
		return err
	}

	cmd.Stderr = cmd.Stdout

	if err := cmd.Start(); err != nil {
		return err
	}

	scanner := bufio.NewScanner(stdout)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)

	for scanner.Scan() {
		output(scanner.Text() + "\n")
	}

	return cmd.Wait()
}
