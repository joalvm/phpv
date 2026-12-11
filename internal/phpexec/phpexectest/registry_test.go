package phpexectest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestIniFilePath_MakesTheFakePHPLoadThePhpIniOfAFolder(t *testing.T) {
	t.Parallel()

	fake := Build(t)
	dir, registry := t.TempDir(), t.TempDir()

	if err := os.Link(fake, filepath.Join(dir, filepath.Base(fake))); err != nil {
		t.Fatalf("link the fake PHP into %s: %v", dir, err)
	}

	ini := filepath.Join(registry, "php.ini")
	if err := os.WriteFile(ini, []byte("memory_limit = 1G\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := exec.CommandContext(t.Context(), filepath.Join(dir, filepath.Base(fake)), "--ini")
	cmd.Env = []string{IniFilePath(registry)}

	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("php --ini with %s: %v", IniFilePath(registry), err)
	}

	if want := "Loaded Configuration File:         " + ini + "\n"; !strings.Contains(string(out), want) {
		t.Errorf("php --ini with %s = %q, want the line %q", IniFilePath(registry), out, want)
	}
}
