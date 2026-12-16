package phpini

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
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

func TestReadDLLs_LeavesOutAFileThatIsNotPE(t *testing.T) {
	t.Parallel()

	dir := writeExtFolder(t, map[string]platformtest.PE{"php_gd.dll": {Exports: []string{"get_module"}}})

	// A text file exports nothing, so it is no extension, as a DLL that
	// exports neither of what PHP looks for is none.
	text := filepath.Join(dir, "php_text.dll")
	if err := os.WriteFile(text, []byte("not a PE file"), 0o600); err != nil {
		t.Fatalf("write %s: %v", text, err)
	}

	got, err := readDLLs(dir)
	if err != nil {
		t.Fatalf("readDLLs(%q) error = %v", dir, err)
	}

	if diff := cmp.Diff(map[string]extensionKind{"gd": normalExtension}, got); diff != "" {
		t.Errorf("readDLLs(%q) with a text file named php_text.dll (-want +got):\n%s", dir, diff)
	}
}

func TestReadDLLs_FailsOnADLLWhoseExportsCannotBeRead(t *testing.T) {
	t.Parallel()

	dir := writeExtFolder(t, map[string]platformtest.PE{"php_gd.dll": {Exports: []string{"get_module"}}})
	path := filepath.Join(dir, "php_cut.dll")

	// A file cut inside its section is a PE file whose export table cannot
	// be read.
	whole := platformtest.PE{Exports: []string{"get_module"}}.Bytes("php_cut.dll")
	if err := os.WriteFile(path, whole[:len(whole)-1], 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	if got, err := readDLLs(dir); err == nil {
		t.Errorf("readDLLs(%q) = %v, want an error for %s", dir, got, path)
	}
}

func TestReadDLLs_FailsOnAMissingFolder(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "ext")

	if got, err := readDLLs(dir); err == nil {
		t.Errorf("readDLLs(%q) = %v, want an error", dir, got)
	}
}

func TestHasExtensionDLL_FindsTheDLLThatPhpvSyncFinds(t *testing.T) {
	t.Parallel()

	module := []string{"get_module"}

	dir := writeExtFolder(t, map[string]platformtest.PE{
		"php_gd.dll":      {Exports: module},
		"php_opcache.dll": {Exports: []string{"zend_extension_entry"}},
		"php_other.dll":   {Exports: []string{"DllMain"}},
		"php_helper.dll":  {},
		"PHP_CURL.DLL":    {Exports: module},
		"libsasl.dll":     {Exports: module},
	})

	text := filepath.Join(dir, "php_text.dll")
	if err := os.WriteFile(text, []byte("not a PE file"), 0o600); err != nil {
		t.Fatalf("write %s: %v", text, err)
	}

	if err := os.Mkdir(filepath.Join(dir, "php_folder.dll"), 0o750); err != nil {
		t.Fatalf("create a folder in %s: %v", dir, err)
	}

	tests := []struct {
		name string
		want bool
	}{
		{name: "gd", want: true},
		{name: "opcache", want: true},
		// A DLL that exports neither of what PHP looks for is no extension.
		{name: "other", want: false},
		{name: "helper", want: false},
		// A file that is no PE file loads as nothing.
		{name: "text", want: false},
		{name: "folder", want: false},
		{name: "redis", want: false},
		{name: "libsasl", want: false},
		// Windows finds php_curl.dll whatever the case of the file name.
		{name: "curl", want: true},
		{name: "", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := HasExtensionDLL(dir, tc.name)
			if err != nil || got != tc.want {
				t.Errorf("HasExtensionDLL(%q, %q) = %v, %v, want %v and no error", dir, tc.name, got, err, tc.want)
			}
		})
	}
}

func TestHasExtensionDLL_HasNoneInAFolderThatDoesNotExist(t *testing.T) {
	t.Parallel()

	dir := filepath.Join(t.TempDir(), "ext")

	if got, err := HasExtensionDLL(dir, "gd"); err != nil || got {
		t.Errorf("HasExtensionDLL(%q, %q) = %v, %v, want false and no error", dir, "gd", got, err)
	}
}

func TestHasExtensionDLL_FailsOnAFolderThatCannotBeListed(t *testing.T) {
	t.Parallel()

	// No system lists a folder whose name has a NUL, and the error is not that
	// the folder does not exist.
	dir := filepath.Join(t.TempDir(), "ext\x00")

	if got, err := HasExtensionDLL(dir, "gd"); err == nil || !strings.Contains(err.Error(), "list the extensions in ") {
		t.Errorf("HasExtensionDLL(%q, %q) = %v, %v, want the error of the list", dir, "gd", got, err)
	}
}

func TestHasExtensionDLL_FailsOnADLLWhoseExportsCannotBeRead(t *testing.T) {
	t.Parallel()

	dir := writeExtFolder(t, nil)
	path := filepath.Join(dir, "php_gd.dll")

	// A file cut inside its section is a PE file whose export table cannot
	// be read.
	whole := platformtest.PE{Exports: []string{"get_module"}}.Bytes("php_gd.dll")
	if err := os.WriteFile(path, whole[:len(whole)-1], 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	if got, err := HasExtensionDLL(dir, "gd"); err == nil || errors.Is(err, platform.ErrNotPE) {
		t.Errorf("HasExtensionDLL(%q, %q) = %v, %v, want an error that is not ErrNotPE", dir, "gd", got, err)
	}
}

func TestExtensionOf_NamesTheExtensionOfALibraryInLowercase(t *testing.T) {
	t.Parallel()

	tests := []struct {
		library string
		want    string
	}{
		{library: "gd", want: "gd"},
		{library: "GD", want: "gd"},
		{library: "php_gd.dll", want: "gd"},
		{library: "PHP_GD.DLL", want: "gd"},
		{library: "php_pdo_firebird.dll", want: "pdo_firebird"},
		{library: "pdo_firebird", want: "pdo_firebird"},
		{library: `C:\php\ext\php_gd.dll`, want: `c:\php\ext\php_gd.dll`},
		{library: "php_.dll", want: "php_.dll"},
		{library: "php_gd", want: "gd"},
		{library: "gd.dll", want: "gd.dll"},
		{library: "php_", want: "php_"},
		{library: "", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.library, func(t *testing.T) {
			t.Parallel()

			if got := ExtensionOf(tc.library); got != tc.want {
				t.Errorf("ExtensionOf(%q) = %q, want %q", tc.library, got, tc.want)
			}
		})
	}
}
