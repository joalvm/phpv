package setup

import (
	"errors"
	"os"
	"sync"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"golang.org/x/sys/windows"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// ignoreAnnouncement makes a comparison of two results skip the error of
// the broadcast, which no document holds.
func ignoreAnnouncement() cmp.Option {
	return cmpopts.IgnoreUnexported(Result{})
}

func TestRun_WithoutAnOptionItNeedsChangesNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(*Options)
	}{
		{name: "no_key", change: func(o *Options) { o.UserEnvKey = "" }},
		{name: "no_broadcast", change: func(o *Options) { o.Broadcast = nil }},
		{name: "no_executable", change: func(o *Options) { o.Executable = "" }},
		{name: "no_composer", change: func(o *Options) { o.Composer = nil }},
		{name: "no_getenv", change: func(o *Options) { o.Getenv = nil }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// Run writes this throwaway key if it takes a step before it
			// notices what is missing. The real user environment never
			// reaches a test, so a mistake of Run cannot change it.
			key := platformtest.NewUserEnvKey(t)
			f := newFixture(t, key.Subkey)
			tc.change(&f.options)

			_, err := f.service().Run(t.Context())
			if !errors.Is(err, errIncomplete) {
				t.Fatalf("Run() without %s error = %v, want errIncomplete", tc.name, err)
			}

			assertNoUserValue(t, key, "Path", tc.name)
			assertNoUserValue(t, key, "PHPV_HOME", tc.name)

			if *f.broadcasts != 0 {
				t.Errorf("Run() without %s broadcast %d times, want none", tc.name, *f.broadcasts)
			}

			if _, err := os.Stat(f.home.BinDir()); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("stat of bin after Run() without %s = %v, want no folder", tc.name, err)
			}
		})
	}
}

// assertNoUserValue fails when the throwaway key holds the value name, which
// a Run that stopped before its first step never writes.
func assertNoUserValue(t *testing.T, key *platformtest.UserEnvKey, name, when string) {
	t.Helper()

	if value, ok := key.Value(name); ok {
		t.Errorf("user %s after Run() without %s = %q, want no value", name, when, value)
	}
}

func TestRun_PutsPhpvOnAPathThatLacksItAndSavesItsFolder(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	key.Set("Path", `C:\Windows;%USERPROFILE%\bin`)

	f := newFixture(t, key.Subkey)

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := Result{
		Path:     PathResult{Added: []string{f.home.BinDir(), f.home.CurrentPath()}, Removed: []string{}},
		PhpvHome: HomeResult{Value: f.home.Root(), Saved: true},
		Launcher: LauncherResult{Path: f.home.LauncherPath(), Copied: true},
		OtherPHP: []string{},
	}
	if diff := cmp.Diff(want, got, ignoreAnnouncement()); diff != "" {
		t.Errorf("Run() (-want +got):\n%s", diff)
	}

	wantPath := f.home.BinDir() + ";" + f.home.CurrentPath() + `;C:\Windows;%USERPROFILE%\bin`
	if path, _ := key.Value("Path"); path != wantPath {
		t.Errorf("user PATH after Run() = %q, want %q", path, wantPath)
	}

	if value, _ := key.Value("PHPV_HOME"); value != f.home.Root() {
		t.Errorf("user PHPV_HOME after Run() = %q, want %q", value, f.home.Root())
	}

	if *f.broadcasts != 1 {
		t.Errorf("Run() broadcast %d times, want once, at the end", *f.broadcasts)
	}

	copyOf, err := os.ReadFile(f.home.LauncherPath())
	version, _ := os.ReadFile(f.home.LauncherVersionPath())

	if err != nil || string(copyOf) != "the phpv binary" || string(version) != "v0.1.0" {
		t.Errorf("composer.exe holds %q and .launcher-version %q, %v, want the binary of phpv and v0.1.0", copyOf, version, err)
	}
}

