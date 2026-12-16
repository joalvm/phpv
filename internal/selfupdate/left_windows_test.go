package selfupdate

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// TestCommands_AZipThatAnotherProgramHoldsDoesNotFailAnUpdateThatIsDone
// holds the zip open from the moment its download ends, as an antivirus
// does: the update is done, and only --verbose says that the zip stayed.
func TestCommands_AZipThatAnotherProgramHoldsDoesNotFailAnUpdateThatIsDone(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1").withLauncher(t, "v0.1.0")

	// An update with its zip on disk waits for a phpv.exe that another
	// program holds, so the test has that long to open the zip, on a machine
	// as slow as it wants, and frees phpv.exe once it has.
	held := holdZip(t, filepath.Dir(u.exe), platformtest.HoldOpen(t, u.exe))

	service := func() (*Service, error) { return New(testClient(), u.opts), nil }

	got := runCommand(t, i18n.English, service, "self-update", "--verbose")

	zip := held()
	if zip == "" {
		t.Fatal("the update ended before the test could hold its zip")
	}

	if line := "DONE phpv updated from v0.1.0 to v0.1.1."; got.code != 0 || !strings.HasSuffix(withoutDots(got.stdout), line) {
		t.Errorf("phpv self-update with its zip held = exit %d, stdout %q, want exit 0 and %q", got.code, got.stdout, line)
	}

	if !strings.HasPrefix(got.stderr, "\n  could not remove a temporary file of the update: ") || !strings.Contains(got.stderr, zip) {
		t.Errorf("phpv self-update --verbose with its zip held: stderr %q, want a detail that names %s", got.stderr, zip)
	}

	assertEntries(t, filepath.Dir(u.exe), filepath.Base(zip), "phpv.exe", "phpv.exe.old")
	assertContent(t, oldPath(u.exe), oldPhpv)
	assertContent(t, u.home.LauncherVersionPath(), "v0.1.1")

	assertContent(t, u.exe, newPhpv(t))
}

// holdZip waits for the zip of an update to come whole into dir, holds it
// open until the test ends, and then calls taken. The function it returns
// ends the wait, and gives the path of the zip, or nothing when none came.
func holdZip(t *testing.T, dir string, taken func()) (end func() string) {
	t.Helper()

	held := make(chan string, 1)
	ended := make(chan struct{})

	go func() {
		defer close(held)

		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()

		for {
			if zip, file := openZip(dir); file != nil {
				t.Cleanup(func() { _ = file.Close() })

				held <- zip

				taken()

				return
			}

			select {
			case <-ticker.C:
			case <-ended:
				return
			}
		}
	}()

	return func() string {
		close(ended)

		return <-held
	}
}

// openZip opens the zip that an update downloaded into dir, and returns no
// file while there is none. The update creates the zip empty before it
// downloads it, and puts the whole one in its place.
func openZip(dir string) (path string, file *os.File) {
	zips, _ := filepath.Glob(filepath.Join(dir, ".tmp-phpv.exe-*.zip"))
	for _, zip := range zips {
		info, err := os.Stat(zip)
		if err != nil || info.Size() == 0 {
			continue
		}

		if file, err := os.Open(zip); err == nil {
			return zip, file
		}
	}

	return "", nil
}
