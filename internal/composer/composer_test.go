package composer

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
)

// testBusyWait is how long a test gives a file that another handle holds:
// milliseconds, where production waits 2 seconds.
const testBusyWait = 50 * time.Millisecond

// newHome returns a phpv folder whose path has a space and letters beyond
// ASCII, so every path the use cases build is tested with them. It waits
// 20 milliseconds for a lock and testBusyWait for a busy file, not seconds.
func newHome(t *testing.T) home.Home {
	t.Helper()

	return home.New(filepath.Join(t.TempDir(), "phpv ñandú"), home.Options{LockWait: 20 * time.Millisecond, BusyWait: testBusyWait})
}

// newService returns the Service of h whose downloads wait milliseconds
// between attempts and for a busy file, and whose getcomposer.org is the
// server at baseURL.
func newService(h home.Home, baseURL string) *Service {
	return New(h, download.New(download.Options{Backoff: time.Millisecond, BusyWait: testBusyWait}), baseURL).WithClock(steppingClock())
}

// downloadStep is how long the clock of a test says each download took.
const downloadStep = 250 * time.Millisecond

// steppingClock returns a clock that moves downloadStep forward at each call,
// so the time that a download took does not depend on the machine.
func steppingClock() func() time.Time {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)

	return func() time.Time {
		now = now.Add(downloadStep)

		return now
	}
}

// ignoreDownload is the cmp option that leaves out of a result the size and
// the time of the download, which a test of its own reads.
func ignoreDownload() cmp.Option {
	return cmp.FilterPath(func(p cmp.Path) bool {
		return p.Last().String() == ".Size" || p.Last().String() == ".Took"
	}, cmp.Ignore())
}

func TestWithClock_ANilClockIsTheClockOfTheSystem(t *testing.T) {
	t.Parallel()

	before := time.Now()

	if got := newService(newHome(t), "").WithClock(nil).now(); got.Before(before) || time.Since(got) > time.Minute {
		t.Errorf("WithClock(nil).now() = %v, want a time of the system clock after %v", got, before)
	}
}

func TestNew_TakesTheOfficialSiteWhenNoURLIsGiven(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		base string
		want string
	}{
		{name: "empty", base: "", want: "https://getcomposer.org"},
		{name: "given", base: "http://127.0.0.1:8080", want: "http://127.0.0.1:8080"},
		{name: "final_slash_dropped", base: "http://127.0.0.1:8080/", want: "http://127.0.0.1:8080"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := newService(newHome(t), tc.base).baseURL; got != tc.want {
				t.Errorf("New(%q).baseURL = %q, want %q", tc.base, got, tc.want)
			}
		})
	}
}

func TestPresent_TellsWhetherComposerPharIsThere(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	s := newService(h, "")

	if got, err := s.Present(); err != nil || got {
		t.Fatalf("Present() without composer.phar = %v, %v, want false", got, err)
	}

	if err := os.MkdirAll(h.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(h.ComposerPharPath(), []byte("a phar"), 0o600); err != nil {
		t.Fatal(err)
	}

	if got, err := s.Present(); err != nil || !got {
		t.Errorf("Present() with composer.phar = %v, %v, want true", got, err)
	}
}
