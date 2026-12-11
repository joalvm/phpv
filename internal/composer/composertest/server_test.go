package composertest

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// get sends a GET of url and returns its status and its body, with the
// error of reading the body.
func get(t *testing.T, url string) (int, []byte, error) {
	t.Helper()

	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, url, nil)
	if err != nil {
		t.Fatalf("build the request of %s: %v", url, err)
	}

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", url, err)
	}

	defer func() {
		if err := resp.Body.Close(); err != nil {
			t.Errorf("close the body of %s: %v", url, err)
		}
	}()

	body, err := io.ReadAll(resp.Body)

	return resp.StatusCode, body, err
}

// body returns the body of url, which must answer 200 OK in full.
func body(t *testing.T, url string) []byte {
	t.Helper()

	status, data, err := get(t, url)
	if err != nil || status != http.StatusOK {
		t.Fatalf("GET %s = %d, %v; want 200 OK", url, status, err)
	}

	return data
}

func sha(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

func TestRelease_NamesItsFileAsGetcomposerOrgDoes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		release Release
		path    string
		content string
	}{
		{name: "by_default", release: Release{Version: "2.11.4"}, path: "/download/2.11.4/composer.phar", content: "composer.phar 2.11.4"},
		{name: "as_given", release: Release{Version: "2.2.34", Path: "/lts/composer.phar", File: []byte("the phar")}, path: "/lts/composer.phar", content: "the phar"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.release.URLPath(); got != tc.path {
				t.Errorf("URLPath() = %q, want %q", got, tc.path)
			}

			if got := string(tc.release.Content()); got != tc.content {
				t.Errorf("Content() = %q, want %q", got, tc.content)
			}
		})
	}
}

func TestNewServer_ListsTheStableReleasesInTheOrderOfTheTest(t *testing.T) {
	t.Parallel()

	server := NewServer(t, Release{Version: "2.2.34"}, Release{Version: "2.11.4"}, Release{Version: "2.9.0", Path: "/lts/composer.phar"})

	var list map[string][]map[string]string
	if err := json.Unmarshal(body(t, server.URL+"/versions"), &list); err != nil {
		t.Fatalf("decode the release list: %v", err)
	}

	want := []map[string]string{
		{"path": "/download/2.2.34/composer.phar", "version": "2.2.34"},
		{"path": "/download/2.11.4/composer.phar", "version": "2.11.4"},
		{"path": "/lts/composer.phar", "version": "2.9.0"},
	}

	if diff := cmp.Diff(want, list["stable"]); diff != "" {
		t.Errorf("the stable array of /versions (-want +got):\n%s", diff)
	}

	if len(list["preview"]) == 0 || len(list["snapshot"]) == 0 {
		t.Errorf("/versions = %v, want a preview and a snapshot that a client must leave out", list)
	}
}

func TestNewServer_ServesEachFileWithItsChecksum(t *testing.T) {
	t.Parallel()

	release := Release{Version: "2.11.4"}
	server := NewServer(t, release, Release{Version: "2.2.34", Path: "/lts/composer.phar", File: []byte("the lts phar")})

	data := body(t, server.URL+release.URLPath())
	if string(data) != string(release.Content()) {
		t.Errorf("GET %s = %q, want %q", release.URLPath(), data, release.Content())
	}

	want := sha(data) + "  composer.phar\n"
	if got := string(body(t, server.URL+release.URLPath()+".sha256sum")); got != want {
		t.Errorf("the checksum of %s = %q, want %q", release.URLPath(), got, want)
	}

	if got := server.SHA256(release); got != sha(data) {
		t.Errorf("SHA256() = %s, want the sum of the file it serves, %s", got, sha(data))
	}
}

func TestNewServer_AnswersNotFoundForAnythingElse(t *testing.T) {
	t.Parallel()

	server := NewServer(t, Release{Version: "2.11.4"})

	for _, path := range []string{"/download/9.9.9/composer.phar", "/versions/", "/download/99.0.0/composer.phar"} {
		if status, _, _ := get(t, server.URL+path); status != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, status)
		}
	}
}

