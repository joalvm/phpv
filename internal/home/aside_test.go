package home

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestHome_SetAsideThenRemoveAFreeFolder(t *testing.T) {
	t.Parallel()

	h := New(filepath.Join(t.TempDir(), "phpv ñandú"), Options{})
	version := filepath.Join(h.VersionsDir(), "8.5")
	makeFolders(t, version, "ext")
	writeTestFile(t, filepath.Join(version, "php.exe"), "8.5.12")
	writeTestFile(t, filepath.Join(version, "ext", "php_curl.dll"), "curl")
	makeFolders(t, h.VersionsDir(), "8.4")

	aside := mustSetAside(t, h, "8.5")

	assertContent(t, filepath.Join(aside.Path(), "php.exe"), "8.5.12")
	assertInstalled(t, h, "8.4")

	removed, err := aside.Remove()
	if err != nil || !removed {
		t.Fatalf("Remove() of %s = %v, %v, want true, nil", aside.Path(), removed, err)
	}

	assertEntries(t, h.VersionsDir(), "8.4")
}

func TestHome_SetAsideGivesEachFolderANameOfItsOwn(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	version := filepath.Join(h.VersionsDir(), "8.5")

	makeFolders(t, version)
	first := mustSetAside(t, h, "8.5")

	// A second update sets aside the next patch while the folder of the
	// first may still be in use.
	makeFolders(t, version)
	second := mustSetAside(t, h, "8.5")

	if first.Path() == second.Path() {
		t.Errorf("SetAside(%q) twice gave the same folder %s, want two", "8.5", first.Path())
	}

	assertEntries(t, h.VersionsDir(), filepath.Base(first.Path()), filepath.Base(second.Path()))
}

func TestHome_SetAsideAMissingVersionIsNotExist(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	makeFolders(t, h.VersionsDir(), "8.4")

	_, err := h.SetAside("8.5")
	if !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("SetAside(%q) of a missing version error = %v, want one that matches fs.ErrNotExist", "8.5", err)
	}

	if _, ok := errors.AsType[*InUseError](err); ok {
		t.Errorf("SetAside(%q) of a missing version error = %v, want no *InUseError", "8.5", err)
	}

	assertEntries(t, h.VersionsDir(), "8.4")
}

func TestHome_SetAsideRefusesWhatIsNotAMinorVersion(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	makeFolders(t, h.VersionsDir(), ".tmp-8.5")

	if _, err := h.SetAside(""); !errors.Is(err, ErrEmptyVersion) {
		t.Errorf("SetAside(\"\") error = %v, want ErrEmptyVersion", err)
	}

	for _, value := range []string{"../8.5", ".tmp-8.5", "8.5/.."} {
		if _, err := h.SetAside(value); !isVersionError(err, value) {
			t.Errorf("SetAside(%q) error = %v, want a *VersionError with the value", value, err)
		}
	}

	assertEntries(t, h.VersionsDir(), ".tmp-8.5")
}

func TestAside_RemoveDeletesTheProgramsOfEveryFolder(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	version := filepath.Join(h.VersionsDir(), "8.5")
	makeFolders(t, version, "tools", "php.exe.d")

	for _, name := range []string{"php.exe", "PHPDBG.EXE", filepath.Join("tools", "helper.exe"), "php8.dll", "php.exe.txt"} {
		writeTestFile(t, filepath.Join(version, name), name)
	}

	aside := mustSetAside(t, h, "8.5")

	removed, err := aside.Remove()
	if err != nil || !removed {
		t.Fatalf("Remove() of %s = %v, %v, want true, nil", aside.Path(), removed, err)
	}

	assertEntries(t, h.VersionsDir())
}

func TestInUseError_NamesTheFolder(t *testing.T) {
	t.Parallel()

	folder := filepath.Join("phpv", "versions", "8.5")
	err := &InUseError{Path: folder, Err: fs.ErrPermission}

	if !strings.Contains(err.Error(), folder) || !errors.Is(err, fs.ErrPermission) {
		t.Errorf("InUseError.Error() = %q, want it to name %s and to match its cause", err.Error(), folder)
	}
}

