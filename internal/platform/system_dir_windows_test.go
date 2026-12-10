package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSystemDir_ReturnsSystem32(t *testing.T) {
	t.Parallel()

	dir, err := SystemDir()
	if err != nil {
		t.Fatalf("SystemDir() error = %v", err)
	}

	if !filepath.IsAbs(dir) || !strings.EqualFold(filepath.Base(dir), "System32") {
		t.Errorf("SystemDir() = %q, want an absolute path to System32", dir)
	}

	if _, err := os.Stat(filepath.Join(dir, "kernel32.dll")); err != nil {
		t.Errorf("SystemDir() = %q, which holds no kernel32.dll: %v", dir, err)
	}
}
