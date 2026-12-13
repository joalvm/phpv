//go:build !windows

package platform

import (
	"fmt"
	"os"
)

// CreatePrivateFolder creates the folder path, with its missing parents,
// when it does not exist, readable and writable by its owner alone. A
// folder that exists keeps its mode: the user chose it.
func CreatePrivateFolder(path string) error {
	if err := os.MkdirAll(path, 0o700); err != nil {
		return fmt.Errorf("create the folder %s: %w", path, err)
	}

	return nil
}
