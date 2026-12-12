//go:build e2e && windows

package app_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// plantedDLL is the DLL of the 8.5 build that the test plants as
// ext\curl.dll: bz2 is a module of the build that no layer of the real
// end-to-end tests turns on, so it shows in php -m only when it was loaded
// in place of curl.
const plantedDLL = "php_bz2.dll"

// TestRealPHP_ADLLPlantedAsExtCurlInTheCurrentFolderIsNeverLoaded does not
// call t.Parallel, for the reason of the tests above: it installs a real
// PHP, so it shares the folder of cached zips with them.
func TestRealPHP_ADLLPlantedAsExtCurlInTheCurrentFolderIsNeverLoaded(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv José")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	installReal(t, phpv, root, "8.5", true)

	folder := filepath.Join(root, "versions", "8.5")
	project := plantExtCurl(t, filepath.Join(folder, "ext", plantedDLL))
	exe := filepath.Join(folder, "php.exe")

	// The attack works on a php.ini that names curl by its short name: PHP
	// asks Windows for ext\curl, which Windows finds in the current folder.
	// Without this control, the check below would pass whenever the planted
	// file is not loaded for another reason.
	shortName := filepath.Join(t.TempDir(), "php.ini")
	if err := os.WriteFile(shortName, []byte("extension_dir = \"ext\"\nextension=curl\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if modules := modulesIn(t, exe, shortName, project); !slices.Contains(modules, "bz2") || slices.Contains(modules, "curl") {
		t.Fatalf("php -m in %s, with extension=curl, lists %v, want the planted bz2 and no curl: the planted DLL no longer attacks", project, modules)
	}

	modules := modulesIn(t, exe, filepath.Join(folder, "php.ini"), project)
	if !slices.Contains(modules, "curl") || slices.Contains(modules, "bz2") {
		t.Errorf("php -m in %s, with the php.ini of phpv, lists %v, want curl and not the planted bz2", project, modules)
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
