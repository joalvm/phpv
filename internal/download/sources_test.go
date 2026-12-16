package download

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
)

// try is one call of the trying callback of FileFrom.
type try struct {
	URL    string
	Failed string
}

// recorder returns a trying callback that records each call, with the
// error before it as text.
func recorder(tries *[]try) func(url string, failed error) error {
	return func(url string, failed error) error {
		record := try{URL: url}
		if failed != nil {
			record.Failed = failed.Error()
		}

		*tries = append(*tries, record)

		return nil
	}
}

func TestFileFrom_MovesToTheNextSourceAfterAServerThatKeepsFailing(t *testing.T) {
	t.Parallel()

	down, downRequests := serve(t, status(http.StatusServiceUnavailable))
	mirror, _ := serve(t, text(t, "a build"))
	dest := filepath.Join(t.TempDir(), "php.zip")

	var tries []try

	got, err := New(fast()).FileFrom(t.Context(), []string{down.URL, mirror.URL}, dest, sha("a build"), recorder(&tries))
	if err != nil {
		t.Fatalf("FileFrom() error = %v", err)
	}

	if got != mirror.URL {
		t.Errorf("FileFrom() = %q, want the mirror %q", got, mirror.URL)
	}

	want := []try{{URL: down.URL}, {URL: mirror.URL, Failed: "get " + down.URL + ": status 503"}}
	if diff := cmp.Diff(want, tries); diff != "" {
		t.Errorf("FileFrom() calls of trying (-want +got):\n%s", diff)
	}

	// The first source had its own retries before phpv left it.
	if n := downRequests.Load(); n != 4 {
		t.Errorf("FileFrom() sent %d requests to the failing source, want 4: one and three retries", n)
	}

	if diff := cmp.Diff(map[string]string{"php.zip": "a build"}, files(t, filepath.Dir(dest))); diff != "" {
		t.Errorf("FileFrom() left (-want +got):\n%s", diff)
	}
}

func TestFileFrom_MovesOnFromOtherBytesAndNeverSavesThem(t *testing.T) {
	t.Parallel()

	tampered, _ := serve(t, text(t, "another build"))
	official, _ := serve(t, text(t, "a build"))
	dir := t.TempDir()
	dest := filepath.Join(dir, "php.zip")

	got, err := New(fast()).FileFrom(t.Context(), []string{tampered.URL, official.URL}, dest, sha("a build"), recorder(new([]try)))
	if err != nil || got != official.URL {
		t.Fatalf("FileFrom() = %q, %v; want %q", got, err, official.URL)
	}

	if diff := cmp.Diff(map[string]string{"php.zip": "a build"}, files(t, dir)); diff != "" {
		t.Errorf("FileFrom() left (-want +got):\n%s", diff)
	}
}

func TestFileFrom_MovesOnFromAFileThatIsTooLargeAndTellsTheNextSourceWhy(t *testing.T) {
	t.Parallel()

	huge, hugeRequests := serve(t, declares(t, 2*bound))
	official, _ := serve(t, text(t, "a build"))
	dir := t.TempDir()

	var tries []try

	got, err := New(bounded()).FileFrom(t.Context(), []string{huge.URL, official.URL}, filepath.Join(dir, "php.zip"), sha("a build"), recorder(&tries))
	if err != nil || got != official.URL {
		t.Fatalf("FileFrom() = %q, %v; want %q", got, err, official.URL)
	}

	want := []try{{URL: huge.URL}, {URL: official.URL, Failed: (&SizeError{URL: huge.URL, Bound: bound}).Error()}}
	if diff := cmp.Diff(want, tries); diff != "" {
		t.Errorf("FileFrom() calls of trying (-want +got):\n%s", diff)
	}

	if n := hugeRequests.Load(); n != 1 {
		t.Errorf("FileFrom() sent %d requests to the source that is too large, want 1", n)
	}

	if diff := cmp.Diff(map[string]string{"php.zip": "a build"}, files(t, dir)); diff != "" {
		t.Errorf("FileFrom() left (-want +got):\n%s", diff)
	}
}