func TestRun_ASecondRunChangesAndBroadcastsNothing(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	key.Set("Path", `C:\Windows`)

	f := newFixture(t, key.Subkey)

	if _, err := f.service().Run(t.Context()); err != nil {
		t.Fatalf("first Run() error = %v", err)
	}

	before := key.Snapshot()

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("second Run() error = %v", err)
	}

	want := Result{
		Path:     PathResult{Added: []string{}, Removed: []string{}},
		PhpvHome: HomeResult{Value: f.home.Root()},
		Launcher: LauncherResult{Path: f.home.LauncherPath()},
		OtherPHP: []string{},
	}
	if diff := cmp.Diff(want, got, ignoreAnnouncement()); diff != "" {
		t.Errorf("second Run() (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(before, key.Snapshot()); diff != "" {
		t.Errorf("the user environment after a second Run() (-first +second):\n%s", diff)
	}

	if *f.broadcasts != 1 {
		t.Errorf("two Run() broadcast %d times, want once, for the first alone", *f.broadcasts)
	}
}

func TestRun_BroadcastsOnceWhenOnlyTheMigrationRemovesPathEntries(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	key.Set("Path", `C:\Windows`)

	f := newFixture(t, key.Subkey)

	// A first run puts bin, current and PHPV_HOME in place.
	if _, err := f.service().Run(t.Context()); err != nil {
		t.Fatalf("first Run() error = %v", err)
	}

	// The old command is then the only thing that setup changes.
	_, command := oldScript(t)
	inPlace := f.home.BinDir() + ";" + f.home.CurrentPath() + `;C:\Windows`
	key.Set("Path", inPlace+";"+command)
	*f.broadcasts = 0

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("second Run() error = %v", err)
	}

	if len(got.Path.Added) != 0 || got.PhpvHome.Saved || cmp.Diff([]string{command}, got.Path.Removed) != "" {
		t.Fatalf("second Run() added %q, removed %q and saved PHPV_HOME = %v, want only the old command removed", got.Path.Added, got.Path.Removed, got.PhpvHome.Saved)
	}

	if path, _ := key.Value("Path"); path != inPlace {
		t.Errorf("user PATH after the second Run() = %q, want %q", path, inPlace)
	}

	if *f.broadcasts != 1 {
		t.Errorf("a Run() that only removed an entry broadcast %d times, want once, so open terminals can learn it", *f.broadcasts)
	}
}

func TestRun_CountsAPathEntryThatNamesTheFolderWithAVariableAsThere(t *testing.T) {
	// A variable of the process expands the entry, so the test sets one
	// and cannot run in parallel.
	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)

	t.Setenv("PHPV_TEST_HOME", f.home.Root())
	key.Set("Path", `%PHPV_TEST_HOME%\current;C:\Windows`)
	key.Set("PHPV_HOME", `%PHPV_TEST_HOME%`)

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if want := []string{f.home.BinDir()}; cmp.Diff(want, got.Path.Added) != "" || got.PhpvHome.Saved {
		t.Errorf("Run() added %q and saved PHPV_HOME = %v, want only %q and no save", got.Path.Added, got.PhpvHome.Saved, want)
	}

	wantPath := f.home.BinDir() + `;%PHPV_TEST_HOME%\current;C:\Windows`
	if path, _ := key.Value("Path"); path != wantPath {
		t.Errorf("user PATH after Run() = %q, want the variable kept raw: %q", path, wantPath)
	}

	if value, _ := key.Value("PHPV_HOME"); value != `%PHPV_TEST_HOME%` {
		t.Errorf("user PHPV_HOME after Run() = %q, want the variable kept raw", value)
	}
}

func TestRun_CountsAPathEntryBetweenDoubleQuotesAsThere(t *testing.T) {
	t.Parallel()

	// Windows reads "C:\phpv\current" as the folder without its quotes, so a
	// second current would only repeat it.
	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)
	key.Set("Path", `"`+f.home.CurrentPath()+`";C:\Windows`)

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if want := []string{f.home.BinDir()}; cmp.Diff(want, got.Path.Added) != "" {
		t.Errorf("Run() added %q, want only %q", got.Path.Added, want)
	}

	wantPath := f.home.BinDir() + `;"` + f.home.CurrentPath() + `";C:\Windows`
	if path, _ := key.Value("Path"); path != wantPath {
		t.Errorf("user PATH after Run() = %q, want the quoted entry kept as it was: %q", path, wantPath)
	}
}

