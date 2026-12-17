// Package phpbuildtest serves a fake downloads.php.net for tests: the
// releases/ and releases/archives/ listings, sha256sum.txt, releases.json,
// the support document, the zip of each fake build and its SPDX document,
// any of which a test can make fail. A fake mirror serves copies of the
// zips.
package phpbuildtest

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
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

	// NotFound answers 404 Not Found, as for a file that is not there.
	NotFound

	// Unavailable answers 503 Service Unavailable, as a host that is down.
	Unavailable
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

	// Unlisted leaves a build of releases/ without a line in
	// sha256sum.txt.
	Unlisted bool

	// Files holds the content of each file of the zip by its path, like
	// php.exe or ext/php_curl.dll.
	Files map[string][]byte

	// SPDX, when not nil, is served as the SPDX document of the zip, at
	// its Path with .spdx.json added. SPDX makes one.
	SPDX []byte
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

// store holds the body of each path of a fake server and how a test
// made each fail.
type store struct {
	// files holds the body of each path. The constructor fills it before
	// the first request. mu guards it too, since SetSupport replaces a body
	// that requests read.
	files map[string][]byte

	// mu guards failures, which requests read while the test writes it,
	// and asked, which requests write while the test reads it.
	mu       sync.Mutex
	failures map[string]Failure
	asked    map[string]int
}

func newStore() store {
	return store{files: map[string][]byte{}, failures: map[string]Failure{}, asked: map[string]int{}}
}

// closeWith closes server, which serves s, when the test ends, and lets go of
// the bodies. Package testing keeps each test that ended, and what its cleanup
// holds, until the last one of the package ends: the zips of all would add up to
// gigabytes.
func (s *store) closeWith(tb testing.TB, server *httptest.Server) {
	tb.Helper()

	tb.Cleanup(func() {
		server.Close()

		s.mu.Lock()
		defer s.mu.Unlock()

		s.files = nil
	})
}

// Asked returns how many requests path got, found or not. path is as for
// Fail.
func (s *store) Asked(path string) int {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.asked[path]
}

// Server is a fake downloads.php.net. It closes when its test ends.
type Server struct {
	store

	// URL is the base URL of the builds, the fake of DownloadsURL in
	// package phpbuild, with its final slash.
	URL string
}

// NewServer starts a fake downloads.php.net that serves builds, the two
// listings that name them and the sha256sum.txt of releases/.
func NewServer(tb testing.TB, builds ...Build) *Server {
	tb.Helper()

	s := &Server{store: newStore()}

	for _, build := range builds {
		s.files[build.Path()] = zipOf(tb, build)
		if build.SPDX != nil {
			s.files[build.Path()+".spdx.json"] = build.SPDX
		}
	}

	released := s.zips("releases/")

	s.files["releases/"] = listing("releases", slices.Concat([]string{"archives/"}, released, []string{"sha256sum.txt"}))
	s.files["releases/archives/"] = listing("releases/archives", s.zips("releases/archives/"))
	s.files["releases/sha256sum.txt"] = s.sums(builds)
	s.files["releases/releases.json"] = s.releasesJSON(tb, builds)
	s.files[BranchesPath] = []byte("[]")

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path, inBase := strings.CutPrefix(r.URL.Path, basePath)
		if !inBase {
			http.NotFound(w, r)

			return
		}

		s.serve(w, r, path)
	}))
	s.closeWith(tb, server)

	s.URL = server.URL + basePath

	return s
}

// ReleasesJSONURL returns the URL of the releases.json of the server,
// which names every build of releases/ with its sum, the fake of
// ReleasesJSONURL in package phpbuild.
func (s *Server) ReleasesJSONURL() string {
	return s.URL + "releases/releases.json"
}

// SHA256 returns the sum of the zip the server sends for build, in
// hexadecimal, whether or not sha256sum.txt lists it.
func (s *Server) SHA256(build Build) string {
	return sumOf(s.served(build.Path()))
}

// Fail makes every later request of path fail as failure says. path is
// relative to URL, like releases/archives/ or the Path of a build.
func (s *store) Fail(path string, failure Failure) {
	s.served(path)

	s.mu.Lock()
	defer s.mu.Unlock()

	s.failures[path] = failure
}

// served returns the body of path, and panics when the server has none:
// a test that names such a path has a typo, and would pass for the wrong
// reason.
func (s *store) served(path string) []byte {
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

// sums returns the sha256sum.txt of releases/: a line for each of builds
// that is there, but for the unlisted ones.
func (s *Server) sums(builds []Build) []byte {
	var text strings.Builder

	for _, build := range builds {
		if !build.Archived && !build.Unlisted {
			fmt.Fprintf(&text, "%s *%s\n", sumOf(s.files[build.Path()]), build.File())
		}
	}

	return []byte(text.String())
}

// serve answers a request of path with its body, failed as Fail asked.
func (s *store) serve(w http.ResponseWriter, r *http.Request, path string) {
	s.mu.Lock()
	s.asked[path]++
	data, found := s.files[path]
	s.mu.Unlock()

	if !found {
		http.NotFound(w, r)

		return
	}

	switch s.failure(path) {
	case ServerError:
		http.Error(w, "a failure the test asked for", http.StatusInternalServerError)
	case NotFound:
		http.NotFound(w, r)
	case Unavailable:
		http.Error(w, "a host the test made fail", http.StatusServiceUnavailable)
	case CutBody:
		send(w, data[:len(data)/2], len(data))
	case WrongChecksum:
		send(w, inverted(data), len(data))
	default:
		send(w, data, len(data))
	}
}

func (s *store) failure(path string) Failure {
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
		file, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: methodOf(build.Files[name])})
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

