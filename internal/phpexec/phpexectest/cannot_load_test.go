package phpexectest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestCannotLoad_MakesOneFakePHPFailToLoadAnExtensionThatAnotherLoads(t *testing.T) {
	t.Parallel()

	fake := Build(t)
	plain, failing := t.TempDir(), t.TempDir()

	for _, folder := range []string{plain, failing} {
		if err := os.MkdirAll(filepath.Join(folder, "ext"), 0o750); err != nil {
			t.Fatalf("create the ext folder in %s: %v", folder, err)
		}

		if err := os.WriteFile(filepath.Join(folder, "ext", "php_gd.dll"), []byte("a fake DLL"), 0o600); err != nil {
			t.Fatalf("write the DLL in %s: %v", folder, err)
		}

		if err := os.Link(fake, filepath.Join(folder, filepath.Base(fake))); err != nil {
			t.Fatalf("link the fake PHP into %s: %v", folder, err)
		}
	}

	CannotLoad(t, failing, "gd")

	ini := filepath.Join(t.TempDir(), "php.ini")
	if err := os.WriteFile(ini, []byte("extension_dir = \"ext\"\nextension=php_gd.dll\n"), 0o600); err != nil {
		t.Fatalf("write %s: %v", ini, err)
	}

	startup := func(folder string) string {
		var stderr strings.Builder

		cmd := exec.CommandContext(t.Context(), filepath.Join(folder, filepath.Base(fake)),
			"-c", ini, "-d", "display_startup_errors=1", "-d", "display_errors=stderr", "-r", "echo 1;")
		cmd.Stderr = &stderr

		if _, err := cmd.Output(); err != nil {
			t.Fatalf("php in %s: %v", folder, err)
		}

		return stderr.String()
	}

	if got := startup(plain); got != "" {
		t.Errorf("php of a fake with no CannotLoad printed %q on stderr, want nothing: its DLL loads", got)
	}

	if got := startup(failing); !strings.Contains(got, "Unable to load dynamic library 'php_gd.dll'") {
		t.Errorf("php after CannotLoad(gd) printed %q on stderr, want PHP's line for the library php_gd.dll", got)
	}
}
