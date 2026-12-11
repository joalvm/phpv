package platform

import (
	"fmt"
	"path/filepath"

	"golang.org/x/sys/windows"
)

// splitCommandLine splits the value of EDITOR into a program and its
// arguments the way Windows splits a command line, so a program in quotes
// can have spaces in its path.
func splitCommandLine(line string) ([]string, error) {
	words, err := windows.DecomposeCommandLine(line)
	if err != nil {
		return nil, fmt.Errorf("split the command line %q: %w", line, err)
	}

	return words, nil
}

// defaultEditorProgram returns the path of Notepad, in the system folder.
func defaultEditorProgram() (string, error) {
	dir, err := SystemDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(dir, "notepad.exe"), nil
}
