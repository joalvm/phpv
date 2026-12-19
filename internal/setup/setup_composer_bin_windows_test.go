package setup

import (
	"errors"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestRun_PutsTheCommandsOfTheGlobalPackagesRightAfterCurrentBeforeTheFolderExists(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)

	// A phpv that an earlier release set up: bin and current are there, and
	// a program of the user sits between them and the rest.
	key.Set("Path", f.home.BinDir()+";"+f.home.CurrentPath()+`;C:\Tools;C:\Windows`)

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if want := []string{f.home.ComposerBinDir()}; cmp.Diff(want, got.Path.Added) != "" {
		t.Errorf("Run() added %q to the PATH, want only %q", got.Path.Added, want)
	}

	wantPath := phpvPath(f.home) + `;C:\Tools;C:\Windows`
	if path, _ := key.Value("Path"); path != wantPath {
		t.Errorf("user PATH after Run() = %q, want the new folder right after current: %q", path, wantPath)
	}

	if _, err := os.Stat(f.home.ComposerDir()); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("stat of the composer folder after Run() = %v, want none: the PATH names a folder that Composer creates", err)
	}

	before := key.Snapshot()
	*f.broadcasts = 0

	again, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("second Run() error = %v", err)
	}

	if len(again.Path.Added) != 0 || len(again.Path.Removed) != 0 || *f.broadcasts != 0 {
		t.Errorf("second Run() added %q, removed %q and broadcast %d times, want nothing", again.Path.Added, again.Path.Removed, *f.broadcasts)
	}

	if diff := cmp.Diff(before, key.Snapshot()); diff != "" {
		t.Errorf("the user environment after the second Run() (-first +second):\n%s", diff)
	}
}

func TestRun_KeepsGlobalCommandsBehindBinAndCurrentWhateverTheOrderOfThePath(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)

	// The folder of the global commands is the only one of phpv on the PATH,
	// at the back: bin and current go in front of it, so composer.exe and
	// php.exe win over a global command of the same name.
	key.Set("Path", `C:\Windows;`+f.home.ComposerBinDir())

	if _, err := f.service().Run(t.Context()); err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	wantPath := f.home.BinDir() + ";" + f.home.CurrentPath() + `;C:\Windows;` + f.home.ComposerBinDir()
	if path, _ := key.Value("Path"); path != wantPath {
		t.Errorf("user PATH after Run() = %q, want %q", path, wantPath)
	}
}
