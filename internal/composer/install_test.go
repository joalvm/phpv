package composer

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
)

// announced collects the URLs that Install announces, and answers what a
// test makes it answer.
type announced struct {
	urls []string
	err  error
}

func (a *announced) call(url string) error {
	a.urls = append(a.urls, url)

	return a.err
}

// readPhar returns the content of composer.phar of h.
func readPhar(t *testing.T, h home.Home) string {
	t.Helper()

	data, err := os.ReadFile(h.ComposerPharPath())
	if err != nil {
		t.Fatalf("read composer.phar: %v", err)
	}

	return string(data)
}

// assertNoPhar fails when composer.phar exists, or when the composer
// folder holds anything else that Install left, like a temporary file.
func assertNoPhar(t *testing.T, h home.Home) {
	t.Helper()

	if _, err := os.Lstat(h.ComposerPharPath()); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("composer.phar after a failed install: %v, want it missing", err)
	}

	entries, err := os.ReadDir(h.ComposerDir())
	if errors.Is(err, fs.ErrNotExist) {
		return
	}

	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		t.Errorf("the composer folder holds %s after a failed install, want it empty", entry.Name())
	}
}

func TestInstall_WritesTheHighestStableRelease(t *testing.T) {
	t.Parallel()

	latest := composertest.Release{Version: "2.11.4"}
	server := composertest.NewServer(t,
		composertest.Release{Version: "2.2.34", Path: "/lts/composer.phar"},
		latest,
	)
	h := newHome(t)

	got, err := newService(h, server.URL).Install(t.Context(), (&announced{}).call)
	if err != nil {
		t.Fatalf("Install() error = %v, want none", err)
	}

	want := InstallResult{
		Version: "2.11.4", Path: h.ComposerPharPath(), AlreadyInstalled: false,
		Size: int64(len(latest.Content())), Took: downloadStep,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Install() (-want +got):\n%s", diff)
	}

	if content := readPhar(t, h); content != string(latest.Content()) {
		t.Errorf("composer.phar = %q, want the file of 2.11.4, %q", content, latest.Content())
	}
}

func TestInstall_CreatesTheComposerFolderWhenItIsMissing(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	h := newHome(t)

	if _, err := os.Lstat(h.ComposerDir()); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the composer folder before the install: %v, want it missing", err)
	}

	if _, err := newService(h, server.URL).Install(t.Context(), (&announced{}).call); err != nil {
		t.Fatalf("Install() error = %v, want none", err)
	}

	if info, err := os.Stat(h.ComposerDir()); err != nil || !info.IsDir() {
		t.Errorf("the composer folder after the install: %v, %v, want a folder", info, err)
	}
}

