package selfupdate

import (
	"crypto/rand"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/selfupdate/selfupdatetest"
)

// TestCommands_AZipThatAnotherProgramHoldsDoesNotFailAnUpdateThatIsDone
// holds the zip open from the moment its download ends, as an antivirus
// does: the update is done, and only --verbose says that the zip stayed.
func TestCommands_AZipThatAnotherProgramHoldsDoesNotFailAnUpdateThatIsDone(t *testing.T) {
	t.Parallel()

	// Megabytes that do not compress keep phpv busy taking phpv.exe out of
	// the zip for far longer than the test needs to open it.
	padding := make([]byte, 16<<20)
	_, _ = rand.Read(padding)

	fresh := selfupdatetest.PhpvExe(t, runtime.GOARCH, string(padding))
	release := selfupdatetest.Release{
		Version: "v0.1.1",
		Zips:    map[string][]byte{runtime.GOARCH: selfupdatetest.PhpvZip(t, fresh)},
	}
	u := withRelease(t, "v0.1.0", release).withLauncher(t, "v0.1.0")
	held := holdZip(t, filepath.Dir(u.exe))

	service := func() (*Service, error) { return New(testClient(), u.opts), nil }

	got := runCommand(t, i18n.English, service, "self-update", "--verbose")

	zip := <-held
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

	if data, err := os.ReadFile(u.exe); err != nil || string(data) != fresh {
		t.Errorf("phpv.exe holds %d bytes, %v, want the %d of the new phpv", len(data), err, len(fresh))
	}
}

// holdZip waits for the zip of an update to come whole into dir, and holds
// it open until the test ends. The channel gives its path, or nothing when
// no zip came in time.
func holdZip(t *testing.T, dir string) <-chan string {
	t.Helper()

	held := make(chan string, 1)

	go func() {
		defer close(held)

		for deadline := time.Now().Add(10 * time.Second); time.Now().Before(deadline); {
			// The update creates the zip empty before it downloads it.
			zips, _ := filepath.Glob(filepath.Join(dir, ".tmp-phpv.exe-*.zip"))
			for _, zip := range zips {
				info, err := os.Stat(zip)
				if err != nil || info.Size() == 0 {
					continue
				}

				file, err := os.Open(zip)
				if err != nil {
					continue
				}

				t.Cleanup(func() { _ = file.Close() })

				held <- zip

				return
			}
		}
	}()

	return held
}
