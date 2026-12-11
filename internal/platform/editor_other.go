//go:build !windows

package platform

import "strings"

// splitCommandLine splits the value of EDITOR into a program and its
// arguments at spaces.
func splitCommandLine(line string) ([]string, error) {
	return strings.Fields(line), nil
}

// defaultEditorProgram returns ErrNoEditor: only Windows has an editor,
// Notepad, that phpv can count on.
func defaultEditorProgram() (string, error) {
	return "", ErrNoEditor
}
