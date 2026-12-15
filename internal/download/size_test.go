package download

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

// bound is the size that the tests of this file allow a file.
const bound = 1 << 10

// bounded returns fast options with a bound of 1 KiB on a file.
func bounded() Options {
	opts := fast()
	opts.MaxFileSize = bound

	return opts
}

// declares answers with the headers of a body of size bytes and sends none
// of it until the client leaves, so a client that reads the body gets
// nothing and waits.
func declares(t *testing.T, size int) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(size))
		w.WriteHeader(http.StatusOK)

		if err := http.NewResponseController(w).Flush(); err != nil {
			t.Errorf("flush the headers: %v", err)

			return
		}

		<-r.Context().Done()
	}
}

// declared sends body with the Content-Length that says its size.
func declared(t *testing.T, body string) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(body)))
		write(t, w, body)
	}
}

// endless sends a body that has no end and no Content-Length, until the
// client leaves.
func endless(w http.ResponseWriter, r *http.Request) {
	controller := http.NewResponseController(w)

	for r.Context().Err() == nil {
		if _, err := io.WriteString(w, strings.Repeat("x", 512)); err != nil {
			return
		}

		if err := controller.Flush(); err != nil {
			return
		}
	}
}

// assertRefused fails unless err says that the file at server passes the
// bound, the server saw one request, and dir holds nothing.
func assertRefused(t *testing.T, err error, server *httptest.Server, requests *atomic.Int32, dir string) {
	t.Helper()

	got, ok := errors.AsType[*SizeError](err)
	if !ok {
		t.Fatalf("File() error = %v, want a *SizeError", err)
	}

	if diff := cmp.Diff(&SizeError{URL: server.URL, Bound: bound}, got); diff != "" {
		t.Errorf("File() error (-want +got):\n%s", diff)
	}

	if n := requests.Load(); n != 1 {
		t.Errorf("File() sent %d requests, want 1: a file this large is not tried again", n)
	}

	if found := names(t, dir); len(found) != 0 {
		t.Errorf("File() left %v, want nothing", found)
	}
}

func TestFile_RefusesAFileThatDeclaresMoreThanTheBoundBeforeReadingIt(t *testing.T) {
	t.Parallel()

	server, requests := serve(t, declares(t, 2*bound))
	dir := t.TempDir()

	err := New(bounded()).File(t.Context(), server.URL, filepath.Join(dir, "php.zip"), "")

	assertRefused(t, err, server, requests, dir)
}

func TestFile_StopsABodyThatPassesTheBound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{name: "one_byte_over", handler: text(t, strings.Repeat("x", bound+1))},
		{name: "twice_the_bound", handler: text(t, strings.Repeat("x", 2*bound))},
		{name: "no_end", handler: endless},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server, requests := serve(t, tc.handler)
			dir := t.TempDir()

			// A body that has no end never fails by itself, so the test
			// gives up on it.
			ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
			defer cancel()

			err := New(bounded()).File(ctx, server.URL, filepath.Join(dir, "php.zip"), "")

			assertRefused(t, err, server, requests, dir)
		})
	}
}

func TestFile_SavesAFileOfExactlyTheBound(t *testing.T) {
	t.Parallel()

	body := strings.Repeat("x", bound)

	tests := []struct {
		name    string
		handler http.HandlerFunc
	}{
		{name: "declared", handler: declared(t, body)},
		{name: "streamed", handler: text(t, body)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server, _ := serve(t, tc.handler)
			dir := t.TempDir()

			if err := New(bounded()).File(t.Context(), server.URL, filepath.Join(dir, "php.zip"), sha(body)); err != nil {
				t.Fatalf("File() of %d bytes with a bound of %d error = %v", len(body), bound, err)
			}

			if diff := cmp.Diff(map[string]string{"php.zip": body}, files(t, dir)); diff != "" {
				t.Errorf("File() left (-want +got):\n%s", diff)
			}
		})
	}
}
