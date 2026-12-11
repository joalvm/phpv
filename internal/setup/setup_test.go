package setup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
)

// testBusyWait is how long a test gives a file that another handle holds:
// milliseconds, where production waits 2 seconds.
const testBusyWait = 50 * time.Millisecond

// fixture is a phpv folder of a test, with the binary of phpv that runs and
// a count of the broadcasts that a run sends.
type fixture struct {
	home       home.Home
	exe        string
	env        map[string]string
	broadcasts *int
	options    Options
}

// newFixture returns a fixture whose phpv folder has a space and non-ASCII
// letters in its path, whose binary is a file of its own and whose process
// environment has an empty PATH. The user environment is the key that the
// test gives, "" for none.
func newFixture(t *testing.T, userEnvKey string) fixture {
	t.Helper()

	return newFixtureAt(t, filepath.Join(t.TempDir(), "phpv ñandú"), userEnvKey)
}

// newFixtureAt is newFixture with the phpv folder at root, for a test that
// needs it beside or inside another folder.
func newFixtureAt(t *testing.T, root, userEnvKey string) fixture {
	t.Helper()

	h := home.New(root, home.Options{BusyWait: testBusyWait})

	exe := filepath.Join(t.TempDir(), "phpv.exe")
	if err := os.WriteFile(exe, []byte("the phpv binary"), 0o700); err != nil {
		t.Fatal(err)
	}

	f := fixture{home: h, exe: exe, env: map[string]string{}, broadcasts: new(int)}
	f.options = Options{
		Composer:   composer.New(h, download.New(download.Options{BusyWait: testBusyWait}), ""),
		UserEnvKey: userEnvKey,
		Broadcast: func() error {
			*f.broadcasts++

			return nil
		},
		Executable: exe,
		Version:    "v0.1.0",
		Getenv:     func(name string) string { return f.env[name] },
	}

	return f
}

// service returns the Service of the fixture.
func (f fixture) service() *Service {
	return New(f.home, f.options)
}

func TestRun_WithoutTheUserEnvironmentChangesNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(*Options)
	}{
		{name: "no_key", change: func(o *Options) { o.UserEnvKey = "" }},
		{name: "no_broadcast", change: func(o *Options) { o.Broadcast = nil }},
		{name: "no_executable", change: func(o *Options) { o.Executable = "" }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// The key names a registry key that would open if Run read it,
			// so a run that reads it would not fail on a missing key.
			f := newFixture(t, `Environment`)
			tc.change(&f.options)

			_, err := f.service().Run(t.Context())
			if !errors.Is(err, errIncomplete) {
				t.Fatalf("Run() without %s error = %v, want errIncomplete", tc.name, err)
			}

			if *f.broadcasts != 0 {
				t.Errorf("Run() without %s broadcast %d times, want none", tc.name, *f.broadcasts)
			}

			if _, err := os.Stat(f.home.BinDir()); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("stat of bin after Run() without %s = %v, want no folder", tc.name, err)
			}
		})
	}
}
