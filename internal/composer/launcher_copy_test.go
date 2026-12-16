package composer

import (
	"bytes"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
)

// writeBinary writes the phpv binary of a test, a file with content, in a
// folder of its own, and returns its path.
func writeBinary(t *testing.T, content string) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "phpv.exe")
	if err := os.WriteFile(path, []byte(content), 0o700); err != nil {
		t.Fatalf("write the phpv binary %s: %v", path, err)
	}

	return path
}

// putLauncher writes the copy of the launcher in the bin folder of h, with
// the version file that says version, and no version file for "".
func putLauncher(t *testing.T, h home.Home, content, version string) {
	t.Helper()

	if err := os.MkdirAll(h.BinDir(), 0o750); err != nil {
		t.Fatalf("create %s: %v", h.BinDir(), err)
	}

	if err := os.WriteFile(h.LauncherPath(), []byte(content), 0o700); err != nil {
		t.Fatalf("write %s: %v", h.LauncherPath(), err)
	}

	if version == "" {
		return
	}

	if err := os.WriteFile(h.LauncherVersionPath(), []byte(version), 0o600); err != nil {
		t.Fatalf("write %s: %v", h.LauncherVersionPath(), err)
	}
}

// assertLauncher fails the test unless the copy of the launcher in h holds
// content and its version file holds version, and bin holds nothing else.
func assertLauncher(t *testing.T, h home.Home, content, version string) {
	t.Helper()

	assertFileText(t, h.LauncherPath(), content)
	assertFileText(t, h.LauncherVersionPath(), version)

	entries, err := os.ReadDir(h.BinDir())
	if err != nil {
		t.Fatalf("list %s: %v", h.BinDir(), err)
	}

	if len(entries) != 2 {
		t.Errorf("%s holds %d entries, want the copy and its version file alone", h.BinDir(), len(entries))
	}
}

func assertFileText(t *testing.T, path, want string) {
	t.Helper()

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	if string(got) != want {
		t.Errorf("%s holds %q, want %q", path, got, want)
	}
}

func TestCopyLauncher_CopiesTheBinaryAndItsVersionIntoAnEmptyBin(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	exe := writeBinary(t, "the phpv binary")

	copied, err := newService(h, "").CopyLauncher(exe, "v0.1.0")
	if err != nil || !copied {
		t.Fatalf("CopyLauncher into an empty bin = %v, %v, want true", copied, err)
	}

	assertLauncher(t, h, "the phpv binary", "v0.1.0")

	want, got := mustStat(t, exe).Mode(), mustStat(t, h.LauncherPath()).Mode()
	if got != want {
		t.Errorf("mode of the copy = %v, want the mode of the binary, %v", got, want)
	}
}

func mustStat(t *testing.T, path string) os.FileInfo {
	t.Helper()

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat %s: %v", path, err)
	}

	return info
}

func TestCopyLauncher_CopiesNothingWhenTheVersionAndTheSizeMatch(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	exe := writeBinary(t, "new binary")

	// The same size and the same version: the copy counts as current, even
	// though its bytes differ, since phpv compares the version file and the
	// size, and reads none of the content.
	putLauncher(t, h, "old binary", "v0.1.0")

	copied, err := newService(h, "").CopyLauncher(exe, "v0.1.0")
	if err != nil || copied {
		t.Fatalf("CopyLauncher of a current copy = %v, %v, want false", copied, err)
	}

	assertLauncher(t, h, "old binary", "v0.1.0")
}

func TestCopyLauncher_CopiesAgainWhatDiffers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		content string
		version string
	}{
		{name: "another_version", content: "old binary", version: "v0.0.9"},
		{name: "another_size", content: "a shorter one", version: "v0.1.0"},
		{name: "no_version_file", content: "old binary", version: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			exe := writeBinary(t, "new binary")
			putLauncher(t, h, tc.content, tc.version)

			copied, err := newService(h, "").CopyLauncher(exe, "v0.1.0")
			if err != nil || !copied {
				t.Fatalf("CopyLauncher over %q with version %q = %v, %v, want true", tc.content, tc.version, copied, err)
			}

			assertLauncher(t, h, "new binary", "v0.1.0")
		})
	}
}

func TestCopyLauncher_KeepsTheOldCopyWhenTheBinaryCannotBeRead(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	putLauncher(t, h, "old binary", "v0.0.9")

	missing := filepath.Join(t.TempDir(), "phpv.exe")

	copied, err := newService(h, "").CopyLauncher(missing, "v0.1.0")
	if err == nil || copied || !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), missing) {
		t.Fatalf("CopyLauncher of a missing binary = %v, %v, want false and an error that names %s", copied, err, missing)
	}

	assertLauncher(t, h, "old binary", "v0.0.9")
}

func TestRefreshLauncher_ChangesNothingWithoutACopy(t *testing.T) {
	t.Parallel()

	h := newHome(t)

	copied, err := newService(h, "").RefreshLauncher(writeBinary(t, "new binary"), "v0.1.0")
	if err != nil || copied {
		t.Fatalf("RefreshLauncher without composer.exe = %v, %v, want false", copied, err)
	}

	if _, err := os.Stat(h.BinDir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stat of bin after RefreshLauncher without composer.exe = %v, want no folder", err)
	}
}

