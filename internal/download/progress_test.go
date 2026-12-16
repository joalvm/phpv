package download

import (
	"errors"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

// everyRead is a ProgressEvery that lets every read of the body report. A
// positive interval cannot: the clock of Windows moves in steps of about
// half a millisecond, so two reads that come close together find no time
// between them, whatever the interval.
const everyRead = -time.Nanosecond

// reports records what a download tells its Progress function. It holds no
// lock for what it records: the client calls from the goroutine that
// copies the body, so a client that calls from another one fails the race
// detector here.
type reports struct {
	all []Progress

	// heard hands each report to the handler of the server, which waits for
	// the client to count what it sent before it sends more. It is
	// buffered, so a report never waits for the handler.
	heard chan Progress

	dones atomic.Int32
}

func newReports() *reports {
	return &reports{heard: make(chan Progress, 256)}
}

func (r *reports) record(p Progress) {
	r.all = append(r.all, p)

	if p.Done {
		r.dones.Add(1)
	}

	select {
	case r.heard <- p:
	default:
	}
}

// options returns fast options that report to r every every.
func (r *reports) options(every time.Duration) Options {
	opts := fast()
	opts.Progress = r.record
	opts.ProgressEvery = every

	return opts
}

// waitFor blocks the handler of req until the client has counted at least
// sent bytes, so each chunk of a body is reported before the next one
// leaves. The bound only keeps a client that never reports from waiting
// on the silence timeout.
func (r *reports) waitFor(t *testing.T, req *http.Request, sent int64) {
	t.Helper()

	for {
		select {
		case p := <-r.heard:
			if p.Received >= sent {
				return
			}
		case <-req.Context().Done():
			return
		case <-time.After(time.Second):
			t.Errorf("the client reported no progress after %d bytes arrived", sent)

			return
		}
	}
}

// chunked sends chunks one by one under a Content-Length of their sum, and
// waits for each to be reported before the next. size < 0 sends no
// Content-Length.
func chunked(t *testing.T, r *reports, size int, chunks ...string) http.HandlerFunc {
	t.Helper()

	return func(w http.ResponseWriter, req *http.Request) {
		if size >= 0 {
			w.Header().Set("Content-Length", strconv.Itoa(size))
		}

		sent := 0

		for _, chunk := range chunks {
			write(t, w, chunk)

			sent += len(chunk)
			r.waitFor(t, req, int64(sent))
		}
	}
}

// last returns the final report of all, and fails the test when there is
// none.
func last(t *testing.T, all []Progress) Progress {
	t.Helper()

	if len(all) == 0 {
		t.Fatalf("the download made no report")
	}

	return all[len(all)-1]
}

func TestFile_ReportsTheBytesThatArriveUntilTheWholeFile(t *testing.T) {
	t.Parallel()

	chunks := []string{strings.Repeat("a", 1024), strings.Repeat("b", 1024), strings.Repeat("c", 1024)}
	body := strings.Join(chunks, "")
	r := newReports()
	server, _ := serve(t, chunked(t, r, len(body), chunks...))
	dest := filepath.Join(t.TempDir(), "php.zip")

	if err := New(r.options(everyRead)).File(t.Context(), server.URL, dest, sha(body)); err != nil {
		t.Fatalf("File(%s) error = %v", server.URL, err)
	}

	if len(r.all) < len(chunks)+1 {
		t.Fatalf("File(%s) made %d reports, want one per chunk and the last: %+v", server.URL, len(r.all), r.all)
	}

	var received int64

	for i, p := range r.all {
		wantDone := i == len(r.all)-1
		if p.URL != server.URL || p.Total != int64(len(body)) || p.Done != wantDone || p.Received < received {
			t.Errorf("report %d = %+v, want the file of %d bytes at %s, Done %t and no fewer than %d bytes", i, p, len(body), server.URL, wantDone, received)
		}

		received = p.Received
	}

	if got := last(t, r.all).Received; got != int64(len(body)) {
		t.Errorf("File(%s) ended at %d bytes, want the size of the file, %d", server.URL, got, len(body))
	}
}

func TestFile_ReportsOnceWhenTheFirstReportIsAnHourAway(t *testing.T) {
	t.Parallel()

	r := newReports()
	server, _ := serve(t, func(w http.ResponseWriter, _ *http.Request) {
		for _, chunk := range []string{"a ", "bui", "ld"} {
			write(t, w, chunk)
		}
	})

	if err := New(r.options(time.Hour)).File(t.Context(), server.URL, filepath.Join(t.TempDir(), "php.zip"), ""); err != nil {
		t.Fatalf("File(%s) error = %v", server.URL, err)
	}

	want := []Progress{{URL: server.URL, Received: int64(len("a build")), Total: -1, Done: true}}
	if diff := cmp.Diff(want, r.all); diff != "" {
		t.Errorf("File(%s) reports (-want +got):\n%s", server.URL, diff)
	}
}

func TestFile_ReportsMinusOneWhenTheServerGivesNoLength(t *testing.T) {
	t.Parallel()

	r := newReports()
	server, _ := serve(t, chunked(t, r, -1, "first ", "second"))

	if err := New(r.options(everyRead)).File(t.Context(), server.URL, filepath.Join(t.TempDir(), "php.zip"), ""); err != nil {
		t.Fatalf("File(%s) error = %v", server.URL, err)
	}

	for i, p := range r.all {
		if p.Total != -1 {
			t.Errorf("report %d = %+v, want Total -1 of a body with no length", i, p)
		}
	}

	if got := last(t, r.all); !got.Done || got.Received != int64(len("first second")) {
		t.Errorf("File(%s) last report = %+v, want Done at %d bytes", server.URL, got, len("first second"))
	}
}

func TestFile_AnAttemptAfterACutBodyCountsFromZero(t *testing.T) {
	t.Parallel()

	const whole = "abc"

	r := newReports()

	var donesBeforeRetry atomic.Int32

	server, _ := serve(t, cut(t), func(w http.ResponseWriter, _ *http.Request) {
		donesBeforeRetry.Store(r.dones.Load())
		w.Header().Set("Content-Length", strconv.Itoa(len(whole)))
		write(t, w, whole)
	})

	if err := New(r.options(everyRead)).File(t.Context(), server.URL, filepath.Join(t.TempDir(), "php.zip"), sha(whole)); err != nil {
		t.Fatalf("File(%s) error = %v", server.URL, err)
	}

	if got := donesBeforeRetry.Load(); got != 1 {
		t.Errorf("File(%s) had reported %d ends when it sent the retry, want 1: the attempt ends before the next starts", server.URL, got)
	}

	var ends []Progress

	for _, p := range r.all {
		if p.Done {
			ends = append(ends, p)
		}
	}

	// The cut body sent seven bytes, more than the whole file of the second
	// attempt: a count that carried over would pass the size of the file.
	want := []Progress{
		{URL: server.URL, Received: int64(len("partial")), Total: 100, Done: true},
		{URL: server.URL, Received: int64(len(whole)), Total: int64(len(whole)), Done: true},
	}
	if diff := cmp.Diff(want, ends); diff != "" {
		t.Errorf("File(%s) ends of attempts (-want +got):\n%s", server.URL, diff)
	}

	for i, p := range r.all {
		if p.Total == int64(len(whole)) && p.Received > int64(len(whole)) {
			t.Errorf("report %d = %+v counts more than the file of %d bytes", i, p, len(whole))
		}
	}
}

func TestFileFrom_ReportsEachAttemptWithItsOwnAddressAndClosesOneBeforeTheNext(t *testing.T) {
	t.Parallel()

	const whole = "abc"

	r := newReports()
	broken, _ := serve(t, cut(t))
	good, _ := serve(t, text(t, whole))

	var donesWhenTrying []int32

	trying := func(string, error) error {
		donesWhenTrying = append(donesWhenTrying, r.dones.Load())

		return nil
	}

	dest := filepath.Join(t.TempDir(), "php.zip")

	if _, err := New(r.options(everyRead)).FileFrom(t.Context(), []string{broken.URL, good.URL}, dest, sha(whole), trying); err != nil {
		t.Fatalf("FileFrom() error = %v", err)
	}

	// Each of the four attempts at the cut source ended before the next
	// source was asked for.
	if diff := cmp.Diff([]int32{0, 4}, donesWhenTrying); diff != "" {
		t.Errorf("FileFrom() ends reported when each source was asked for (-want +got):\n%s", diff)
	}

	// The cut source sent seven bytes, more than the file of the good one.
	firstGood := slices.IndexFunc(r.all, func(p Progress) bool { return p.URL == good.URL })
	if firstGood < 0 {
		t.Fatalf("FileFrom() made no report of %s: %+v", good.URL, r.all)
	}

	if slices.ContainsFunc(r.all[:firstGood], func(p Progress) bool { return p.URL != broken.URL }) {
		t.Errorf("FileFrom() reports before the first of %s name another address: %+v", good.URL, r.all[:firstGood])
	}

	if slices.ContainsFunc(r.all[firstGood:], func(p Progress) bool { return p.URL != good.URL || p.Received > int64(len(whole)) }) {
		t.Errorf("FileFrom() reports from the first of %s, want only its own, counting up to %d bytes: %+v", good.URL, len(whole), r.all[firstGood:])
	}

	if got := last(t, r.all); got.URL != good.URL || !got.Done || got.Received != int64(len(whole)) {
		t.Errorf("FileFrom() last report = %+v, want the end of the download from %s", got, good.URL)
	}
}

func TestFileFrom_AnAddressThatAnswersAnErrorReportsNothing(t *testing.T) {
	t.Parallel()

	r := newReports()
	down, _ := serve(t, status(http.StatusInternalServerError))
	good, _ := serve(t, text(t, "a build"))

	if _, err := New(r.options(everyRead)).FileFrom(t.Context(), []string{down.URL, good.URL}, filepath.Join(t.TempDir(), "php.zip"), "", recorder(new([]try))); err != nil {
		t.Fatalf("FileFrom() error = %v", err)
	}

	if len(r.all) == 0 {
		t.Fatalf("FileFrom() made no report for the file it saved")
	}

	for i, p := range r.all {
		if p.URL != good.URL {
			t.Errorf("report %d = %+v, want the address that served the file, %s", i, p, good.URL)
		}
	}
}

func TestText_ReportsNothing(t *testing.T) {
	t.Parallel()

	r := newReports()
	server, _ := serve(t, text(t, "a listing"))

	if _, err := New(r.options(everyRead)).Text(t.Context(), server.URL); err != nil {
		t.Fatalf("Text(%s) error = %v", server.URL, err)
	}

	if len(r.all) != 0 {
		t.Errorf("Text(%s) made reports %+v, want none", server.URL, r.all)
	}
}

func TestFile_WithoutAProgressFunctionTheFileArrivesAsBefore(t *testing.T) {
	t.Parallel()

	server, _ := serve(t, text(t, "a build"))
	opts := fast()
	opts.ProgressEvery = everyRead
	dest := filepath.Join(t.TempDir(), "php.zip")

	if err := New(opts).File(t.Context(), server.URL, dest, sha("a build")); err != nil {
		t.Fatalf("File(%s) error = %v", server.URL, err)
	}

	if diff := cmp.Diff(map[string]string{"php.zip": "a build"}, files(t, filepath.Dir(dest))); diff != "" {
		t.Errorf("File(%s) left (-want +got):\n%s", server.URL, diff)
	}
}

func TestNew_ProgressIsReportedEveryHundredMillisecondsUnlessTheOptionsSetIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		set  time.Duration
		want time.Duration
	}{
		{name: "zero", set: 0, want: 100 * time.Millisecond},
		{name: "a_test_wait", set: everyRead, want: everyRead},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := New(Options{ProgressEvery: tc.set}).progressEvery; got != tc.want {
				t.Errorf("New(Options{ProgressEvery: %v}) reports every %v, want %v", tc.set, got, tc.want)
			}
		})
	}
}

