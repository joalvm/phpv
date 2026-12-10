package download

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

// silent sends its headers and a first piece, then nothing until the
// client gives up.
func silent(t *testing.T) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, r *http.Request) {
		write(t, w, "first piece")
		<-r.Context().Done()
	}
}

// stalled never sends its headers.
func stalled(_ http.ResponseWriter, r *http.Request) {
	<-r.Context().Done()
}

// signal wraps handler to report each request on the channel it returns,
// as the request reaches the server.
func signal(handler http.HandlerFunc) (http.HandlerFunc, <-chan struct{}) {
	arrived := make(chan struct{}, 8)

	return func(w http.ResponseWriter, r *http.Request) {
		arrived <- struct{}{}
		handler(w, r)
	}, arrived
}

// await waits until n requests have arrived, and fails the test when they
// have not within five seconds.
func await(t *testing.T, arrived <-chan struct{}, n int) {
	t.Helper()

	timeout := time.After(5 * time.Second)

	for i := range n {
		select {
		case <-arrived:
		case <-timeout:
			t.Fatalf("%d requests reached the server in five seconds, want %d", i, n)
		}
	}
}

// hangUp closes the connection without an answer, as a network failure
// does.
func hangUp(t *testing.T) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, _ *http.Request) {
		conn, _, err := http.NewResponseController(w).Hijack()
		if err != nil {
			t.Errorf("hijack the connection: %v", err)

			return
		}

		if err := conn.Close(); err != nil {
			t.Errorf("close the connection: %v", err)
		}
	}
}

func TestText_RetriesAServerErrorThenSucceeds(t *testing.T) {
	t.Parallel()

	server, requests := serve(t, status(http.StatusInternalServerError), text(t, "listing"))

	got, err := New(fast()).Text(t.Context(), server.URL)
	if err != nil {
		t.Fatalf("Text(%s) error = %v", server.URL, err)
	}

	if got != "listing" || requests.Load() != 2 {
		t.Errorf("Text(%s) = %q after %d requests, want %q after 2", server.URL, got, requests.Load(), "listing")
	}
}

func TestText_RetriesOnlyTheStatusesARetryMayFix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		code     int
		requests int32
	}{
		{name: "server_error", code: http.StatusInternalServerError, requests: 4},
		{name: "bad_gateway", code: http.StatusBadGateway, requests: 4},
		{name: "too_many_requests", code: http.StatusTooManyRequests, requests: 4},
		{name: "not_found", code: http.StatusNotFound, requests: 1},
		{name: "forbidden", code: http.StatusForbidden, requests: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server, requests := serve(t, status(tc.code))

			_, err := New(fast()).Text(t.Context(), server.URL)

			statusErr, ok := errors.AsType[*StatusError](err)
			if !ok || *statusErr != (StatusError{URL: server.URL, Code: tc.code}) {
				t.Fatalf("Text(%s) error = %v, want a *StatusError %d for that URL", server.URL, err, tc.code)
			}

			if got := requests.Load(); got != tc.requests {
				t.Errorf("Text(%s) sent %d requests, want %d", server.URL, got, tc.requests)
			}
		})
	}
}

func TestText_RetriesANetworkErrorAndNamesTheURL(t *testing.T) {
	t.Parallel()

	server, requests := serve(t, hangUp(t))

	_, err := New(fast()).Text(t.Context(), server.URL)
	if err == nil || !strings.Contains(err.Error(), server.URL) {
		t.Fatalf("Text(%s) error = %v, want a network error that names the URL", server.URL, err)
	}

	if got := requests.Load(); got != 4 {
		t.Errorf("Text(%s) sent %d requests, want 4", server.URL, got)
	}
}

func TestText_TimeoutsCutAnAttemptAndAreRetried(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		handler func(t *testing.T) http.HandlerFunc
		options func(*Options)
		want    error
	}{
		{
			name:    "headers_never_sent",
			handler: func(*testing.T) http.HandlerFunc { return stalled },
			options: func(o *Options) { o.HeaderTimeout = 250 * time.Millisecond },
			want:    errNoHeaders,
		},
		{
			name:    "body_silent_after_its_headers",
			handler: silent,
			options: func(o *Options) { o.SilenceTimeout = 20 * time.Millisecond },
			want:    errSilent,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			handler, arrived := signal(tc.handler(t))
			server, requests := serve(t, handler)
			opts := fast()
			opts.Retries = 1
			tc.options(&opts)

			_, err := New(opts).Text(t.Context(), server.URL)
			if !errors.Is(err, tc.want) || !strings.Contains(err.Error(), server.URL) {
				t.Fatalf("Text(%s) error = %v, want %v naming the URL", server.URL, err, tc.want)
			}

			// A request that the client cut while it waited for headers can
			// reach the handler after the client returns.
			await(t, arrived, 2)

			if got := requests.Load(); got != 2 {
				t.Errorf("Text(%s) sent %d requests, want 2", server.URL, got)
			}
		})
	}
}

func TestText_SlowBodyThatKeepsSendingIsNeverCut(t *testing.T) {
	t.Parallel()

	// Each piece comes after a twentieth of the silence timeout, so a busy
	// runner would have to stretch a pause twenty times to cut the body,
	// and all of the pieces still take longer than the timeout.
	const pieces = 25

	opts := fast()
	opts.SilenceTimeout = time.Second

	server, requests := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		for range pieces {
			write(t, w, "x")
			time.Sleep(opts.SilenceTimeout / 20)
		}
	})

	start := time.Now()

	got, err := New(opts).Text(t.Context(), server.URL)
	if err != nil {
		t.Fatalf("Text(%s) error = %v", server.URL, err)
	}

	if want := strings.Repeat("x", pieces); got != want || requests.Load() != 1 {
		t.Errorf("Text(%s) = %q after %d requests, want %q after 1", server.URL, got, requests.Load(), want)
	}

	if elapsed := time.Since(start); elapsed <= opts.SilenceTimeout {
		t.Errorf("the body took %v, want more than the silence timeout %v, or the test proves nothing", elapsed, opts.SilenceTimeout)
	}
}

func TestText_CanceledContextStopsBetweenRetries(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()

	server, requests := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
		cancel()
	})

	opts := fast()
	opts.Backoff = 5 * time.Second
	start := time.Now()

	_, err := New(opts).Text(ctx, server.URL)
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), server.URL) {
		t.Fatalf("Text(%s) error = %v, want context.Canceled naming the URL", server.URL, err)
	}

	if got, elapsed := requests.Load(), time.Since(start); got != 1 || elapsed >= opts.Backoff {
		t.Errorf("Text(%s) sent %d requests in %v, want 1 in less than the backoff %v", server.URL, got, elapsed, opts.Backoff)
	}
}

func TestFile_RetriesABodyCutShort(t *testing.T) {
	t.Parallel()

	server, requests := serve(t, cut(t), text(t, "the whole build"))
	dir := t.TempDir()

	if err := New(fast()).File(t.Context(), server.URL, filepath.Join(dir, "php.zip"), sha("the whole build")); err != nil {
		t.Fatalf("File(%s) error = %v", server.URL, err)
	}

	if diff := cmp.Diff(map[string]string{"php.zip": "the whole build"}, files(t, dir)); diff != "" || requests.Load() != 2 {
		t.Errorf("File(%s) after %d requests, want 2, left (-want +got):\n%s", server.URL, requests.Load(), diff)
	}
}
