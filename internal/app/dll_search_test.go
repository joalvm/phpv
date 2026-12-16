package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// TestPHP_ADLLPlantedAsExtCurlInTheCurrentFolderIsNeverLoadedByTheFake is
// the fast twin of the real end-to-end test of the same attack: the fake
// PHP asks for a DLL where the real one does, so a php.ini of phpv, which
// names php_curl.dll, never reaches a file that is planted as ext\curl.dll
// in the current folder, and a php.ini that names curl does.
func TestPHP_ADLLPlantedAsExtCurlInTheCurrentFolderIsNeverLoadedByTheFake(t *testing.T) {
	t.Parallel()

	m, _ := newMachine(t, nil).serve(t, fakeBuild(t, "8.5.13", ""))
	m.succeed(t, "install", "8.5")

	folder := m.version("8.5")
	exe := filepath.Join(folder, "php.exe")
	phpv := filepath.Join(folder, "php.ini")
	dll := filepath.Join(folder, "ext", "php_curl.dll")
	project := plantExtCurl(t, dll)

	if modules := modulesIn(t, exe, phpv, project); !slices.Contains(modules, "curl") {
		t.Fatalf("php -m in %s, with the php.ini of phpv, lists %v, want curl: its DLL is beside php.exe", project, modules)
	}

	// Without its own DLL, curl loads only from a file that another folder
	// holds, which is the one that the project plants.
	if err := os.Remove(dll); err != nil {
		t.Fatal(err)
	}

	shortName := filepath.Join(t.TempDir(), "php.ini")
	if err := os.WriteFile(shortName, []byte("extension_dir = \"ext\"\nextension=curl\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if modules := modulesIn(t, exe, shortName, project); !slices.Contains(modules, "curl") {
		t.Fatalf("php -m in %s, with extension=curl, lists %v, want curl from the planted DLL: it no longer attacks", project, modules)
	}

	if modules := modulesIn(t, exe, phpv, project); slices.Contains(modules, "curl") {
		t.Errorf("php -m in %s, with the php.ini of phpv, lists %v, want no curl: the planted DLL is not the one it names", project, modules)
	}
}

// plantExtCurl copies the DLL at source as ext\curl.dll in a new temporary
// folder, and returns that folder.
func plantExtCurl(t *testing.T, source string) string {
	t.Helper()

	data, err := os.ReadFile(source)
	if err != nil {
		t.Fatalf("read the DLL to plant: %v", err)
	}

	project := t.TempDir()
	if err := os.Mkdir(filepath.Join(project, "ext"), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(project, "ext", "curl.dll"), data, 0o600); err != nil {
		t.Fatal(err)
	}

	return project
}

// modulesIn returns the modules, in lowercase, that php -m lists for the
// php.exe at exe, with the php.ini at ini, started in the folder dir.
func modulesIn(t *testing.T, exe, ini, dir string) []string {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), exe, "-c", ini, "-m")
	cmd.Dir = dir
	// PHPRC and PHP_INI_SCAN_DIR would make PHP read another php.ini.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")

		return strings.EqualFold(name, "PHPRC") || strings.EqualFold(name, "PHP_INI_SCAN_DIR")
	})

	var stdout, stderr strings.Builder

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Run(); err != nil {
		t.Fatalf("php -m in %s with %s: %v, stderr %q", dir, ini, err, stderr.String())
	}

	var modules []string

	for line := range strings.Lines(stdout.String()) {
		if line = strings.ToLower(strings.TrimSpace(line)); line != "" && !strings.HasPrefix(line, "[") {
			modules = append(modules, line)
		}
	}

	return modules
}