func TestFile_EndsTheAttemptOfAFileThatFailsItsChecksum(t *testing.T) {
	t.Parallel()

	r := newReports()
	server, _ := serve(t, declared(t, "other bytes"))

	err := New(r.options(everyRead)).File(t.Context(), server.URL, filepath.Join(t.TempDir(), "php.zip"), sha("a build"))
	if _, ok := errors.AsType[*ChecksumError](err); !ok {
		t.Fatalf("File(%s) error = %v, want a *ChecksumError", server.URL, err)
	}

	size := int64(len("other bytes"))
	if got := last(t, r.all); got != (Progress{URL: server.URL, Received: size, Total: size, Done: true}) {
		t.Errorf("File(%s) last report = %+v, want the end of a whole body", server.URL, got)
	}
}

func TestFile_NeverReportsMoreThanTheBound(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		handler      http.HandlerFunc
		wantReceived int64
		wantTotal    int64
	}{
		{name: "a_body_without_end", handler: endless, wantReceived: bound, wantTotal: -1},
		{name: "a_declared_size_over_the_bound", handler: declares(t, 2*bound), wantReceived: 0, wantTotal: 2 * bound},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			r := newReports()
			server, _ := serve(t, tc.handler)
			opts := r.options(everyRead)
			opts.MaxFileSize = bound

			err := New(opts).File(t.Context(), server.URL, filepath.Join(t.TempDir(), "php.zip"), "")
			if _, ok := errors.AsType[*SizeError](err); !ok {
				t.Fatalf("File(%s) error = %v, want a *SizeError", server.URL, err)
			}

			for i, p := range r.all {
				if p.Received > bound {
					t.Errorf("report %d = %+v, want no more than the bound, %d bytes", i, p, bound)
				}
			}

			if got := last(t, r.all); got != (Progress{URL: server.URL, Received: tc.wantReceived, Total: tc.wantTotal, Done: true}) {
				t.Errorf("File(%s) last report = %+v, want Done at %d of %d", server.URL, got, tc.wantReceived, tc.wantTotal)
			}
		})
	}
}

