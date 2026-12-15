package versions

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform"
)

// assertCurrent fails unless current points at the folder of minor.
func assertCurrent(t *testing.T, h home.Home, minor string) {
	t.Helper()

	target, err := platform.ReadJunction(h.CurrentPath())
	if want := filepath.Join(h.VersionsDir(), minor); err != nil || filepath.Clean(target) != want {
		t.Errorf("current points at %q, %v, want %q", target, err, want)
	}
}

// phpFolder returns a folder with a php.exe, like another PHP in the PATH.
func phpFolder(t *testing.T) string {
	t.Helper()

	dir := filepath.Join(t.TempDir(), "other php")
	if err := os.Mkdir(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	writeFile(t, filepath.Join(dir, "php.exe"), "7.4.33")

	return dir
}

func TestUse_PointsCurrentAtTheVersion(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.4")
	service := New(h, Options{ProductVersion: readPatch, SearchPath: h.CurrentPath()})

	got, err := service.use(t.Context(), "8.5")
	if want := (useResult{Minor: "8.5", Patch: "8.5.13"}); err != nil || got != want {
		t.Errorf("use(8.5) = %+v, %v, want %+v", got, err, want)
	}

	assertCurrent(t, h, "8.5")
}

func TestUse_CreatesAMissingCurrent(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})

	if _, err := New(h, Options{ProductVersion: readPatch}).use(t.Context(), "8.5"); err != nil {
		t.Fatalf("use(8.5) with no current error = %v", err)
	}

	assertCurrent(t, h, "8.5")
}

func TestUse_RefusesAVersionThatIsNotInstalled(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", ".tmp-8.5": ""})
	activate(t, h, "8.4")

	_, err := New(h, Options{ProductVersion: readPatch}).use(t.Context(), "8.5")
	if missing, ok := errors.AsType[*notInstalledError](err); !ok || missing.minor != "8.5" {
		t.Errorf("use(8.5) error = %v, want a *notInstalledError for 8.5", err)
	}

	assertCurrent(t, h, "8.4")
}

func TestUse_LeavesARealCurrentFolderAsItIs(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	if err := os.Mkdir(h.CurrentPath(), 0o750); err != nil {
		t.Fatal(err)
	}

	kept := filepath.Join(h.CurrentPath(), "php.exe")
	writeFile(t, kept, "a PHP that phpv did not install")

	_, err := New(h, Options{ProductVersion: readPatch}).use(t.Context(), "8.5")
	if _, ok := errors.AsType[*platform.NotJunctionError](err); !ok {
		t.Errorf("use(8.5) with a real current folder error = %v, want a *platform.NotJunctionError", err)
	}

	if _, err := os.Stat(kept); err != nil {
		t.Errorf("use(8.5) touched the real current folder: %v", err)
	}
}

func TestUse_RefusesWhatIsNotAMinorVersionBeforeAnyWork(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"", "8", "8.5.1", "8.5 ", `..\8.5`} {
		h := newFolder(t, nil)

		_, err := New(h, Options{ProductVersion: readPatch}).use(t.Context(), value)

		_, invalid := errors.AsType[*home.VersionError](err)
		if !invalid && !errors.Is(err, home.ErrEmptyVersion) {
			t.Errorf("use(%q) error = %v, want ErrEmptyVersion or a *home.VersionError", value, err)
		}

		if _, err := os.Stat(h.Root()); !errors.Is(err, fs.ErrNotExist) {
			t.Errorf("use(%q) created the phpv folder: %v", value, err)
		}
	}
}

func TestUse_StopsWhileAnotherWriterHoldsTheLock(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.4")

	lock, err := h.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		if err := lock.Release(); err != nil {
			t.Error(err)
		}
	}()

	_, err = New(h, Options{ProductVersion: readPatch}).use(t.Context(), "8.5")
	if locked, ok := errors.AsType[*home.LockedError](err); !ok || locked.Path != h.LockPath() {
		t.Errorf("use(8.5) under a held lock error = %v, want a *home.LockedError for %s", err, h.LockPath())
	}

	assertCurrent(t, h, "8.4")
}

