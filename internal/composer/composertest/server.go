// Package composertest serves a fake getcomposer.org for tests: the
// release list at /versions, the file of each release and its checksum,
// any of which a test can make fail or replace.
package composertest

import (
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// Failure is a way a path of the server fails.
type Failure int

const (
	// ServerError answers 500 Internal Server Error.
	ServerError Failure = iota + 1

	// CutBody sends half of the body under headers that promise all of
	// it, then drops the connection, as a network that fails does.
	CutBody

	// WrongChecksum sends other bytes of the same size, so a file no
	// longer matches its sum.
	WrongChecksum
)

// Release is a fake release of Composer: an entry of the stable array of
// the release list, and the file it names.
type Release struct {
	// Version is the version of the release, like 2.11.4.
	Version string

	// Path is where the file of the release sits under URL. Empty means
	// the path getcomposer.org gives it, /download/<Version>/composer.phar.
	Path string

	// File is the content of the file. Nil means a text that names Version,
	// so each release has a sum of its own.
	File []byte
}

// URLPath returns where the file of the release sits under the URL of the
// server, with its first slash.
func (r Release) URLPath() string {
	return cmp.Or(r.Path, "/download/"+r.Version+"/composer.phar")
}

// Content returns the content of the file of the release.
func (r Release) Content() []byte {
	if r.File != nil {
		return r.File
	}

	return []byte("composer.phar " + r.Version)
}

// decoys are the other arrays of the release list, whose releases the
// client must leave out: a preview above every stable release, and a
// snapshot whose version is a commit.
const decoys = `"preview":[{"path":"/download/99.0.0/composer.phar","version":"99.0.0"}],` +
	`"snapshot":[{"path":"/composer.phar","version":"3f1c2a9b7d4e5f60718293a4b5c6d7e8f9012345"}]`

// failure is a failed path: how it fails, and whether only its next
// request does.
type failure struct {
	kind Failure
	once bool
}

// Server is a fake getcomposer.org. It closes when its test ends.
type Server struct {
	// URL is the base URL of the server, without a final slash: a path
	// that the release list gives is added to it as it is.
	URL string

	// mu guards the fields below, which requests and the test both use.
	mu       sync.Mutex
	files    map[string][]byte
	failures map[string]failure
	requests []string
}

// NewServer starts a fake getcomposer.org whose stable array lists
// releases in the order given, and which serves the file of each release
// with its .sha256sum, as <sum>  composer.phar.
func NewServer(tb testing.TB, releases ...Release) *Server {
	tb.Helper()

	s := &Server{files: map[string][]byte{}, failures: map[string]failure{}}

	entries := make([]string, 0, len(releases))

	for _, release := range releases {
		path := release.URLPath()
		content := release.Content()

		s.files[path] = content
		s.files[path+".sha256sum"] = []byte(sumOf(content) + "  composer.phar\n")
		entries = append(entries, fmt.Sprintf(`{"path":%s,"version":%s}`, strconv.Quote(path), strconv.Quote(release.Version)))
	}

	s.files["/versions"] = []byte(`{"stable":[` + strings.Join(entries, ",") + `],` + decoys + `}`)

	server := httptest.NewServer(http.HandlerFunc(s.serve))
	tb.Cleanup(server.Close)

	s.URL = server.URL

	return s
}

// SHA256 returns the sum of the file the server sends for release, in
// hexadecimal.
func (s *Server) SHA256(release Release) string {
	return sumOf(s.served(release.URLPath()))
}

// Fail makes every later request of path fail as kind says. path is the
// path of the request, with its first slash, like /versions.
func (s *Server) Fail(path string, kind Failure) {
	s.setFailure(path, failure{kind: kind})
}

// FailOnce makes the next request of path fail as kind says, and the
// requests after it answer as they did, like a download that a retry
// gets right.
func (s *Server) FailOnce(path string, kind Failure) {
	s.setFailure(path, failure{kind: kind, once: true})
}

// Serve makes the server send body for path from now on, like a release
// list that breaks the rules of the format, or a checksum that is no sum.
func (s *Server) Serve(path, body string) {
	s.served(path)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.files[path] = []byte(body)
}

// Requests returns the path of every request the server got, in the order
// it got them, the ones it answered 404 included.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.requests)
}

// served returns the body of path, and panics when the server has none: a
// test that names such a path has a typo, and would pass for the wrong
// reason.
func (s *Server) served(path string) []byte {
	s.mu.Lock()
	defer s.mu.Unlock()

	data, found := s.files[path]
	if !found {
		panic("composertest: the server serves no " + path)
	}

	return data
}

func (s *Server) setFailure(path string, f failure) {
	s.served(path)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.failures[path] = f
}

// serve answers a request with the body of its path, failed as Fail or
// FailOnce asked.
func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	data, kind, found := s.take(r.URL.Path)
	if !found {
		http.NotFound(w, r)

		return
	}

	switch kind {
	case ServerError:
		http.Error(w, "a failure the test asked for", http.StatusInternalServerError)
	case CutBody:
		send(w, data[:len(data)/2], len(data))
	case WrongChecksum:
		send(w, inverted(data), len(data))
	default:
		send(w, data, len(data))
	}
}

// take records a request of path and returns the body that answers it
// and how it must fail, if it must. A failure of FailOnce is spent here.
func (s *Server) take(path string) (data []byte, kind Failure, found bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.requests = append(s.requests, path)

	data, found = s.files[path]
	if !found {
		return nil, 0, false
	}

	f := s.failures[path]
	if f.once {
		delete(s.failures, path)
	}

	return data, f.kind, true
}

// send writes body under a Content-Length of size. When body is shorter,
// the server drops the connection once the handler returns. A client that
// hangs up sees its own error, so the server has nothing to report.
func send(w http.ResponseWriter, body []byte, size int) {
	w.Header().Set("Content-Length", strconv.Itoa(size))

	_, _ = w.Write(body)
}

// inverted returns data with every bit flipped.
func inverted(data []byte) []byte {
	flipped := make([]byte, len(data))

	for i, b := range data {
		flipped[i] = ^b
	}

	return flipped
}

func sumOf(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}
