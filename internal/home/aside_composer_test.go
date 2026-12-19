package home

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// installedComposerFolder writes the files of a Composer in h: the launcher
// beside phpv.exe in bin, and composer.phar, a composer.json and the command
// of a global package in the folder composer.
func installedComposerFolder(t *testing.T, h Home) {
	t.Helper()

	makeFolders(t, h.BinDir())
	makeFolders(t, h.ComposerDir(), filepath.Join("vendor", "bin"))
	writeTestFile(t, h.LauncherPath(), "launcher")
	writeTestFile(t, filepath.Join(h.BinDir(), "phpv.exe"), "phpv")
	writeTestFile(t, h.ComposerPharPath(), "phar")
	writeTestFile(t, filepath.Join(h.ComposerDir(), "composer.json"), `{"require": {"laravel/installer": "^5"}}`)
	writeTestFile(t, filepath.Join(h.ComposerBinDir(), "laravel.bat"), "laravel")
}

// mustSetAsideComposer sets Composer aside, and checks that its parts land
// where the names say: the launcher in bin as .old-composer.exe-<random>,
// and the folder in the phpv folder as .old-composer-<random>.
func mustSetAsideComposer(t *testing.T, h Home) ComposerAside {
	t.Helper()

	aside, err := h.SetAsideComposer()
	if err != nil {
		t.Fatalf("SetAsideComposer() in %s error = %v", h.Root(), err)
	}

	for path, want := range map[string][2]string{
		aside.launcher: {h.BinDir(), ".old-composer.exe-"},
		aside.folder:   {h.Root(), ".old-composer-"},
	} {
		if path == "" {
			continue
		}

		dir, name := filepath.Split(path)
		if filepath.Clean(dir) != want[0] || !strings.HasPrefix(name, want[1]) || len(name) == len(want[1]) {
			t.Errorf("SetAsideComposer() put a part at %s, want %s<random> in %s", path, want[1], want[0])
		}
	}

	return aside
}

func TestHome_SetAsideComposerMovesTheLauncherAndTheFolderThenRemovesThem(t *testing.T) {
	t.Parallel()

	h := New(filepath.Join(t.TempDir(), "phpv ñandú"), Options{})
	installedComposerFolder(t, h)
	makeFolders(t, h.Root(), "versions", "config")

	aside := mustSetAsideComposer(t, h)

	if aside.launcher == "" || aside.folder == "" {
		t.Fatalf("SetAsideComposer() of a Composer with its launcher and its folder = %+v, want both parts", aside)
	}

	assertContent(t, aside.launcher, "launcher")
	assertContent(t, filepath.Join(aside.folder, "composer.phar"), "phar")
	assertContent(t, filepath.Join(aside.folder, "vendor", "bin", "laravel.bat"), "laravel")
	assertEntries(t, h.BinDir(), filepath.Base(aside.launcher), "phpv.exe")
	assertEntries(t, h.Root(), "bin", "config", filepath.Base(aside.folder), "versions")

	if !aside.Remove() {
		t.Fatalf("Remove() of Composer set aside = false, want it gone")
	}

	assertEntries(t, h.BinDir(), "phpv.exe")
	assertEntries(t, h.Root(), "bin", "config", "versions")
}

func TestHome_SetAsideComposerSetsAsideWhatThereIsAndNothingElse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		launcher  bool
		folder    bool
		wantBin   []string
		wantAside []string
	}{
		{name: "only_the_launcher", launcher: true, wantBin: []string{"phpv.exe"}},
		{name: "only_the_folder", folder: true, wantBin: []string{"phpv.exe"}},
		{name: "neither", wantBin: []string{"phpv.exe"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(t.TempDir(), Options{})
			makeFolders(t, h.BinDir())
			writeTestFile(t, filepath.Join(h.BinDir(), "phpv.exe"), "phpv")

			if tc.launcher {
				writeTestFile(t, h.LauncherPath(), "launcher")
			}

			if tc.folder {
				makeFolders(t, h.ComposerDir())
				writeTestFile(t, h.ComposerPharPath(), "phar")
			}

			aside := mustSetAsideComposer(t, h)

			if (aside.launcher != "") != tc.launcher || (aside.folder != "") != tc.folder {
				t.Errorf("SetAsideComposer() = %+v, want the launcher set aside: %v, and the folder: %v", aside, tc.launcher, tc.folder)
			}

			if !aside.Remove() {
				t.Errorf("Remove() = false, want it gone")
			}

			assertEntries(t, h.BinDir(), "phpv.exe")
			assertEntries(t, h.Root(), "bin")
		})
	}
}

func TestHome_SetAsideComposerGivesEachCallANameOfItsOwn(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	installedComposerFolder(t, h)

	first := mustSetAsideComposer(t, h)

	// A second Composer installed while the first is in use, or left for a
	// later run.
	installedComposerFolder(t, h)

	second := mustSetAsideComposer(t, h)

	if first.launcher == second.launcher || first.folder == second.folder {
		t.Errorf("SetAsideComposer() twice gave %+v and %+v, want names of their own", first, second)
	}

	assertEntries(t, h.Root(), "bin", filepath.Base(first.folder), filepath.Base(second.folder))
}

func TestHome_CleanRemovesTheComposerLeftAsideAndNothingThatLooksLikeIt(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	installedComposerFolder(t, h)
	aside := mustSetAsideComposer(t, h)

	// What stays: a Composer that is installed, and names that only look
	// like what phpv sets aside.
	installedComposerFolder(t, h)
	makeFolders(t, h.Root(), ".old-composerx", ".old-8.5-AAAAAA", "versions")
	writeTestFile(t, filepath.Join(h.BinDir(), ".old-composer.exe"), "no suffix")
	writeTestFile(t, filepath.Join(h.Root(), ".old-composer.exe-AAAAAA"), "not in bin")

	inUse, err := h.Clean()
	if err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() with Composer set aside = %q, %v, want no entry in use and no error", inUse, err)
	}

	if diff := cmp.Diff([]string{".old-8.5-AAAAAA", ".old-composer.exe-AAAAAA", ".old-composerx", "bin", "composer", "versions"}, entryNames(t, h.Root())); diff != "" {
		t.Errorf("entries of %s after Clean() (-want +got):\n%s", h.Root(), diff)
	}

	assertEntries(t, h.BinDir(), ".old-composer.exe", "composer.exe", "phpv.exe")

	if aside.launcher == "" || aside.folder == "" {
		t.Errorf("SetAsideComposer() = %+v, want both parts, so Clean has something to remove", aside)
	}
}

// entryNames returns the names of the entries of dir, sorted.
func entryNames(t *testing.T, dir string) []string {
	t.Helper()

	entries, err := readLeftovers(dir)
	if err != nil {
		t.Fatal(err)
	}

	names := []string{}
	for _, entry := range entries {
		names = append(names, entry.Name())
	}

	return names
}
