package executor

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/gexec/gexec/pkg/dispatch"
)

// writeInventory materializes the job's inventory: "static" content is
// written to a file in the workspace, "file" content is a path relative to
// the checked-out repository (traversal-checked). Returns "" if there's no
// inventory at all (not every executor needs one).
func writeInventory(workDir, repoDir string, inventory *dispatch.InventorySpec) (string, error) {
	if inventory == nil {
		return "", nil
	}

	if inventory.Kind == "file" {
		return resolveWithinRoot(repoDir, inventory.Content)
	}

	path := filepath.Join(workDir, "inventory.ini")

	if err := os.WriteFile(path, []byte(inventory.Content), 0o600); err != nil {
		return "", fmt.Errorf("failed to write inventory file: %w", err)
	}

	return path, nil
}

// writeVarsFile writes the job's ansible extra-vars (environment "var"
// entries plus connection variables derived from the inventory's credential
// and become credential) to a JSON file consumed via `-e @file`.
func writeVarsFile(workDir string, payload dispatch.JobAssignPayload) (string, error) {
	vars := map[string]string{}

	if payload.Environment != nil {
		for name, value := range payload.Environment.Vars {
			vars[name] = value
		}
	}

	if payload.Inventory != nil {
		if err := addConnectionVars(workDir, vars, payload.Inventory.Credential, ""); err != nil {
			return "", err
		}

		if err := addConnectionVars(workDir, vars, payload.Inventory.Become, "ansible_become_"); err != nil {
			return "", err
		}
	}

	data, err := json.Marshal(vars)

	if err != nil {
		return "", fmt.Errorf("failed to encode vars file: %w", err)
	}

	path := filepath.Join(workDir, "vars.json")

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("failed to write vars file: %w", err)
	}

	return path, nil
}

// addConnectionVars maps a credential onto the ansible connection variables
// it implies. prefix is "" for the main connection credential (ansible_user
// / ansible_password / ansible_ssh_private_key_file) or "ansible_become_"
// for the become credential (ansible_become_user / ansible_become_password
// — become has no private-key equivalent, ansible_become only supports a
// password).
func addConnectionVars(workDir string, vars map[string]string, cred *dispatch.CredentialSpec, prefix string) error {
	if cred == nil {
		return nil
	}

	switch cred.Kind {
	case "shell":
		if prefix == "" {
			if cred.Username != "" {
				vars["ansible_user"] = cred.Username
			}

			keyPath := filepath.Join(workDir, "connection_id")

			if err := os.WriteFile(keyPath, []byte(cred.PrivateKey), 0o600); err != nil {
				return fmt.Errorf("failed to write connection private key: %w", err)
			}

			vars["ansible_ssh_private_key_file"] = keyPath
		} else if cred.Password != "" {
			vars[prefix+"password"] = cred.Password
		}
	case "login":
		if cred.Username != "" {
			vars[prefix+"user"] = cred.Username
		}

		if cred.Password != "" {
			vars[prefix+"password"] = cred.Password
		}
	}

	return nil
}