func TestInstall_WritesInAFolderThatExists(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	h := newHome(t)

	if err := os.MkdirAll(h.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	got, err := newService(h, server.URL).Install(t.Context(), (&announced{}).call)
	if err != nil || got.Version != "2.11.4" {
		t.Errorf("Install() = %+v, %v, want the release 2.11.4", got, err)
	}
}

func TestInstall_AnnouncesTheFileBeforeItDownloadsIt(t *testing.T) {
	t.Parallel()

	latest := composertest.Release{Version: "2.11.4", Path: "/files/2.11.4/composer.phar"}
	server := composertest.NewServer(t, latest)
	h := newHome(t)

	var (
		urls    []string
		askedBy []string
		pharAt  error
	)

	downloading := func(url string) error {
		urls = append(urls, url)
		askedBy = server.Requests()
		_, pharAt = os.Lstat(h.ComposerPharPath())

		return nil
	}

	if _, err := newService(h, server.URL).Install(t.Context(), downloading); err != nil {
		t.Fatalf("Install() error = %v, want none", err)
	}

	if diff := cmp.Diff([]string{server.URL + "/files/2.11.4/composer.phar"}, urls); diff != "" {
		t.Errorf("the URLs announced (-want +got):\n%s", diff)
	}

	if slices.Contains(askedBy, latest.URLPath()) || !errors.Is(pharAt, fs.ErrNotExist) {
		t.Errorf("at the announcement, the server got %v and composer.phar was %v, want no request of the file and no file yet", askedBy, pharAt)
	}
}

func TestInstall_StopsWhenTheAnnouncementFails(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	h := newHome(t)
	cause := errors.New("stderr is closed")

	_, err := newService(h, server.URL).Install(t.Context(), (&announced{err: cause}).call)
	if !errors.Is(err, cause) {
		t.Errorf("Install() error = %v, want the error of the announcement", err)
	}

	assertNoPhar(t, h)
}

func TestInstall_DownloadsNothingWhenThePharIsThere(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	h := newHome(t)

	if err := os.MkdirAll(h.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(h.ComposerPharPath(), []byte("a composer.phar of the user"), 0o600); err != nil {
		t.Fatal(err)
	}

	told := &announced{}

	got, err := newService(h, server.URL).Install(t.Context(), told.call)
	if err != nil {
		t.Fatalf("Install() error = %v, want none", err)
	}

	want := InstallResult{Version: "", Path: h.ComposerPharPath(), AlreadyInstalled: true}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Install() (-want +got):\n%s", diff)
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request: composer.phar is there", requests)
	}

	if len(told.urls) != 0 {
		t.Errorf("Install announced %v, want nothing: it downloads nothing", told.urls)
	}

	if content := readPhar(t, h); content != "a composer.phar of the user" {
		t.Errorf("composer.phar = %q, want it as it was", content)
	}
}

func TestInstall_EndsWithAChecksumMismatchAndLeavesNoFile(t *testing.T) {
	t.Parallel()

	release := composertest.Release{Version: "2.11.4"}

	tests := []struct {
		name   string
		tamper func(server *composertest.Server)
	}{
		{name: "file_with_other_bytes", tamper: func(s *composertest.Server) { s.Fail(release.URLPath(), composertest.WrongChecksum) }},
		{name: "checksum_of_other_bytes", tamper: func(s *composertest.Server) {
			s.Serve(release.URLPath()+".sha256sum", strings.Repeat("a", 64)+"  composer.phar\n")
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, release)
			tc.tamper(server)

			h := newHome(t)

			_, err := newService(h, server.URL).Install(t.Context(), (&announced{}).call)
			if mismatch, ok := errors.AsType[*download.ChecksumError](err); !ok || mismatch.URL != server.URL+release.URLPath() {
				t.Errorf("Install() error = %v, want a *download.ChecksumError of %s", err, server.URL+release.URLPath())
			}

			assertNoPhar(t, h)
		})
	}
}

func TestInstall_RetriesABodyCutShortOnce(t *testing.T) {
	t.Parallel()

	release := composertest.Release{Version: "2.11.4"}
	server := composertest.NewServer(t, release)
	server.FailOnce(release.URLPath(), composertest.CutBody)

	h := newHome(t)

	got, err := newService(h, server.URL).Install(t.Context(), (&announced{}).call)
	if err != nil || got.Version != "2.11.4" {
		t.Fatalf("Install() = %+v, %v, want the release 2.11.4 after a retry", got, err)
	}

	if content := readPhar(t, h); content != string(release.Content()) {
		t.Errorf("composer.phar = %q, want the whole file, %q", content, release.Content())
	}

	asked := 0

	for _, path := range server.Requests() {
		if path == release.URLPath() {
			asked++
		}
	}

	if asked != 2 {
		t.Errorf("the server got %d requests of the file, want 2: the cut one and its retry", asked)
	}
}