// failedURLs returns the URL of each failure of err, in order.
func failedURLs(err *SourcesError) []string {
	urls := make([]string, 0, len(err.Failures))
	for _, failure := range err.Failures {
		urls = append(urls, failure.URL)
	}

	return urls
}

func TestFileFrom_EverySourceFailedIsASourcesErrorThatKeepsEachError(t *testing.T) {
	t.Parallel()

	missing, _ := serve(t, status(http.StatusNotFound))
	tampered, _ := serve(t, text(t, "another build"))
	refused, _ := serve(t, status(http.StatusForbidden))
	dir := t.TempDir()
	writeFolder(t, dir, map[string]string{"php.zip": "the old build"})
	dest := filepath.Join(dir, "php.zip")
	urls := []string{missing.URL, tampered.URL, refused.URL}

	_, err := New(fast()).FileFrom(t.Context(), urls, dest, sha("a build"), recorder(new([]try)))

	sources, ok := errors.AsType[*SourcesError](err)
	if !ok {
		t.Fatalf("FileFrom() error = %v, want a *SourcesError", err)
	}

	if diff := cmp.Diff(urls, failedURLs(sources)); diff != "" {
		t.Errorf("SourcesError URLs (-want +got):\n%s", diff)
	}

	if checksum, ok := errors.AsType[*ChecksumError](err); !ok || checksum.URL != tampered.URL {
		t.Errorf("errors.As(*ChecksumError) = %v, want the one of %s", checksum, tampered.URL)
	}

	if status, ok := errors.AsType[*StatusError](err); !ok || status.URL != missing.URL || !status.NotFound() {
		t.Errorf("errors.As(*StatusError) = %v, want the 404 of %s", status, missing.URL)
	}

	if want := "download from 3 sources, the last " + refused.URL + ": get " + refused.URL + ": status 403"; err.Error() != want {
		t.Errorf("FileFrom() error = %q, want %q", err.Error(), want)
	}

	if diff := cmp.Diff(map[string]string{"php.zip": "the old build"}, files(t, dir)); diff != "" {
		t.Errorf("FileFrom() changed the folder (-want +got):\n%s", diff)
	}
}

func TestFileFrom_StopsWithTheErrorOfTrying(t *testing.T) {
	t.Parallel()

	down, _ := serve(t, status(http.StatusNotFound))
	mirror, mirrorRequests := serve(t, text(t, "a build"))
	stop := errors.New("canceled by the caller")

	_, err := New(fast()).FileFrom(t.Context(), []string{down.URL, mirror.URL}, filepath.Join(t.TempDir(), "php.zip"), "",
		func(_ string, failed error) error {
			if failed != nil {
				return stop
			}

			return nil
		})
	if !errors.Is(err, stop) {
		t.Errorf("FileFrom() error = %v, want the error of trying", err)
	}

	if n := mirrorRequests.Load(); n != 0 {
		t.Errorf("FileFrom() sent %d requests to the second source, want none", n)
	}
}

func TestFileFrom_AContextThatEndsStopsBeforeTheNextSource(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	first, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		cancel()
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	mirror, mirrorRequests := serve(t, text(t, "a build"))

	_, err := New(fast()).FileFrom(ctx, []string{first.URL, mirror.URL}, filepath.Join(t.TempDir(), "php.zip"), "", recorder(new([]try)))
	if err == nil {
		t.Fatal("FileFrom() error = nil, want the end of the context")
	}

	if _, ok := errors.AsType[*SourcesError](err); ok {
		t.Errorf("FileFrom() error = %v, want the error of the first source, not a *SourcesError", err)
	}

	if n := mirrorRequests.Load(); n != 0 {
		t.Errorf("FileFrom() sent %d requests to the second source, want none", n)
	}
}

