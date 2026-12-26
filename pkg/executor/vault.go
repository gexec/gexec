package executor

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/gexec/gexec/pkg/dispatch"
)

// writeVaultFiles materializes each vault as a file ansible-vault can use
// via --vault-password-file: a plain password file for "password" vaults,
// or an executable script for "script" vaults (ansible runs it and uses its
// stdout as the password when the file is executable).
func writeVaultFiles(workDir string, vaults []dispatch.VaultSpec) ([]string, error) {
	paths := make([]string, 0, len(vaults))

	for i, vault := range vaults {
		switch vault.Kind {
		case "password":
			path := filepath.Join(workDir, fmt.Sprintf("vault_%d_password", i))

			if err := os.WriteFile(path, []byte(vault.Password), 0o600); err != nil {
				return nil, fmt.Errorf("failed to write vault password file: %w", err)
			}

			paths = append(paths, path)
		case "script":
			path := filepath.Join(workDir, fmt.Sprintf("vault_%d_script.sh", i))

			if err := os.WriteFile(path, []byte(vault.Script), 0o700); err != nil {
				return nil, fmt.Errorf("failed to write vault script: %w", err)
			}

			paths = append(paths, path)
		}
	}

	return paths, nil
}