func TestInstall_NamesTheDownloadThatFailed(t *testing.T) {
	t.Parallel()

	release := composertest.Release{Version: "2.11.4"}

	tests := []struct {
		name string
		path string
	}{
		{name: "release_list", path: "/versions"},
		{name: "checksum", path: release.URLPath() + ".sha256sum"},
		{name: "file", path: release.URLPath()},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, release)
			server.Fail(tc.path, composertest.ServerError)

			h := newHome(t)

			_, err := newService(h, server.URL).Install(t.Context(), (&announced{}).call)
			if failed, ok := errors.AsType[*downloadError](err); !ok || failed.url != server.URL+tc.path {
				t.Errorf("Install() error = %v, want a *downloadError of %s", err, server.URL+tc.path)
			}

			assertNoPhar(t, h)
		})
	}
}

func TestInstall_StopsOnAListThatBreaksTheRules(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	server.Serve("/versions", `{"stable":[]}`)

	h := newHome(t)

	_, err := newService(h, server.URL).Install(t.Context(), (&announced{}).call)
	if _, ok := errors.AsType[*releasesError](err); !ok {
		t.Errorf("Install() error = %v, want a *releasesError", err)
	}

	assertNoPhar(t, h)
}

func TestInstall_StopsOnAChecksumThatIsNoSum(t *testing.T) {
	t.Parallel()

	release := composertest.Release{Version: "2.11.4"}
	server := composertest.NewServer(t, release)
	server.Serve(release.URLPath()+".sha256sum", "not a sum  composer.phar\n")

	h := newHome(t)

	_, err := newService(h, server.URL).Install(t.Context(), (&announced{}).call)
	if _, ok := errors.AsType[*releasesError](err); !ok {
		t.Errorf("Install() error = %v, want a *releasesError", err)
	}

	for _, path := range server.Requests() {
		if path == release.URLPath() {
			t.Errorf("the server got a request of the file, want none: its checksum is no sum")
		}
	}

	assertNoPhar(t, h)
}

func TestInstall_ReportsTheLockAnotherPhpvHolds(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	h := newHome(t)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if err := holder.Release(); err != nil {
			t.Error(err)
		}
	})

	_, err = newService(h, server.URL).Install(t.Context(), (&announced{}).call)
	if locked, ok := errors.AsType[*home.LockedError](err); !ok || locked.Path != h.LockPath() {
		t.Errorf("Install() error = %v, want a *home.LockedError of %s", err, h.LockPath())
	}

	if requests := server.Requests(); len(requests) != 0 {
		t.Errorf("the server got %v, want no request while the lock is taken", requests)
	}

	assertNoPhar(t, h)
}

func TestInstall_WaitsWhileAnotherPhpvHoldsTheLock(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	h := home.New(newHome(t).Root(), home.Options{LockWait: 5 * time.Second})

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

	if _, err := newService(h, server.URL).Install(t.Context(), (&announced{}).call); err != nil {
		t.Fatalf("Install() error = %v, want none once the lock is free", err)
	}

	select {
	case <-released:
	default:
		t.Errorf("Install ran while another phpv held the lock of %s", h.Root())
	}

	if err := <-releaseErr; err != nil {
		t.Errorf("Release of the other phpv's lock error = %v", err)
	}
}

func TestInstall_ReleasesTheLockWhenItEnds(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	h := newHome(t)
	service := newService(h, server.URL)

	for range 2 {
		if _, err := service.Install(t.Context(), (&announced{}).call); err != nil {
			t.Fatalf("Install() error = %v, want none: the run before released the lock", err)
		}
	}
}

func TestInstall_RemovesWhatEarlierRunsLeft(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	h := newHome(t)
	leftover := filepath.Join(h.ComposerDir(), ".tmp-composer.phar-1234")

	if err := os.MkdirAll(h.ComposerDir(), 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(leftover, []byte("half a download"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := newService(h, server.URL).Install(t.Context(), (&announced{}).call); err != nil {
		t.Fatalf("Install() error = %v, want none", err)
	}

	if _, err := os.Lstat(leftover); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("the leftover of an earlier run after Install: %v, want it removed", err)
	}
}
