package download

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
)

// fast returns options whose waits are counted in milliseconds, the wait
// for a busy destination too. Its timeouts are bounds that a test which
// does not attack them never reaches.
func fast() Options {
	return Options{
		HeaderTimeout:  5 * time.Second,
		SilenceTimeout: 5 * time.Second,
		Backoff:        time.Millisecond,
		BusyWait:       50 * time.Millisecond,
	}
}

// serve answers the n-th request with the n-th handler, and every later
// request with the last one. It counts the requests.
func serve(t *testing.T, handlers ...http.HandlerFunc) (*httptest.Server, *atomic.Int32) {
	t.Helper()

	var requests atomic.Int32

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		n := int(requests.Add(1))
		handlers[min(n, len(handlers))-1](w, r)
	}))
	t.Cleanup(server.Close)

	return server, &requests
}

// write sends data and flushes it, so the client reads it at once.
func write(t *testing.T, w http.ResponseWriter, data string) {
	t.Helper()

	if _, err := io.WriteString(w, data); err != nil {
		t.Errorf("write the response: %v", err)

		return
	}

	if err := http.NewResponseController(w).Flush(); err != nil {
		t.Errorf("flush the response: %v", err)
	}
}

func status(code int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(code)
	}
}

func text(t *testing.T, body string) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, _ *http.Request) {
		write(t, w, body)
	}
}

// cut promises a longer body than it sends, so the server drops the
// connection once the handler returns.
func cut(t *testing.T) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", "100")
		write(t, w, "partial")
	}
}

// received returns what a handler put in seen. A handler fills it before
// it answers, so after a request it is never empty; a client that sent
// nothing fails the test instead of hanging it.
func received(t *testing.T, seen <-chan string) string {
	t.Helper()

	select {
	case value := <-seen:
		return value
	default:
		t.Fatalf("no request reached the server")

		return ""
	}
}

func TestNew_ZeroOptionsTakeTheProductionValues(t *testing.T) {
	t.Parallel()

	client := New(Options{})

	got := []any{client.headerTimeout, client.silenceTimeout, client.retries, client.backoff, client.maxFileSize}
	want := []any{30 * time.Second, 30 * time.Second, 3, time.Second, int64(512 << 20)}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("New(Options{}) timeouts, retries, backoff and bound of a file (-want +got):\n%s", diff)
	}

	transport, ok := client.httpClient.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("New(Options{}) transport = %T, want *http.Transport", client.httpClient.Transport)
	}

	if reflect.ValueOf(transport.Proxy).Pointer() != reflect.ValueOf(http.ProxyFromEnvironment).Pointer() {
		t.Errorf("New(Options{}) proxy is not http.ProxyFromEnvironment")
	}
}

func TestText_ReadsABodyUpTo16MiB(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		size  int
		fails bool
	}{
		{name: "at_the_limit", size: maxTextSize},
		{name: "over_the_limit", size: maxTextSize + 1, fails: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server, requests := serve(t, text(t, strings.Repeat("a", tc.size)))

			got, err := New(fast()).Text(t.Context(), server.URL)
			if (err != nil) != tc.fails || (!tc.fails && len(got) != tc.size) {
				t.Fatalf("Text(%s) = %d bytes, error %v; want %d bytes, failing: %t", server.URL, len(got), err, tc.size, tc.fails)
			}

			if got := requests.Load(); got != 1 {
				t.Errorf("Text(%s) sent %d requests, want 1", server.URL, got)
			}
		})
	}
}

func TestText_SendsTheUserAgent(t *testing.T) {
	t.Parallel()

	agents := make(chan string, 1)
	server, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		agents <- r.UserAgent()
		write(t, w, "listing")
	})

	opts := fast()
	opts.UserAgent = "phpv/test"

	if _, err := New(opts).Text(t.Context(), server.URL); err != nil {
		t.Fatalf("Text(%s) error = %v", server.URL, err)
	}

	if got := received(t, agents); got != opts.UserAgent {
		t.Errorf("Text(%s) sent User-Agent %q, want %q", server.URL, got, opts.UserAgent)
	}
}

func TestText_GoesThroughTheProxy(t *testing.T) {
	t.Parallel()

	asked := make(chan string, 1)
	proxy, _ := serve(t, func(w http.ResponseWriter, r *http.Request) {
		asked <- r.URL.String()
		write(t, w, "from the proxy")
	})

	proxyURL, err := url.Parse(proxy.URL)
	if err != nil {
		t.Fatalf("parse %s: %v", proxy.URL, err)
	}

	opts := fast()
	opts.Proxy = http.ProxyURL(proxyURL)

	// A host under .invalid never resolves: only the proxy can answer.
	const target = "http://downloads.php.invalid/~windows/releases/"

	got, err := New(opts).Text(t.Context(), target)
	if err != nil {
		t.Fatalf("Text(%s) error = %v", target, err)
	}

	if seen := received(t, asked); got != "from the proxy" || seen != target {
		t.Errorf("Text(%s) = %q, proxy asked for %q; want %q, asked for %s", target, got, seen, "from the proxy", target)
	}
}

func TestText_MalformedURLFails(t *testing.T) {
	t.Parallel()

	const target = "http://[::1"

	if _, err := New(fast()).Text(t.Context(), target); err == nil || !strings.Contains(err.Error(), target) {
		t.Errorf("Text(%s) error = %v, want an error naming the URL", target, err)
	}
}

func TestNew_BusyWaitIsTheProductionWaitUnlessTheOptionsSetIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		set  time.Duration
		want time.Duration
	}{
		{name: "zero", set: 0, want: platform.BusyWait},
		{name: "a_test_wait", set: 40 * time.Millisecond, want: 40 * time.Millisecond},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := New(Options{BusyWait: tc.set}).busyWait; got != tc.want {
				t.Errorf("New(Options{BusyWait: %v}) waits %v for a busy file, want %v", tc.set, got, tc.want)
			}
		})
	}
}
