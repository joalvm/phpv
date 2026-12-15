package versions

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

func TestInstall_WaitsWhileAnotherWriterHoldsTheLock(t *testing.T) {
	t.Parallel()

	h := home.New(newFolder(t, nil).Root(), home.Options{LockWait: 5 * time.Second})
	server := phpbuildtest.NewServer(t, fakeBuild(t, "8.5.13", "", commonDLLs()))

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	released := make(chan struct{})
	releaseErr := make(chan error, 1)

	time.AfterFunc(20*time.Millisecond, func() {
		close(released)
		releaseErr <- holder.Release()
	})

	installOK(t, installer(h, server), "8.5")

	select {
	case <-released:
	default:
		t.Errorf("install ran while another writer held the lock of %s", h.Root())
	}

	if err := <-releaseErr; err != nil {
		t.Errorf("Release of the other writer's lock error = %v", err)
	}
}

func TestInstall_WritesNothingWhileTheLockStaysTaken(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = holder.Release() })

	server := phpbuildtest.NewServer(t, fakeBuild(t, "8.5.13", "", commonDLLs()))
	if _, err := installer(h, server).install(t.Context(), "8.5", noDownload(t), noOffer(t)); !isLocked(err) {
		t.Errorf("install(8.5) while another writer holds the lock error = %v, want a *home.LockedError", err)
	}

	if _, err := os.Lstat(h.GlobalLayerPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("install(8.5) without the lock wrote the global layer: %v", err)
	}

	assertNotInstalled(t, h, "8.5")
}

// isLocked reports whether err says that another writer kept the lock.
func isLocked(err error) bool {
	_, ok := errors.AsType[*home.LockedError](err)

	return ok
}

func TestInstall_RemovesWhatAnInterruptedRunLeft(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)

	for _, dir := range []string{".tmp-8.5/ext", ".old-8.4-RANDOM"} {
		if err := os.MkdirAll(filepath.Join(h.VersionsDir(), filepath.FromSlash(dir)), 0o750); err != nil {
			t.Fatal(err)
		}
	}

	writeFile(t, filepath.Join(h.VersionsDir(), ".tmp-8.5", "php.exe"), "a half-extracted php.exe")
	writeFile(t, filepath.Join(h.VersionsDir(), ".tmp-8.5.zip"), "half a zip")

	installOK(t, installer(h, phpbuildtest.NewServer(t, fakeBuild(t, "8.5.13", "", commonDLLs()))), "8.5")

	assertNothingLeft(t, h)
}

func TestInstall_RefusesWhatIsNotAMinorVersionBeforeAnyWork(t *testing.T) {
	t.Parallel()

	h := newFolder(t, nil)

	_, err := New(h, Options{}).install(t.Context(), "8.5.13", noDownload(t), noOffer(t))
	if _, ok := errors.AsType[*home.VersionError](err); !ok {
		t.Errorf("install(8.5.13) error = %v, want a *home.VersionError", err)
	}

	if _, err := os.Lstat(h.Root()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("install(8.5.13) created the phpv folder: %v", err)
	}
}