func TestFileFrom_AFileThatCannotTakeItsPlaceStopsBeforeTheNextSource(t *testing.T) {
	t.Parallel()

	first, _ := serve(t, text(t, "a build"))
	mirror, mirrorRequests := serve(t, text(t, "a build"))

	// A folder is something no file replaces, on any system.
	dest := filepath.Join(t.TempDir(), "php.zip")
	if err := os.Mkdir(dest, 0o750); err != nil {
		t.Fatal(err)
	}

	_, err := New(fast()).FileFrom(t.Context(), []string{first.URL, mirror.URL}, dest, "", recorder(new([]try)))
	if _, ok := errors.AsType[*ReplaceError](err); !ok {
		t.Errorf("FileFrom() error = %v, want a *ReplaceError", err)
	}

	if n := mirrorRequests.Load(); n != 0 {
		t.Errorf("FileFrom() sent %d requests to the second source, want none", n)
	}
}

func TestFileFrom_NoURLIsAnError(t *testing.T) {
	t.Parallel()

	_, err := New(fast()).FileFrom(t.Context(), nil, filepath.Join(t.TempDir(), "php.zip"), "", recorder(new([]try)))
	if err == nil {
		t.Error("FileFrom(no URL) error = nil, want an error")
	}
}

// tlsClient returns a client that trusts server, an httptest TLS server.
func tlsClient(server *httptest.Server) *Client {
	client := New(fast())
	client.httpClient.Transport = server.Client().Transport

	return client
}

func TestFile_NeverFollowsARedirectFromHTTPSToHTTP(t *testing.T) {
	t.Parallel()

	plain, plainRequests := serve(t, text(t, "a build"))

	secure := httptest.NewTLSServer(http.RedirectHandler(plain.URL, http.StatusFound))
	t.Cleanup(secure.Close)

	err := tlsClient(secure).File(t.Context(), secure.URL, filepath.Join(t.TempDir(), "php.zip"), "")
	if !errors.Is(err, ErrInsecureRedirect) {
		t.Errorf("File() error = %v, want ErrInsecureRedirect", err)
	}

	if n := plainRequests.Load(); n != 0 {
		t.Errorf("File() sent %d requests over http, want none", n)
	}
}

func TestFile_FollowsARedirectThatStaysOnHTTPS(t *testing.T) {
	t.Parallel()

	var target *httptest.Server

	target = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/old" {
			http.Redirect(w, r, target.URL+"/new", http.StatusFound)

			return
		}

		write(t, w, "a build")
	}))
	t.Cleanup(target.Close)

	dest := filepath.Join(t.TempDir(), "php.zip")
	if err := tlsClient(target).File(t.Context(), target.URL+"/old", dest, sha("a build")); err != nil {
		t.Errorf("File() error = %v, want the redirect followed", err)
	}
}

func TestStatusError_NotFoundIsTrueFor404Only(t *testing.T) {
	t.Parallel()

	for code, want := range map[int]bool{404: true, 403: false, 410: false, 500: false} {
		if got := (&StatusError{Code: code}).NotFound(); got != want {
			t.Errorf("StatusError{Code: %d}.NotFound() = %v, want %v", code, got, want)
		}
	}
}

func TestFileFrom_AFileThatThisMachineCannotWriteStopsBeforeTheNextSource(t *testing.T) {
	t.Parallel()

	first, _ := serve(t, text(t, "a build"))
	mirror, mirrorRequests := serve(t, text(t, "a build"))

	// No source gives a file that has no folder to go to.
	dest := filepath.Join(t.TempDir(), "missing", "php.zip")

	_, err := New(fast()).FileFrom(t.Context(), []string{first.URL, mirror.URL}, dest, "", recorder(new([]try)))

	failure, ok := errors.AsType[*platform.WriteError](err)
	if !ok || failure.Path != dest {
		t.Errorf("FileFrom() error = %v, want a *platform.WriteError of %s", err, dest)
	}

	if _, ok := errors.AsType[*SourcesError](err); ok {
		t.Errorf("FileFrom() error = %v, want no *SourcesError: the source did not fail", err)
	}

	if n := mirrorRequests.Load(); n != 0 {
		t.Errorf("FileFrom() sent %d requests to the second source, want none", n)
	}
}
