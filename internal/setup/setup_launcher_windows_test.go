package setup

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestRun_CopiesNoLauncherWithoutComposerAndSaysSo(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	key.Set("Path", `C:\Windows`)

	f := newFixture(t, key.Subkey)

	f.keepCredentials(t)

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	want := LauncherResult{Path: f.home.LauncherPath(), Skipped: true}
	if diff := cmp.Diff(want, got.Launcher); diff != "" {
		t.Errorf("Run().Launcher without composer.phar (-want +got):\n%s", diff)
	}

	// Every other step does what it does with Composer: a launcher that
	// nothing needs must not hold back the PATH or PHPV_HOME.
	if cmp.Diff(phpvFolders(f.home), got.Path.Added) != "" || !got.PhpvHome.Saved {
		t.Errorf("Run() without composer.phar added %q and saved PHPV_HOME = %v, want the three folders and the save", got.Path.Added, got.PhpvHome.Saved)
	}

	for _, path := range []string{f.home.LauncherPath(), f.home.LauncherVersionPath()} {
		if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("stat of %s after a Run() without composer.phar = %v, want none: a composer.exe would hide another Composer", path, err)
		}
	}

	again, err := f.service().Run(t.Context())
	if err != nil || !again.Launcher.Skipped || again.Launcher.Copied {
		t.Errorf("second Run() without composer.phar = %+v, %v, want the launcher skipped again", again.Launcher, err)
	}
}

// keepCredentials writes auth.json alone in the folder of Composer, as phpv
// uninstall composer leaves it: that is no Composer.
func (f fixture) keepCredentials(t *testing.T) {
	t.Helper()

	if err := os.MkdirAll(f.home.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(f.home.ComposerDir(), "auth.json"), []byte("invented token"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestRun_CopiesTheLauncherWhenComposerIsInstalled(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)
	f.installComposer(t)

	got, err := f.service().Run(t.Context())
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if want := (LauncherResult{Path: f.home.LauncherPath(), Copied: true}); cmp.Diff(want, got.Launcher) != "" {
		t.Errorf("Run().Launcher with composer.phar = %+v, want a copy that is no skip: %+v", got.Launcher, want)
	}

	if copyOf, err := os.ReadFile(f.home.LauncherPath()); err != nil || string(copyOf) != "the phpv binary" {
		t.Errorf("composer.exe after a Run() with composer.phar holds %q, %v, want the binary of phpv", copyOf, err)
	}

	again, err := f.service().Run(t.Context())
	if want := (LauncherResult{Path: f.home.LauncherPath()}); err != nil || cmp.Diff(want, again.Launcher) != "" {
		t.Errorf("second Run().Launcher = %+v, %v, want nothing copied and nothing skipped: %+v", again.Launcher, err, want)
	}
}

func TestRun_CopiesTheLauncherOnceComposerArrives(t *testing.T) {
	t.Parallel()

	key := platformtest.NewUserEnvKey(t)
	f := newFixture(t, key.Subkey)

	if _, err := f.service().Run(t.Context()); err != nil {
		t.Fatalf("first Run() error = %v", err)
	}

	f.installComposer(t)

	got, err := f.service().Run(t.Context())
	if err != nil || !got.Launcher.Copied || got.Launcher.Skipped {
		t.Fatalf("Run() after composer.phar arrived = %+v, %v, want the launcher copied", got.Launcher, err)
	}
}
