package home

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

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

	// A temporary file of bin goes once it is old enough that no phpv still
	// writes it.
	makeOld(t, filepath.Join(h.BinDir(), ".tmp-phpv.exe-x"), time.Hour)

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

// leftLog records what Clean tells Options.Left.
type leftLog struct {
	calls []leftCall
}

type leftCall struct {
	path   string
	reason error
}

func (l *leftLog) add(path string, reason error) {
	l.calls = append(l.calls, leftCall{path: path, reason: reason})
}

// paths returns the path of each call, in order.
func (l *leftLog) paths() []string {
	paths := []string{}
	for _, call := range l.calls {
		paths = append(paths, call.path)
	}

	return paths
}

// makeOld sets the modification time of path to age before now, so a test
// needs no wait for a file to grow old.
func makeOld(t *testing.T, path string, age time.Duration) {
	t.Helper()

	when := time.Now().Add(-age)
	if err := os.Chtimes(path, when, when); err != nil {
		t.Fatalf("make %s %v old: %v", path, age, err)
	}
}

// cleanBin writes a temporary file in the bin folder of a new Home with the
// options tempAge and Left, makes it fileAge old, and runs Clean. It returns
// the Home, the path of the file and what Clean told Left.
func cleanBin(t *testing.T, tempAge, fileAge time.Duration) (Home, string, *leftLog) {
	t.Helper()

	log := new(leftLog)
	h := New(t.TempDir(), Options{TempAge: tempAge, Left: log.add})
	makeFolders(t, h.BinDir())

	temp := filepath.Join(h.BinDir(), ".tmp-composer.exe-K3LQ7A")
	writeTestFile(t, temp, "being written")
	writeTestFile(t, filepath.Join(h.BinDir(), "composer.exe"), "launcher")
	makeOld(t, temp, fileAge)

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() with a temporary file %v old in bin = %q, %v, want no folder in use and no error", fileAge, inUse, err)
	}

	return h, temp, log
}

func TestHome_CleanLeavesATemporaryFileOfBinYoungerThanTheAge(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		tempAge time.Duration
		fileAge time.Duration
	}{
		{name: "written_now"},
		{name: "just_under_the_default_age", fileAge: 50 * time.Second},
		{name: "older_than_the_default_but_younger_than_the_age_set", tempAge: time.Hour, fileAge: 2 * time.Minute},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, temp, log := cleanBin(t, tc.tempAge, tc.fileAge)

			assertContent(t, temp, "being written")
			assertEntries(t, h.BinDir(), ".tmp-composer.exe-K3LQ7A", "composer.exe")

			if diff := cmp.Diff([]string{temp}, log.paths()); diff != "" {
				t.Fatalf("paths that Clean told Left (-want +got):\n%s", diff)
			}

			if reason := log.calls[0].reason; !errors.Is(reason, errYoung) {
				t.Errorf("reason that Clean gave Left for a young file = %v, want %v", reason, errYoung)
			}
		})
	}
}

func TestHome_CleanRemovesATemporaryFileOfBinOlderThanTheAge(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		tempAge time.Duration
		fileAge time.Duration
	}{
		{name: "older_than_the_default_age", fileAge: 2 * time.Minute},
		{name: "older_than_the_age_set", tempAge: time.Hour, fileAge: 2 * time.Hour},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, _, log := cleanBin(t, tc.tempAge, tc.fileAge)

			assertEntries(t, h.BinDir(), "composer.exe")

			if len(log.calls) != 0 {
				t.Errorf("Clean() of a file that went told Left %v, want nothing", log.paths())
			}
		})
	}
}

func TestHome_CleanRemovesTheTemporaryFileOfBinOnceItIsOldEnough(t *testing.T) {
	t.Parallel()

	var log leftLog

	h := New(t.TempDir(), Options{Left: log.add})
	makeFolders(t, h.BinDir())

	temp := filepath.Join(h.BinDir(), ".tmp-phpv.exe-K3LQ7A")
	writeTestFile(t, temp, "being written")

	if _, err := h.Clean(); err != nil {
		t.Fatalf("Clean() of a file written now error = %v", err)
	}

	assertEntries(t, h.BinDir(), ".tmp-phpv.exe-K3LQ7A")

	makeOld(t, temp, 2*defaultTempAge)

	if _, err := h.Clean(); err != nil {
		t.Fatalf("Clean() of the same file, older than the age, error = %v", err)
	}

	assertEntries(t, h.BinDir())

	if diff := cmp.Diff([]string{temp}, log.paths()); diff != "" {
		t.Errorf("paths that the two Clean calls told Left, once for the young file and none for the old one (-want +got):\n%s", diff)
	}
}

func TestHome_CleanRemovesAYoungTemporaryEntryOutsideBin(t *testing.T) {
	t.Parallel()

	var log leftLog

	h := New(t.TempDir(), Options{Left: log.add})
	version := filepath.Join(h.VersionsDir(), "8.5")
	makeFolders(t, h.Root(), filepath.Join("versions", "8.5"), filepath.Join("versions", ".tmp-8.4"), "config", "composer")

	// These are written under the lock, so no other phpv writes them now:
	// the age rule is for bin only.
	for _, path := range []string{
		filepath.Join(h.ConfigDir(), ".tmp-global.toml-x"),
		filepath.Join(h.ComposerDir(), ".tmp-composer.phar-x"),
		filepath.Join(version, ".tmp-php.ini-x"),
		filepath.Join(h.VersionsDir(), ".tmp-8.4", "php.exe"),
		filepath.Join(h.VersionsDir(), ".tmp-8.4.zip"),
	} {
		writeTestFile(t, path, "half written")
	}

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() = %q, %v, want no folder in use and no error", inUse, err)
	}

	assertEntries(t, h.ConfigDir())
	assertEntries(t, h.ComposerDir())
	assertEntries(t, version)
	assertEntries(t, h.VersionsDir(), "8.5")

	if len(log.calls) != 0 {
		t.Errorf("Clean() of young entries that went told Left %v, want nothing", log.paths())
	}
}

func TestHome_CleanWithoutLeftBehavesTheSame(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	makeFolders(t, h.BinDir())

	young := filepath.Join(h.BinDir(), ".tmp-composer.exe-young")
	old := filepath.Join(h.BinDir(), ".tmp-phpv.exe-old")
	writeTestFile(t, young, "being written")
	writeTestFile(t, old, "left by a killed phpv")
	makeOld(t, old, time.Hour)

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() with no Left = %q, %v, want no folder in use and no error", inUse, err)
	}

	assertEntries(t, h.BinDir(), ".tmp-composer.exe-young")
}
