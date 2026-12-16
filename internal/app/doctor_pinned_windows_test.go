package app_test

import (
	"path/filepath"
	"testing"
)

// pinnedDoctor is a machine whose terminal finds the php.exe in the folder of
// version 8.5 before it finds the one of current, so phpv use cannot change
// the PHP that it runs.
func pinnedDoctor(t *testing.T) machine {
	t.Helper()

	m := healthyDoctor(t)
	m.path = filepath.Join(m.root, "bin") + ";" + filepath.Join(m.root, "versions", "8.5") + ";" + m.current()

	return m
}