func TestUse_CleansWhatEarlierRunsLeft(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13", ".tmp-8.4": "8.4.16"})

	if _, err := New(h, Options{ProductVersion: readPatch}).use(t.Context(), "8.5"); err != nil {
		t.Fatalf("use(8.5) error = %v", err)
	}

	if _, err := os.Stat(filepath.Join(h.VersionsDir(), ".tmp-8.4")); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("use(8.5) left the staging folder of an earlier run: %v", err)
	}
}

func TestCheckPath_TellsWhetherTheFirstPHPIsTheActiveOne(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})
	activate(t, h, "8.5")
	other := phpFolder(t)
	empty := t.TempDir()

	folderNamedPHP := t.TempDir()
	if err := os.Mkdir(filepath.Join(folderNamedPHP, "php.exe"), 0o750); err != nil {
		t.Fatal(err)
	}

	current := h.CurrentPath()
	sep := string(os.PathListSeparator)

	cases := []struct {
		name     string
		path     string
		warning  pathWarning
		otherPHP string
	}{
		{name: "empty_path", path: "", warning: phpNotInPath},
		{name: "no_php", path: empty + sep + folderNamedPHP, warning: phpNotInPath},
		{name: "current_only", path: current, warning: pathOK},
		{name: "current_with_a_final_separator", path: current + string(filepath.Separator), warning: pathOK},
		{name: "current_after_folders_without_php", path: sep + empty + sep + sep + folderNamedPHP + sep + current, warning: pathOK},
		{name: "current_before_another", path: current + sep + other, warning: pathOK},
		{name: "another_before_current", path: other + sep + current, warning: otherPHPFirst, otherPHP: other},
		{name: "another_only", path: empty + sep + other, warning: otherPHPFirst, otherPHP: other},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			warning, otherPHP := New(h, Options{SearchPath: tc.path}).checkPath()
			if warning != tc.warning || otherPHP != tc.otherPHP {
				t.Errorf("checkPath() with PATH %q = %q, %q, want %q, %q", tc.path, warning, otherPHP, tc.warning, tc.otherPHP)
			}
		})
	}
}

func TestUse_AnUnreadablePatchIsEmpty(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": ""})

	got, err := New(h, Options{ProductVersion: readPatch}).use(t.Context(), "8.5")
	if err != nil || got.Minor != "8.5" || got.Patch != "" {
		t.Errorf("use(8.5) of a version without php.exe = %+v, %v, want 8.5 with an empty patch", got, err)
	}

	assertCurrent(t, h, "8.5")
}

func TestUse_AVolumeWithoutJunctionsLeavesCurrentWhereItWas(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.4")

	_, err := New(h, Options{ProductVersion: readPatch, CheckJunctionVolume: refusingVolume}).use(t.Context(), "8.5")
	if unsupported, ok := errors.AsType[*platform.JunctionUnsupportedError](err); !ok || unsupported.Folder != h.Root() {
		t.Errorf("use(8.5) error = %v, want a *platform.JunctionUnsupportedError for %s", err, h.Root())
	}

	assertCurrent(t, h, "8.4")
}

func TestUse_ChecksTheVolumeOfThePhpvFolder(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": "8.5.13"})

	var checked []string

	service := New(h, Options{ProductVersion: readPatch, CheckJunctionVolume: func(dir string) error {
		checked = append(checked, dir)

		return nil
	}})

	if _, err := service.use(t.Context(), "8.5"); err != nil {
		t.Fatalf("use(8.5) error = %v", err)
	}

	if want := []string{h.Root()}; !slices.Equal(checked, want) {
		t.Errorf("use(8.5) checked the volumes of %q, want %q", checked, want)
	}
}
