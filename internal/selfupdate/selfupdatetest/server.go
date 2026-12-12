// Package selfupdatetest serves a fake release page of phpv for tests: the
// checksums.txt of the latest release and the zip of each architecture,
// which a test can make fail or replace. phpv self-update and the install
// script read the same page, so the tests of both run against this one
// fake, which owns the names and the format of the files of a release.
package selfupdatetest

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// LatestChecksumsPath is where the checksums of the latest release sit
// under the URL of the server. Like GitHub, the server answers it with a
// redirect to the checksums of the tag.
const LatestChecksumsPath = "/latest/download/checksums.txt"

// Failure is a way a path of the server fails.
type Failure int

const (
	// ServerError answers 500 Internal Server Error.
	ServerError Failure = iota + 1

	// WrongChecksum sends other bytes of the same size, so a file no longer
	// matches its sum.
	WrongChecksum
)

// Release is a fake release of phpv, the latest one the server lists.
type Release struct {
	// Version is the tag of the release, like v0.1.1.
	Version string

	// Zips holds the zip of each architecture, by the name that GOARCH
	// gives it, like amd64. An architecture that is not here has no zip in
	// the release.
	Zips map[string][]byte
}

// ZipName returns the name of the zip of arch, as GoReleaser names it:
// phpv_<version without its v>_windows_<arch>.zip.
func (r Release) ZipName(arch string) string {
	return "phpv_" + strings.TrimPrefix(r.Version, "v") + "_windows_" + arch + ".zip"
}

// ZipPath returns where the zip of arch sits under the URL of the server,
// with its first slash.
func (r Release) ZipPath(arch string) string {
	return "/download/" + r.Version + "/" + r.ZipName(arch)
}

// ChecksumsPath returns where the checksums of the release sit under the
// URL of the server, with its first slash.
func (r Release) ChecksumsPath() string {
	return "/download/" + r.Version + "/checksums.txt"
}

// Checksums returns the text of checksums.txt: a line, <sha256>  <name>, for
// each zip, in the order of the architectures.
func (r Release) Checksums() string {
	var text strings.Builder

	for _, arch := range slices.Sorted(maps.Keys(r.Zips)) {
		_, _ = fmt.Fprintf(&text, "%s  %s\n", Sum(r.Zips[arch]), r.ZipName(arch))
	}

	return text.String()
}

// Sum returns the SHA-256 of data in lowercase hexadecimal.
func Sum(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

// Server is a fake release page of phpv. It closes when its test ends.
type Server struct {
	// URL is the base URL of the server, without a final slash: the URL of
	// the releases of phpv, which a path is added to as it is.
	URL string

	// mu guards the fields below, which requests and the test both use.
	mu       sync.Mutex
	files    map[string][]byte
	failures map[string]Failure
	requests []string
	latest   string
	redirect string
}

// NewServer starts a fake release page whose latest release is release.
func NewServer(tb testing.TB, release Release) *Server {
	tb.Helper()

	s := &Server{
		files:    map[string][]byte{release.ChecksumsPath(): []byte(release.Checksums())},
		failures: map[string]Failure{},
		latest:   LatestChecksumsPath,
		redirect: release.ChecksumsPath(),
	}

	for arch, zip := range release.Zips {
		s.files[release.ZipPath(arch)] = zip
	}

	server := httptest.NewServer(http.HandlerFunc(s.serve))
	tb.Cleanup(server.Close)

	s.URL = server.URL

	return s
}

// Fail makes every later request of path fail as kind says. path is the
// path of the request, with its first slash.
func (s *Server) Fail(path string, kind Failure) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.require(path)

	s.failures[path] = kind
}

// Serve makes the server send body for path from now on, like a
// checksums.txt that lists a file that is no zip.
func (s *Server) Serve(path, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.require(path)

	s.files[path] = []byte(body)
}

// Requests returns the path of every request the server got, in the order
// it got them, the ones it answered 404 included.
func (s *Server) Requests() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.requests)
}

// require panics when the server serves no path: a test that names such a
// path has a typo, and would pass for the wrong reason. The caller holds mu.
func (s *Server) require(path string) {
	if _, found := s.files[path]; !found && path != s.latest {
		panic("selfupdatetest: the server serves no " + path)
	}
}

// serve answers a request as the page of a release does.
func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	data, kind, found := s.take(r.URL.Path)

	switch {
	case kind == ServerError:
		http.Error(w, "a failure the test asked for", http.StatusInternalServerError)
	case r.URL.Path == s.latest:
		http.Redirect(w, r, s.redirect, http.StatusFound)
	case !found:
		http.NotFound(w, r)
	case kind == WrongChecksum:
		send(w, inverted(data))
	default:
		send(w, data)
	}
}

// take records a request of path and returns its body, how it must fail, if
// it must, and whether the server serves the path.
func (s *Server) take(path string) (data []byte, kind Failure, found bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.requests = append(s.requests, path)
	data, found = s.files[path]

	return data, s.failures[path], found
}

func send(w http.ResponseWriter, body []byte) {
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))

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