func TestRefreshLauncher_ChangesNothingForAVersionThatIsNoRelease(t *testing.T) {
	t.Parallel()

	versions := []string{
		"(devel)", "", "v0.1.1-0.20261211093000-3f2a9c1d4e5b", "v0.0.0-20261211093000-3f2a9c1d4e5b",
		"v0.1.0-rc.1", "v0.1.0+dirty", "0.1.0", "v0.1", "v0.1.0.1", "v1.x.0",
	}

	for _, version := range versions {
		t.Run(strings.NewReplacer("(", "", ")", "", "+", "_", ".", "_", "-", "_").Replace("version_"+version), func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			putLauncher(t, h, "old binary", "v0.0.9")

			copied, err := newService(h, "").RefreshLauncher(writeBinary(t, "new binary"), version)
			if err != nil || copied {
				t.Fatalf("RefreshLauncher with version %q = %v, %v, want false", version, copied, err)
			}

			assertLauncher(t, h, "old binary", "v0.0.9")
		})
	}
}

func TestRefreshLauncher_ChangesNothingWhenTheVersionIsTheCopys(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	putLauncher(t, h, "old binary", "v0.1.0")

	// A different size, which CopyLauncher would copy: a refresh reads the
	// version file alone.
	copied, err := newService(h, "").RefreshLauncher(writeBinary(t, "another size"), "v0.1.0")
	if err != nil || copied {
		t.Fatalf("RefreshLauncher with the version of the copy = %v, %v, want false", copied, err)
	}

	assertLauncher(t, h, "old binary", "v0.1.0")
}

func TestRefreshLauncher_CopiesWhenTheVersionDiffers(t *testing.T) {
	t.Parallel()

	for _, version := range []string{"v0.0.9", ""} {
		t.Run("copy_of_"+strings.ReplaceAll("version_"+version, ".", "_"), func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			putLauncher(t, h, "old binary", version)

			copied, err := newService(h, "").RefreshLauncher(writeBinary(t, "new binary"), "v0.1.0")
			if err != nil || !copied {
				t.Fatalf("RefreshLauncher over the version %q = %v, %v, want true", version, copied, err)
			}

			assertLauncher(t, h, "new binary", "v0.1.0")
		})
	}
}

func TestRefreshLauncher_ReturnsTheErrorOfACopyThatFails(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	putLauncher(t, h, "old binary", "v0.0.9")

	copied, err := newService(h, "").RefreshLauncher(filepath.Join(t.TempDir(), "gone.exe"), "v0.1.0")
	if err == nil || copied {
		t.Fatalf("RefreshLauncher of a binary that is gone = %v, %v, want false and an error", copied, err)
	}

	assertLauncher(t, h, "old binary", "v0.0.9")
}

func TestRefreshLauncher_ReturnsTheErrorOfAVersionFileThatCannotBeRead(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	putLauncher(t, h, "old binary", "")

	// A folder where the version file belongs: reading it fails for another
	// reason than a missing file, which a refresh would copy over.
	if err := os.Mkdir(h.LauncherVersionPath(), 0o750); err != nil {
		t.Fatal(err)
	}

	copied, err := newService(h, "").RefreshLauncher(writeBinary(t, "new binary"), "v0.1.0")
	if err == nil || copied || errors.Is(err, os.ErrNotExist) {
		t.Fatalf("RefreshLauncher with an unreadable version file = %v, %v, want false and an error", copied, err)
	}

	assertFileText(t, h.LauncherPath(), "old binary")
}

func TestErrorTable_LauncherInUseNamesTheFileAndWhatToDo(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "bin", "composer.exe")

	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{
			name: "english",
			lang: i18n.English,
			want: consoletest.ErrorBlock("Could not replace "+path+", because Composer is running", "Close Composer and run phpv setup again"),
		},
		{
			name: "spanish",
			lang: "es",
			want: consoletest.ErrorBlock("No se pudo reemplazar "+path+", porque Composer está en ejecución", "Cierra Composer y ejecuta phpv setup de nuevo"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			translator, err := i18n.New(tc.lang)
			if err != nil {
				t.Fatal(err)
			}

			var stdout, stderr bytes.Buffer

			out := console.New(console.Options{Stdout: &stdout, Stderr: &stderr, Stdin: strings.NewReader(""), Translator: translator})

			code := out.Report(&launcherInUseError{path: path, err: os.ErrPermission}, ErrorTable())
			if code != 1 || stdout.Len() != 0 || stderr.String() != tc.want {
				t.Errorf("the error of a launcher in use = exit %d, stdout %q, stderr %q, want exit 1 and %q on stderr", code, stdout.String(), stderr.String(), tc.want)
			}
		})
	}
}

func TestSwapLauncher_ATempFileThatVanishedIsNoLauncherInUse(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	putLauncher(t, h, "old binary", "v0.0.9")

	// Another phpv that cleans bin removes the temporary file of a copy
	// that is still on its way: the rename then has no file to move.
	gone := filepath.Join(h.BinDir(), ".tmp-composer.exe-vanished")

	err := newService(h, "").swapLauncher(gone)
	if !errors.Is(err, fs.ErrNotExist) || IsLauncherInUse(err) {
		t.Fatalf("swapLauncher(%q) = %v, want an error that matches fs.ErrNotExist and is no launcher in use", gone, err)
	}

	assertLauncher(t, h, "old binary", "v0.0.9")
}
