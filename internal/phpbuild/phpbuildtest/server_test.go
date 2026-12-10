package phpbuildtest

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// releasedBuild returns a build of releases/ with two files.
func releasedBuild() Build {
	return Build{
		Version:  "8.5.13",
		Compiler: "vs17",
		Files: map[string][]byte{
			"php.exe":          []byte("a fake php.exe"),
			"ext/php_curl.dll": []byte("a fake curl extension"),
		},
	}
}

// archivedBuild returns a build of archives/.
func archivedBuild() Build {
	return Build{
		Version:  "8.4.27",
		Compiler: "vs17",
		Archived: true,
		Files:    map[string][]byte{"php.exe": []byte("an older fake php.exe")},
	}
}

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

// unzip returns the content of each file of a zip by its path.
func unzip(t *testing.T, data []byte) map[string][]byte {
	t.Helper()

	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("open the zip: %v", err)
	}

	files := map[string][]byte{}

	for _, file := range archive.File {
		reader, err := file.Open()
		if err != nil {
			t.Fatalf("open %s in the zip: %v", file.Name, err)
		}

		content, err := io.ReadAll(reader)
		if err != nil {
			t.Fatalf("read %s in the zip: %v", file.Name, err)
		}

		if err := reader.Close(); err != nil {
			t.Fatalf("close %s in the zip: %v", file.Name, err)
		}

		files[file.Name] = content
	}

	return files
}

func sha(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

func TestBuild_NamesItsZipAsDownloadsPHPNetDoes(t *testing.T) {
	t.Parallel()

	released, archived := releasedBuild(), archivedBuild()

	got := []string{released.File(), released.Path(), archived.Path()}
	want := []string{
		"php-8.5.13-nts-Win32-vs17-x64.zip",
		"releases/php-8.5.13-nts-Win32-vs17-x64.zip",
		"releases/archives/php-8.4.27-nts-Win32-vs17-x64.zip",
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("File and Path (-want +got):\n%s", diff)
	}
}

func TestNewServer_ServesTheZipOfEachBuildWithItsFiles(t *testing.T) {
	t.Parallel()

	released, archived := releasedBuild(), archivedBuild()
	server := NewServer(t, released, archived)

	for _, build := range []Build{released, archived} {
		data := body(t, server.URL+build.Path())

		if diff := cmp.Diff(build.Files, unzip(t, data)); diff != "" {
			t.Errorf("the zip of %s (-want +got):\n%s", build.File(), diff)
		}

		if got := server.SHA256(build); got != sha(data) {
			t.Errorf("SHA256(%s) = %s, want the sum of the zip it serves, %s", build.File(), got, sha(data))
		}
	}
}

func TestNewServer_ListsEachBuildInItsFolder(t *testing.T) {
	t.Parallel()

	released, archived := releasedBuild(), archivedBuild()
	server := NewServer(t, released, archived)

	releases := string(body(t, server.URL+"releases/"))
	archives := string(body(t, server.URL+"releases/archives/"))

	if !strings.Contains(releases, `href="`+released.File()+`"`) || strings.Contains(releases, archived.File()) {
		t.Errorf("releases/ = %s\nwant a link to %s and none to %s", releases, released.File(), archived.File())
	}

	if !strings.Contains(archives, `href="`+archived.File()+`"`) || strings.Contains(archives, released.File()) {
		t.Errorf("releases/archives/ = %s\nwant a link to %s and none to %s", archives, archived.File(), released.File())
	}
}

func TestNewServer_ListsTheSumOfEachBuildOfReleases(t *testing.T) {
	t.Parallel()

	released := releasedBuild()
	server := NewServer(t, released, archivedBuild())

	got := string(body(t, server.URL+"releases/sha256sum.txt"))
	want := server.SHA256(released) + " *" + released.File() + "\n"

	if got != want {
		t.Errorf("sha256sum.txt = %q, want %q: one line per build of releases/", got, want)
	}
}

func TestNewServer_AnswersNotFoundForAnythingElse(t *testing.T) {
	t.Parallel()

	released := releasedBuild()
	server := NewServer(t, released)
	root := strings.TrimSuffix(server.URL, "~windows/")

	for _, url := range []string{
		server.URL + "releases/php-9.9.9-nts-Win32-vs17-x64.zip",
		server.URL + "releases",
		root + released.Path(),
	} {
		if status, _, _ := get(t, url); status != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", url, status)
		}
	}
}

func TestServer_PanicsOnAPathItDoesNotServe(t *testing.T) {
	t.Parallel()

	server := NewServer(t, releasedBuild())
	missing := archivedBuild()

	tests := []struct {
		name string
		call func()
	}{
		{name: "Fail", call: func() { server.Fail("releases/archive/", ServerError) }},
		{name: "SHA256", call: func() { server.SHA256(missing) }},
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

	released := releasedBuild()

	tests := []struct {
		name string
		path string
	}{
		{name: "zip", path: released.Path()},
		{name: "releases", path: "releases/"},
		{name: "archives", path: "releases/archives/"},
		{name: "checksums", path: "releases/sha256sum.txt"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := NewServer(t, released)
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
