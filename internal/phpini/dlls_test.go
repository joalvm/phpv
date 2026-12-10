package phpini

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// writeExtFolder writes an ext folder in a new temporary folder, with a PE
// file for each name of files, and returns its path.
func writeExtFolder(t *testing.T, files map[string]platformtest.PE) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "ext")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatalf("create %s: %v", dir, err)
	}

	for name, file := range files {
		platformtest.WritePE(t, filepath.Join(dir, name), file)
	}

	return dir
}

func TestReadDLLs_KnowsEachKindByItsExports(t *testing.T) {
	t.Parallel()

	module := []string{"get_module"}

	dir := writeExtFolder(t, map[string]platformtest.PE{
		"php_gd.dll":      {Exports: module},
		"php_opcache.dll": {Exports: []string{"zend_extension_entry"}},
		// Xdebug exports both, and php.ini loads it as a Zend extension.
		"php_xdebug.dll": {Exports: []string{"get_module", "zend_extension_entry"}},
		"php_helper.dll": {},
		"php_other.dll":  {Exports: []string{"DllMain"}},
		"php_.dll":       {Exports: module},
		"libsasl.dll":    {Exports: module},
		"php_gd.pdb":     {Exports: module},
	})

	if err := os.Mkdir(filepath.Join(dir, "php_folder.dll"), 0o750); err != nil {
		t.Fatalf("create a folder in %s: %v", dir, err)
	}

	got, err := readDLLs(dir)
	if err != nil {
		t.Fatalf("readDLLs(%q) error = %v", dir, err)
	}

	want := map[string]extensionKind{
		"gd":      normalExtension,
		"opcache": zendExtension,
		"xdebug":  zendExtension,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("readDLLs(%q) (-want +got):\n%s", dir, diff)
	}
}

func TestReadDLLs_FailsOnADLLThatIsNotPE(t *testing.T) {
	t.Parallel()

	dir := writeExtFolder(t, map[string]platformtest.PE{"php_gd.dll": {Exports: []string{"get_module"}}})

	broken := filepath.Join(dir, "php_broken.dll")
	if err := os.WriteFile(broken, []byte("not a PE file"), 0o600); err != nil {
		t.Fatalf("write %s: %v", broken, err)
	}

	if got, err := readDLLs(dir); err == nil {
		t.Errorf("readDLLs(%q) = %v, want an error for %s", dir, got, broken)
	}
}

func TestReadDLLs_FailsOnAMissingFolder(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "ext")

	if got, err := readDLLs(dir); err == nil {
		t.Errorf("readDLLs(%q) = %v, want an error", dir, got)
	}
}
