package home

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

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

// foundComposer is what a set-aside of a Composer leaves and reports.
type foundComposer struct {
	kept []string
	left []string
}

func TestHome_SetAsideComposerNeverMovesTheCredentials(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		files   []string
		folders []string
		want    foundComposer
	}{
		{name: "both", files: []string{"auth.json", "config.json"}, want: foundComposer{
			kept: []string{"auth.json", "config.json"}, left: []string{"auth.json", "config.json"},
		}},
		{name: "only_auth_json", files: []string{"auth.json"}, want: foundComposer{kept: []string{"auth.json"}, left: []string{"auth.json"}}},
		{name: "only_config_json", files: []string{"config.json"}, want: foundComposer{kept: []string{"config.json"}, left: []string{"config.json"}}},
		{name: "neither", want: foundComposer{kept: []string{}}},
		{name: "in_alphabetical_order_whatever_the_case", files: []string{"Config.json", "auth.json"}, want: foundComposer{
			kept: []string{"auth.json", "Config.json"}, left: []string{"Config.json", "auth.json"},
		}},
		{name: "in_capitals", files: []string{"AUTH.JSON"}, want: foundComposer{kept: []string{"AUTH.JSON"}, left: []string{"AUTH.JSON"}}},
		{name: "a_folder_of_that_name_leaves", folders: []string{"auth.json"}, want: foundComposer{kept: []string{}}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(t.TempDir(), Options{})
			installedComposerFolder(t, h)
			makeFolders(t, h.ComposerDir(), tc.folders...)

			for _, name := range tc.files {
				writeTestFile(t, filepath.Join(h.ComposerDir(), name), "invented "+name)
			}

			aside := mustSetAsideComposer(t, h)

			if diff := cmp.Diff(tc.want.kept, aside.Kept()); diff != "" {
				t.Errorf("Kept() (-want +got):\n%s", diff)
			}

			assertOnlyTheCredentialsStay(t, h, aside, tc.want.left)

			if !aside.Remove() {
				t.Fatalf("Remove() = false, want it gone")
			}

			for _, name := range tc.files {
				assertContent(t, filepath.Join(h.ComposerDir(), name), "invented "+name)
			}
		})
	}
}

// assertOnlyTheCredentialsStay checks that the folder composer holds left and
// nothing else, and that it is gone when left is nil.
func assertOnlyTheCredentialsStay(t *testing.T, h Home, aside ComposerAside, left []string) {
	t.Helper()

	if left == nil {
		assertEntries(t, h.Root(), "bin", filepath.Base(aside.folder))

		return
	}

	assertEntries(t, h.ComposerDir(), left...)
}

func TestHome_SetAsideComposerLeavesTheCredentialsAsTheyWere(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	installedComposerFolder(t, h)

	auth := filepath.Join(h.ComposerDir(), "auth.json")
	writeTestFile(t, auth, "invented token")

	written := time.Date(2020, 5, 17, 10, 30, 0, 0, time.UTC)
	if err := os.Chtimes(auth, written, written); err != nil {
		t.Fatal(err)
	}

	mustSetAsideComposer(t, h).Remove()

	info, err := os.Stat(auth)
	if err != nil {
		t.Fatalf("auth.json after Composer left: %v", err)
	}

	if !info.ModTime().Equal(written) {
		t.Errorf("auth.json was written at %v, want %v, as before", info.ModTime(), written)
	}

	assertContent(t, auth, "invented token")
}

func TestHome_SetAsideComposerRemovesAnEmptyFolder(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	makeFolders(t, h.ComposerDir())

	aside := mustSetAsideComposer(t, h)

	if aside.folder != "" {
		t.Errorf("SetAsideComposer() of an empty folder set %s aside, want nothing", aside.folder)
	}

	assertEntries(t, h.Root())
}

func TestHome_HasComposerCountsAllButTheCredentials(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file func(h Home) string
		want bool
	}{
		{name: "nothing"},
		{name: "only_auth_json", file: func(h Home) string { return filepath.Join(h.ComposerDir(), "auth.json") }},
		{name: "only_config_json", file: func(h Home) string { return filepath.Join(h.ComposerDir(), "Config.json") }},
		{name: "the_launcher", file: func(h Home) string { return h.LauncherPath() }, want: true},
		{name: "composer_phar", file: func(h Home) string { return h.ComposerPharPath() }, want: true},
		{name: "vendor", file: func(h Home) string { return filepath.Join(h.ComposerDir(), "vendor", "autoload.php") }, want: true},
		{name: "composer_json", file: func(h Home) string { return filepath.Join(h.ComposerDir(), "composer.json") }, want: true},
		{name: "composer_lock", file: func(h Home) string { return filepath.Join(h.ComposerDir(), "composer.lock") }, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := New(t.TempDir(), Options{})

			if tc.file != nil {
				path := tc.file(h)
				makeFolders(t, filepath.Dir(path))
				writeTestFile(t, path, "invented")
			}

			got, err := h.HasComposer()
			if err != nil || got != tc.want {
				t.Errorf("HasComposer() = %v, %v, want %v", got, err, tc.want)
			}
		})
	}
}

func TestHome_CleanAfterACutSetAsideRemovesWhatMovedAndKeepsTheCredentials(t *testing.T) {
	t.Parallel()

	// A command stopped half way: part of the folder moved, the rest did not.
	h := New(t.TempDir(), Options{})
	makeFolders(t, h.Root(), filepath.Join(".old-composer-AAAAAA", "vendor"))
	makeFolders(t, h.ComposerDir())
	writeTestFile(t, filepath.Join(h.ComposerDir(), "auth.json"), "invented token")
	writeTestFile(t, h.ComposerPharPath(), "phar")

	if inUse, err := h.Clean(); err != nil || len(inUse) != 0 {
		t.Fatalf("Clean() = %q, %v, want no entry in use and no error", inUse, err)
	}

	assertEntries(t, h.Root(), "composer")
	assertEntries(t, h.ComposerDir(), "auth.json", "composer.phar")
	assertContent(t, filepath.Join(h.ComposerDir(), "auth.json"), "invented token")
}
