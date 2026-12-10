package home

import (
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/platform"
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

func TestHome_CleanRemovesWhatAnInterruptedWriteLeft(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	version := filepath.Join(h.VersionsDir(), "8.5")
	makeFolders(t, h.Root(), filepath.Join("versions", "8.5"), "config", "composer", "bin")

	kept := map[string]string{
		filepath.Join(h.ConfigDir(), "global.toml"):     "[extensions]\n",
		filepath.Join(h.ConfigDir(), ".tmp"):            "no leftover: no dash",
		filepath.Join(h.ConfigDir(), "tmp-8.5.toml"):    "no leftover: no dot",
		filepath.Join(h.ConfigDir(), ".old-8.4.toml"):   "no set-aside folder outside versions",
		filepath.Join(version, "php.ini"):               "memory_limit = -1\n",
		filepath.Join(h.ComposerDir(), "composer.phar"): "phar",
		filepath.Join(h.BinDir(), "composer.exe"):       "launcher",
	}

	for path, content := range kept {
		writeTestFile(t, path, content)
	}

	for _, path := range []string{
		filepath.Join(h.ConfigDir(), ".tmp-global.toml-x"),
		filepath.Join(version, ".tmp-php.ini-x"),
		filepath.Join(h.ComposerDir(), ".tmp-composer.phar-x"),
		filepath.Join(h.BinDir(), ".tmp-phpv.exe-x"),
	} {
		writeTestFile(t, path, "half written")
	}

	pointCurrent(t, h, version)

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() of %s = %q, %v, want no folder in use and no error", h.Root(), inUse, err)
	}

	for path, content := range kept {
		assertContent(t, path, content)
	}

	assertEntries(t, h.ConfigDir(), ".old-8.4.toml", ".tmp", "global.toml", "tmp-8.5.toml")
	assertEntries(t, version, "php.ini")
	assertEntries(t, h.ComposerDir(), "composer.phar")
	assertEntries(t, h.BinDir(), "composer.exe")
	assertActive(t, h, "8.5")
}

func TestHome_CleanStaysOutOfALinkedVersionFolder(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	makeFolders(t, h.VersionsDir())

	// A link named like a version is no version of phpv: what it points to
	// belongs to someone else.
	elsewhere := filepath.Join(t.TempDir(), "php-8.6-custom")
	makeFolders(t, elsewhere)
	writeTestFile(t, filepath.Join(elsewhere, ".tmp-build.log"), "not phpv's")

	if err := platform.SetJunction(filepath.Join(h.VersionsDir(), "8.6"), elsewhere); err != nil {
		t.Fatalf("link %s to %s: %v", filepath.Join(h.VersionsDir(), "8.6"), elsewhere, err)
	}

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() of %s = %q, %v, want no folder in use and no error", h.Root(), inUse, err)
	}

	assertEntries(t, elsewhere, ".tmp-build.log")
	assertEntries(t, h.VersionsDir(), "8.6")
}

func TestHome_CleanWithMissingFoldersIsNothingToDo(t *testing.T) {
	t.Parallel()

	onlyVersions := t.TempDir()
	makeFolders(t, onlyVersions, filepath.Join("versions", "8.5"))

	for _, root := range []string{filepath.Join(t.TempDir(), "missing"), t.TempDir(), onlyVersions} {
		h := New(root, Options{})

		if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
			t.Errorf("Clean() of %s with missing folders = %q, %v, want nothing and no error", root, inUse, err)
		}
	}

	assertEntries(t, onlyVersions, "versions")
	assertEntries(t, filepath.Join(onlyVersions, "versions"), "8.5")
}
