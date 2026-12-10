package platform

import (
	"fmt"

	"golang.org/x/sys/windows"
)

// SystemDir returns the Windows system folder, where the VC++ runtime
// keeps vcruntime140.dll: System32 for the 64-bit phpv.
func SystemDir() (string, error) {
	dir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", fmt.Errorf("find the Windows system folder: %w", err)
	}

	return dir, nil
}
