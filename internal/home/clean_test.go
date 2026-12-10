package home

import (
	"path/filepath"
	"testing"
)

func TestHome_CleanRemovesTheLeftoversOfSeveralVersions(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	makeFolders(t, h.VersionsDir(), "8.4", "8.5", ".tmp-8.5", ".tmp-8.4", ".old-8.4-ABC", ".old-8.5-DEF",
		filepath.Join(".old-8.5-DEF", "ext"))
	makeFolders(t, h.ConfigDir())

	for name, content := range map[string]string{
		filepath.Join("versions", "8.4", "php.exe"):                                "8.4.16",
		filepath.Join("versions", "8.5", "php.exe"):                                "8.5.13",
		filepath.Join("versions", ".tmp-8.5", "php.exe"):                           "half extracted",
		filepath.Join("versions", ".tmp-8.5.zip"):                                  "a cut download",
		filepath.Join("versions", ".tmp-php-8.3.29-nts-Win32-vs16-x64.zip-K3LQ7A"): "a temporary download",
		filepath.Join("versions", ".old-8.4-ABC", "php.exe"):                       "8.4.15",
		filepath.Join("versions", ".old-8.5-DEF", "php.exe"):                       "8.5.12",
		filepath.Join("versions", ".old-8.5-DEF", "ext", "php_curl.dll"):           "curl",
		filepath.Join("config", "global.toml"):                                     "[extensions]\n",
		filepath.Join("config", "8.5.toml"):                                        "[settings]\n",
	} {
		writeTestFile(t, filepath.Join(h.Root(), name), content)
	}

	pointCurrent(t, h, filepath.Join(h.VersionsDir(), "8.5"))

	inUse, err := h.Clean()
	if err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() of %s = %q, %v, want no folder in use and no error", h.Root(), inUse, err)
	}

	assertEntries(t, h.Root(), "config", "current", "versions")
	assertEntries(t, h.VersionsDir(), "8.4", "8.5")
	assertContent(t, filepath.Join(h.VersionsDir(), "8.5", "php.exe"), "8.5.13")
	assertEntries(t, h.ConfigDir(), "8.5.toml", "global.toml")
	assertActive(t, h, "8.5")
}

func TestHome_CleanWithoutAVersionsFolderIsNothingToDo(t *testing.T) {
	t.Parallel()

	for _, root := range []string{filepath.Join(t.TempDir(), "missing"), t.TempDir()} {
		h := New(root, Options{})

		if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
			t.Errorf("Clean() of %s without versions = %q, %v, want nothing and no error", root, inUse, err)
		}
	}
}
