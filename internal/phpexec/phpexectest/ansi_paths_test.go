package phpexectest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestAnsiPaths_MakesTheFakePHPPrintItsPhpIniInTheAnsiCodePage(t *testing.T) {
	t.Parallel()

	fake := Build(t)
	folder := filepath.Join(t.TempDir(), "phpv ñandú")

	if err := os.MkdirAll(folder, 0o750); err != nil {
		t.Fatalf("create %s: %v", folder, err)
	}

	if err := os.Link(fake, filepath.Join(folder, filepath.Base(fake))); err != nil {
		t.Fatalf("link the fake PHP into %s: %v", folder, err)
	}

	if err := os.WriteFile(filepath.Join(folder, "php.ini"), []byte("memory_limit = 1G\n"), 0o600); err != nil {
		t.Fatalf("write the php.ini in %s: %v", folder, err)
	}

	reported := func(env ...string) string {
		cmd := exec.CommandContext(t.Context(), filepath.Join(folder, filepath.Base(fake)), "-r", "echo php_ini_loaded_file();")
		cmd.Env = append(os.Environ(), env...)

		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("php -r in %s with %v: %v", folder, env, err)
		}

		first, _, _ := strings.Cut(string(out), "\n")

		return first
	}

	utf8Line := reported()
	if want := "ini:" + filepath.Join(folder, "php.ini"); utf8Line != want {
		t.Fatalf("the report of a fake with no AnsiPaths, first line = %q, want %q", utf8Line, want)
	}

	line := reported(AnsiPaths())
	if want := "ini:" + strings.ReplaceAll(filepath.Join(folder, "php.ini"), "ñandú", "\xf1and\xfa"); line != want {
		t.Errorf("the report after AnsiPaths, first line = %q, want %q", line, want)
	}
}