func TestServer_RequestsListsEachPathInTheOrderAsked(t *testing.T) {
	t.Parallel()

	release := Release{Version: "2.11.4"}
	server := NewServer(t, release)

	if got := server.Requests(); len(got) != 0 {
		t.Errorf("Requests() before any request = %v, want none", got)
	}

	body(t, server.URL+"/versions")
	body(t, server.URL+release.URLPath())
	_, _, _ = get(t, server.URL+"/missing")

	want := []string{"/versions", release.URLPath(), "/missing"}
	if diff := cmp.Diff(want, server.Requests()); diff != "" {
		t.Errorf("Requests() (-want +got):\n%s", diff)
	}
}

func TestServer_PanicsOnAPathItDoesNotServe(t *testing.T) {
	t.Parallel()

	server := NewServer(t, Release{Version: "2.11.4"})

	tests := []struct {
		name string
		call func()
	}{
		{name: "Fail", call: func() { server.Fail("/version", ServerError) }},
		{name: "FailOnce", call: func() { server.FailOnce("/version", ServerError) }},
		{name: "Serve", call: func() { server.Serve("/version", "{}") }},
		{name: "SHA256", call: func() { server.SHA256(Release{Version: "9.9.9"}) }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			defer func() {
				if recover() == nil {
					t.Errorf("%s of a path the server does not serve returned, want a panic", tc.name)
				}
			}()

			tc.call()
		})
	}
}

func TestServer_FailMakesAPathFail(t *testing.T) {
	t.Parallel()

	release := Release{Version: "2.11.4"}

	tests := []struct {
		name string
		path string
	}{
		{name: "list", path: "/versions"},
		{name: "file", path: release.URLPath()},
		{name: "checksum", path: release.URLPath() + ".sha256sum"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := NewServer(t, release)
			url := server.URL + tc.path
			whole := body(t, url)

			server.Fail(tc.path, ServerError)

			if status, _, _ := get(t, url); status != http.StatusInternalServerError {
				t.Errorf("GET %s with ServerError = %d, want 500", tc.path, status)
			}

			server.Fail(tc.path, CutBody)

			if _, _, err := get(t, url); !errors.Is(err, io.ErrUnexpectedEOF) {
				t.Errorf("GET %s with CutBody read error = %v, want io.ErrUnexpectedEOF", tc.path, err)
			}

			server.Fail(tc.path, WrongChecksum)

			if tampered := body(t, url); len(tampered) != len(whole) || sha(tampered) == sha(whole) {
				t.Errorf("GET %s with WrongChecksum = the same bytes, want other bytes of the same size", tc.path)
			}
		})
	}
}

func TestServer_FailOnceFailsTheNextRequestOnly(t *testing.T) {
	t.Parallel()

	release := Release{Version: "2.11.4"}
	server := NewServer(t, release)
	url := server.URL + release.URLPath()

	server.FailOnce(release.URLPath(), CutBody)

	if _, _, err := get(t, url); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Errorf("the first GET after FailOnce read error = %v, want io.ErrUnexpectedEOF", err)
	}

	if got := body(t, url); string(got) != string(release.Content()) {
		t.Errorf("the second GET after FailOnce = %q, want the whole file", got)
	}
}

func TestServer_ServeReplacesTheBodyOfAPath(t *testing.T) {
	t.Parallel()

	release := Release{Version: "2.11.4"}
	server := NewServer(t, release)

	server.Serve("/versions", "this is not JSON")
	server.Serve(release.URLPath()+".sha256sum", "abc  composer.phar")

	if got := string(body(t, server.URL+"/versions")); got != "this is not JSON" {
		t.Errorf("GET /versions after Serve = %q, want the text given", got)
	}

	if got := string(body(t, server.URL+release.URLPath()+".sha256sum")); !strings.HasPrefix(got, "abc") {
		t.Errorf("the checksum after Serve = %q, want the text given", got)
	}
}
