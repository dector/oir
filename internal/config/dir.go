// Package config locates Oir's per-user configuration.
package config

import (
	"os"
	"path/filepath"
)

// Dir returns $OIR_CONFIG_DIR, $XDG_CONFIG_HOME/oir or ~/.config/oir.
func Dir() (string, error) {
	if dir := os.Getenv("OIR_CONFIG_DIR"); dir != "" {
		return dir, nil
	}
	if dir := os.Getenv("XDG_CONFIG_HOME"); dir != "" {
		return filepath.Join(dir, "oir"), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "oir"), nil
}