// mustSetAside sets the folder of minor aside, and checks that it lands
// in versions under a name that starts with .old-<minor>-.
func mustSetAside(t *testing.T, h Home, minor string) Aside {
	t.Helper()

	aside, err := h.SetAside(minor)
	if err != nil {
		t.Fatalf("SetAside(%q) in %s error = %v", minor, h.Root(), err)
	}

	dir, name := filepath.Split(aside.Path())
	if filepath.Clean(dir) != h.VersionsDir() || !strings.HasPrefix(name, ".old-"+minor+"-") {
		t.Errorf("SetAside(%q).Path() = %q, want .old-%s-<random> in %s", minor, aside.Path(), minor, h.VersionsDir())
	}

	return aside
}

func TestHome_SetAsidePreviousUsesItsOwnPrefixAndLeavesNoVersion(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	makeFolders(t, h.VersionsDir(), "8.4", "8.5")
	writeTestFile(t, filepath.Join(h.VersionsDir(), "8.5", "php.exe"), "8.5.12")

	aside, err := h.SetAsidePrevious("8.5")
	if err != nil {
		t.Fatalf("SetAsidePrevious(%q) in %s error = %v", "8.5", h.Root(), err)
	}

	dir, name := filepath.Split(aside.Path())
	if filepath.Clean(dir) != h.VersionsDir() || !strings.HasPrefix(name, ".prev-8.5-") {
		t.Errorf("SetAsidePrevious(%q).Path() = %q, want .prev-8.5-<random> in %s", "8.5", aside.Path(), h.VersionsDir())
	}

	assertContent(t, filepath.Join(aside.Path(), "php.exe"), "8.5.12")
	assertInstalled(t, h, "8.4")

	if _, err := h.SetAsidePrevious("8.6"); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("SetAsidePrevious(%q) of a missing version error = %v, want one that matches fs.ErrNotExist", "8.6", err)
	}

	if _, err := h.SetAsidePrevious("../8.5"); !isVersionError(err, "../8.5") {
		t.Errorf("SetAsidePrevious(%q) error = %v, want a *VersionError with the value", "../8.5", err)
	}
}

func TestHome_RetirePreviousLeavesNoFolderThatCleanPutsBack(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{ProductVersion: fileVersion})
	writeVersion(t, h, "8.5", "8.5.13")
	writeVersion(t, h, ".prev-8.5-AAAAAA", "8.5.12")
	writeVersion(t, h, ".prev-8.5-BBBBBB", "8.5.11")
	writeVersion(t, h, ".prev-8.4-CCCCCC", "8.4.16")

	if err := h.RetirePrevious("8.5"); err != nil {
		t.Fatalf("RetirePrevious(%q) in %s error = %v", "8.5", h.Root(), err)
	}

	entries, err := readLeftovers(h.VersionsDir())
	if err != nil {
		t.Fatal(err)
	}

	var old []string

	for _, entry := range entries {
		switch name := entry.Name(); {
		case strings.HasPrefix(name, ".prev-8.5-"):
			t.Errorf("RetirePrevious(%q) left %s", "8.5", name)
		case strings.HasPrefix(name, ".old-8.5-"):
			old = append(old, name)
		}
	}

	if len(old) != 2 {
		t.Errorf("RetirePrevious(%q) made the .old- folders %q, want 2", "8.5", old)
	}

	// The update of 8.4 stays its own, and puts 8.4 back.
	if err := os.RemoveAll(filepath.Join(h.VersionsDir(), "8.5")); err != nil {
		t.Fatal(err)
	}

	if _, err := h.Clean(); err != nil {
		t.Fatalf("Clean() of %s error = %v", h.Root(), err)
	}

	assertEntries(t, h.VersionsDir(), "8.4")

	if err := h.RetirePrevious("../8.5"); !isVersionError(err, "../8.5") {
		t.Errorf("RetirePrevious(%q) error = %v, want a *VersionError with the value", "../8.5", err)
	}
}