func TestRun_StopsOnAUserEnvironmentItCannotReadOrWrite(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
		setup func(*testing.T, *platformtest.UserEnvKey) string
	}{
		{
			name:  "path_of_another_type",
			value: "PATH",
			setup: func(_ *testing.T, key *platformtest.UserEnvKey) string {
				key.SetBinary("Path", []byte{1, 2, 3})

				return key.Subkey
			},
		},
		{
			name:  "missing_key",
			value: "PATH",
			setup: func(t *testing.T, _ *platformtest.UserEnvKey) string {
				t.Helper()

				return platformtest.NewUserEnvKey(t).Subkey + "-missing"
			},
		},
		{
			name:  "phpv_home_of_another_type",
			value: "PHPV_HOME",
			setup: func(_ *testing.T, key *platformtest.UserEnvKey) string {
				key.SetBinary("PHPV_HOME", []byte{1, 2, 3})

				return key.Subkey
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, tc.setup(t, platformtest.NewUserEnvKey(t)))

			_, err := f.service().Run(t.Context())

			var envErr *userEnvError
			if !errors.As(err, &envErr) || envErr.value != tc.value {
				t.Fatalf("Run() error = %v, want a *userEnvError for %s", err, tc.value)
			}

			if _, err := os.Stat(f.home.LauncherPath()); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("stat of composer.exe after a Run() that failed = %v, want none, since a later step never runs", err)
			}
		})
	}
}

func TestRun_AFailedBroadcastDoesNotStopTheRun(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)
	f.options.Broadcast = func() error { return errors.New("a window did not answer") }

	got, err := f.service().Run(t.Context())
	if err != nil || got.announceErr == nil || !got.Launcher.Copied || len(got.Path.Added) != 2 {
		t.Fatalf("Run() = %+v, %v, want every step done, and the failure of the broadcast kept apart", got, err)
	}
}

func TestRun_BroadcastsWhatItChangedWhenALaterStepFails(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)

	// A composer.exe of an older version that a Composer holds open.
	if err := os.MkdirAll(f.home.BinDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(f.home.LauncherPath(), []byte("an older launcher"), 0o700); err != nil {
		t.Fatal(err)
	}

	release := holdOpen(t, f.home.LauncherPath())

	// A run that waits the two seconds of production finds composer.exe
	// free after the trap's delay and replaces it, which is the failure.
	disarm := platformtest.TrapLongWaitOnTemp(f.home.BinDir(), release)
	got, err := f.service().Run(t.Context())

	disarm()

	if err == nil {
		t.Fatalf("Run() with a composer.exe in use error = nil, want an error")
	}

	if *f.broadcasts != 1 || len(got.Path.Added) != 2 || !got.PhpvHome.Saved {
		t.Errorf("Run() = %+v, %d broadcasts, want the PATH and PHPV_HOME that it saved announced once", got, *f.broadcasts)
	}

	if path, _ := key.Value("Path"); path != f.home.BinDir()+";"+f.home.CurrentPath() {
		t.Errorf("user PATH after a Run() that failed at the launcher = %q, want the first step kept", path)
	}

	if old, _ := os.ReadFile(f.home.LauncherPath()); string(old) != "an older launcher" {
		t.Errorf("composer.exe after a Run() that failed = %q, want the old copy", old)
	}
}

// holdOpen opens path for reading, sharing reads and writes but not
// deletes, the way Windows holds the composer.exe that a Composer runs
// from. The file stays held until the returned function runs, or the test
// ends.
func holdOpen(t *testing.T, path string) (release func()) {
	t.Helper()

	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatalf("encode %s: %v", path, err)
	}

	handle, err := windows.CreateFile(name, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		nil, windows.OPEN_EXISTING, windows.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatalf("open %s: %v", path, err)
	}

	// Closing a handle twice could close another file's, so only the first
	// call closes it.
	var once sync.Once

	release = func() { once.Do(func() { _ = windows.CloseHandle(handle) }) }
	t.Cleanup(release)

	return release
}