// steppingClock moves a fixed step each time it is read.
type steppingClock struct {
	at   time.Time
	step time.Duration
}

func (c *steppingClock) now() time.Time {
	c.at = c.at.Add(c.step)

	return c.at
}

func TestFollowedBody_ReportsNoSoonerAndNoOftenerThanTheInterval(t *testing.T) {
	t.Parallel()

	clock := &steppingClock{step: 30 * time.Millisecond}
	r := newReports()

	followed := &followedBody{
		body:    strings.NewReader("123456789"),
		report:  r.record,
		every:   100 * time.Millisecond,
		address: "https://example.test/php.zip",
		total:   9,
		now:     clock.now,
	}
	followed.last = followed.now()

	// One byte per read: the clock reads 60 ms, 90 ms, 120 ms and 150 ms at
	// the first four, and only the fourth finds 100 ms since the start.
	for range 9 {
		if _, err := followed.Read(make([]byte, 1)); err != nil {
			t.Fatalf("Read() error = %v", err)
		}
	}

	followed.end()

	want := []Progress{
		{URL: "https://example.test/php.zip", Received: 4, Total: 9},
		{URL: "https://example.test/php.zip", Received: 8, Total: 9},
		{URL: "https://example.test/php.zip", Received: 9, Total: 9, Done: true},
	}
	if diff := cmp.Diff(want, r.all); diff != "" {
		t.Errorf("reports of nine reads, 30 ms apart, every 100 ms (-want +got):\n%s", diff)
	}
}