// methodOf returns how the zip holds data: deflated, as the real ones hold every
// file, or as it is when data is a whole program, like the fake PHP. Each test
// that installs makes its zip, and deflating a program again and again was most
// of what the tests of a package did.
func methodOf(data []byte) uint16 {
	const program = 1 << 20

	if len(data) >= program {
		return zip.Store
	}

	return zip.Deflate
}

func sumOf(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

// releasesJSON returns the releases.json of the builds of releases/: per
// minor version, the zip and sum of its NTS x64 build, beside a
// thread-safe one that phpv skips.
func (s *Server) releasesJSON(tb testing.TB, builds []Build) []byte {
	tb.Helper()

	type zipEntry struct {
		Path   string `json:"path"`
		SHA256 string `json:"sha256"`
	}

	minors := map[string]map[string]any{}

	for _, build := range builds {
		if build.Archived {
			continue
		}

		minor := minorOf(build.Version)
		if minors[minor] == nil {
			minors[minor] = map[string]any{"version": build.Version}
		}

		entry := map[string]zipEntry{"zip": {Path: build.File(), SHA256: sumOf(s.files[build.Path()])}}
		minors[minor]["nts-"+build.Compiler+"-x64"] = entry
		minors[minor]["ts-"+build.Compiler+"-x64"] = map[string]zipEntry{"zip": {Path: "php-" + build.Version + "-Win32-" + build.Compiler + "-x64.zip", SHA256: strings.Repeat("0", 64)}}
	}

	data, err := json.Marshal(minors)
	if err != nil {
		tb.Fatalf("write releases.json: %v", err)
	}

	return data
}

// minorOf returns the minor version of a patch, like 8.5 for 8.5.13.
func minorOf(version string) string {
	parts := strings.SplitN(version, ".", 3)
	if len(parts) < 2 {
		return version
	}

	return parts[0] + "." + parts[1]
}

// SPDX returns an SPDX document that gives sha256 as the SHA-256 of the
// package file, the zip named file. A dependency with its own checksum
// comes first, as in the real documents, so a reader that takes the first
// package it finds reads the wrong sum.
func SPDX(file, sha256 string) []byte {
	return []byte(`{"spdxVersion":"SPDX-2.3","documentDescribes":["SPDXRef-PHP"],"packages":[` +
		`{"SPDXID":"SPDXRef-Dependency-zlib","packageFileName":"zlib-1.3.2-vs17-x64.zip","checksums":[{"algorithm":"SHA256","checksumValue":"` + strings.Repeat("ab", 32) + `"}]},` +
		`{"SPDXID":"SPDXRef-PHP","packageFileName":"` + file + `","checksums":[{"algorithm":"SHA1","checksumValue":"` + strings.Repeat("cd", 20) + `"},{"algorithm":"SHA256","checksumValue":"` + sha256 + `"}]}]}`)
}

// Mirror is a fake host outside the PHP project, like php-builder-windows,
// that serves copies of zips in two forms of URL. It closes when its test
// ends.
type Mirror struct {
	store

	// PerMinorURL is the base URL of the copies in a folder per minor
	// version, like php8.5/, as the releases of php-builder-windows on
	// GitHub hold them.
	PerMinorURL string

	// FlatURL is the base URL of the copies in one folder, as Cloudsmith
	// holds them.
	FlatURL string
}

// NewMirror starts a fake mirror that serves the zip of each build, the
// same bytes as NewServer serves for it.
func NewMirror(tb testing.TB, builds ...Build) *Mirror {
	tb.Helper()

	m := &Mirror{store: newStore()}

	for _, build := range builds {
		data := zipOf(tb, build)
		m.files[m.PerMinorPath(build)] = data
		m.files[m.FlatPath(build)] = data
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		m.serve(w, r, strings.TrimPrefix(r.URL.Path, "/"))
	}))
	m.closeWith(tb, server)

	m.PerMinorURL = server.URL + "/per-minor/"
	m.FlatURL = server.URL + "/flat/"

	return m
}

// PerMinorPath returns the path of the copy of build under PerMinorURL,
// relative to the server, for Fail.
func (m *Mirror) PerMinorPath(build Build) string {
	return "per-minor/php" + minorOf(build.Version) + "/" + build.File()
}

// FlatPath returns the path of the copy of build under FlatURL, relative
// to the server, for Fail.
func (m *Mirror) FlatPath(build Build) string {
	return "flat/" + build.File()
}
