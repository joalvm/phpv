// Package phpbuildtest serves a fake downloads.php.net for tests: the
// releases/ and releases/archives/ listings, sha256sum.txt and the zip of
// each fake build, any of which a test can make fail.
package phpbuildtest

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"html"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

// basePath mirrors the folder of downloads.php.net that holds releases/,
// so a client that drops the path of its base URL fails here as it would
// against the real server.
const basePath = "/~windows/"

// Failure is a way a path of the server fails.
type Failure int

const (
	// ServerError answers 500 Internal Server Error.
	ServerError Failure = iota + 1

	// CutBody sends half of the body under headers that promise all of
	// it, then drops the connection, as a network that fails does.
	CutBody

	// WrongChecksum sends other bytes of the same size, so a zip no longer
	// matches its sum.
	WrongChecksum
)

// Build is a fake build of PHP: a zip that holds Files.
type Build struct {
	// Version is the patch of the build, like 8.5.13.
	Version string

	// Compiler is the compiler of the build, like vs17.
	Compiler string

	// Archived puts the build in releases/archives/, where no line of
	// sha256sum.txt lists it, instead of in releases/.
	Archived bool

	// Files holds the content of each file of the zip by its path, like
	// php.exe or ext/php_curl.dll.
	Files map[string][]byte
}

// File returns the name of the zip, as downloads.php.net names it.
func (b Build) File() string {
	return "php-" + b.Version + "-nts-Win32-" + b.Compiler + "-x64.zip"
}

// Path returns where the zip sits under the URL of the server.
func (b Build) Path() string {
	if b.Archived {
		return "releases/archives/" + b.File()
	}

	return "releases/" + b.File()
}

// Server is a fake downloads.php.net. It closes when its test ends.
type Server struct {
	// URL is the base URL of the builds, the fake of DownloadsURL in
	// package phpbuild, with its final slash.
	URL string

	// files holds the body of each path under URL. NewServer fills it
	// before the first request, so requests read it without the lock.
	files map[string][]byte

	// mu guards failures, which requests read while the test writes it.
	mu       sync.Mutex
	failures map[string]Failure
}

// NewServer starts a fake downloads.php.net that serves builds, the two
// listings that name them and the sha256sum.txt of releases/.
func NewServer(tb testing.TB, builds ...Build) *Server {
	tb.Helper()

	s := &Server{files: map[string][]byte{}, failures: map[string]Failure{}}

	for _, build := range builds {
		s.files[build.Path()] = zipOf(tb, build)
	}

	released := s.zips("releases/")

	s.files["releases/"] = listing("releases", slices.Concat([]string{"archives/"}, released, []string{"sha256sum.txt"}))
	s.files["releases/archives/"] = listing("releases/archives", s.zips("releases/archives/"))
	s.files["releases/sha256sum.txt"] = s.sums(released)

	server := httptest.NewServer(http.HandlerFunc(s.serve))
	tb.Cleanup(server.Close)

	s.URL = server.URL + basePath

	return s
}

// SHA256 returns the sum of the zip the server sends for build, in
// hexadecimal, whether or not sha256sum.txt lists it.
func (s *Server) SHA256(build Build) string {
	return sumOf(s.served(build.Path()))
}

// Fail makes every later request of path fail as failure says. path is
// relative to URL, like releases/archives/ or the Path of a build.
func (s *Server) Fail(path string, failure Failure) {
	s.served(path)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.failures[path] = failure
}

// served returns the body of path, and panics when the server has none:
// a test that names such a path has a typo, and would pass for the wrong
// reason.
func (s *Server) served(path string) []byte {
	data, found := s.files[path]
	if !found {
		panic("phpbuildtest: the server serves no " + path)
	}

	return data
}

// zips returns the names of the zips in folder, sorted as the real
// listings sort them.
func (s *Server) zips(folder string) []string {
	var names []string

	for path := range s.files {
		name, inFolder := strings.CutPrefix(path, folder)
		if inFolder && !strings.Contains(name, "/") {
			names = append(names, name)
		}
	}

	slices.Sort(names)

	return names
}

// sums returns the sha256sum.txt of the zips of releases/ that names
// lists.
func (s *Server) sums(names []string) []byte {
	var text strings.Builder

	for _, name := range names {
		fmt.Fprintf(&text, "%s *%s\n", sumOf(s.files["releases/"+name]), name)
	}

	return []byte(text.String())
}

// serve answers a request under basePath with the body of its path,
// failed as Fail asked.
func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	path, inBase := strings.CutPrefix(r.URL.Path, basePath)
	data, found := s.files[path]

	if !inBase || !found {
		http.NotFound(w, r)

		return
	}

	switch s.failure(path) {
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

func (s *Server) failure(path string) Failure {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.failures[path]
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

// listing returns the index page of folder, shaped like the Apache index
// downloads.php.net serves, with a link to each name.
func listing(folder string, names []string) []byte {
	var page strings.Builder

	fmt.Fprintf(&page, "<html>\n<head><title>Index of %s%s</title></head>\n<body>\n", basePath, folder)

	for _, name := range names {
		fmt.Fprintf(&page, "<a href=\"%s\">%[1]s</a>\n", html.EscapeString(name))
	}

	page.WriteString("</body>\n</html>\n")

	return []byte(page.String())
}

// zipOf returns a zip that holds the files of build. It adds them in the
// order of their paths, with no time, so one build always gives the same
// bytes and the same sum.
func zipOf(tb testing.TB, build Build) []byte {
	tb.Helper()

	var data bytes.Buffer

	archive := zip.NewWriter(&data)

	for _, name := range slices.Sorted(maps.Keys(build.Files)) {
		file, err := archive.Create(name)
		if err != nil {
			tb.Fatalf("add %s to the zip of %s: %v", name, build.File(), err)
		}

		if _, err := file.Write(build.Files[name]); err != nil {
			tb.Fatalf("write %s in the zip of %s: %v", name, build.File(), err)
		}
	}

	if err := archive.Close(); err != nil {
		tb.Fatalf("close the zip of %s: %v", build.File(), err)
	}

	return data.Bytes()
}

func sumOf(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}
