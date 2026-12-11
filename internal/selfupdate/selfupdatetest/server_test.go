package selfupdatetest

import (
	"io"
	"net/http"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// get sends a GET of url, which follows redirects, and returns its status
// and its body.
func get(t *testing.T, url string) (int, []byte) {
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
	if err != nil {
		t.Fatalf("read the body of %s: %v", url, err)
	}

	return resp.StatusCode, body
}

func fakeRelease() Release {
	return Release{Version: "v0.1.1", Zips: map[string][]byte{"arm64": []byte("the arm64 zip"), "amd64": []byte("the amd64 zip")}}
}

func TestRelease_NamesItsFilesAsGoReleaserDoes(t *testing.T) {
	t.Parallel()

	release := fakeRelease()

	if got, want := release.ZipName("amd64"), "phpv_0.1.1_windows_amd64.zip"; got != want {
		t.Errorf("ZipName(%q) = %q, want %q", "amd64", got, want)
	}

	if got, want := release.ZipPath("arm64"), "/download/v0.1.1/phpv_0.1.1_windows_arm64.zip"; got != want {
		t.Errorf("ZipPath(%q) = %q, want %q", "arm64", got, want)
	}

	if got, want := release.ChecksumsPath(), "/download/v0.1.1/checksums.txt"; got != want {
		t.Errorf("ChecksumsPath() = %q, want %q", got, want)
	}

	want := Sum([]byte("the amd64 zip")) + "  phpv_0.1.1_windows_amd64.zip\n" + Sum([]byte("the arm64 zip")) + "  phpv_0.1.1_windows_arm64.zip\n"
	if got := release.Checksums(); got != want {
		t.Errorf("Checksums() = %q, want %q", got, want)
	}
}

func TestSum_IsTheSHA256InLowercaseHexadecimal(t *testing.T) {
	t.Parallel()

	const want = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

	if got := Sum([]byte("abc")); got != want {
		t.Errorf("Sum(%q) = %q, want %q", "abc", got, want)
	}
}

func TestServer_AnswersTheLatestChecksumsWithARedirectToTheTag(t *testing.T) {
	t.Parallel()

	release := fakeRelease()
	server := NewServer(t, release)

	status, body := get(t, server.URL+LatestChecksumsPath)
	if status != http.StatusOK || string(body) != release.Checksums() {
		t.Errorf("GET %s = %d, %q, want 200 and %q", LatestChecksumsPath, status, body, release.Checksums())
	}

	want := []string{LatestChecksumsPath, release.ChecksumsPath()}
	if diff := cmp.Diff(want, server.Requests()); diff != "" {
		t.Errorf("requests of the server (-want +got):\n%s", diff)
	}
}

func TestServer_ServesTheZipOfEachArchitecture(t *testing.T) {
	t.Parallel()

	release := fakeRelease()
	server := NewServer(t, release)

	for arch, zip := range release.Zips {
		if status, body := get(t, server.URL+release.ZipPath(arch)); status != http.StatusOK || string(body) != string(zip) {
			t.Errorf("GET %s = %d, %q, want 200 and %q", release.ZipPath(arch), status, body, zip)
		}
	}

	if status, _ := get(t, server.URL+release.ZipPath("386")); status != http.StatusNotFound {
		t.Errorf("GET the zip of an architecture the release lacks = %d, want 404", status)
	}

	if got := server.Requests(); len(got) != 3 || got[2] != release.ZipPath("386") {
		t.Errorf("requests of the server = %v, want three, the 404 of the missing zip last", got)
	}
}

func TestServer_FailsAsAskedAndOnlyForThatPath(t *testing.T) {
	t.Parallel()

	release := fakeRelease()
	server := NewServer(t, release)
	server.Fail(release.ZipPath("amd64"), ServerError)
	server.Fail(release.ZipPath("arm64"), WrongChecksum)
	server.Fail(LatestChecksumsPath, ServerError)

	if status, _ := get(t, server.URL+release.ZipPath("amd64")); status != http.StatusInternalServerError {
		t.Errorf("GET a path that fails = %d, want 500", status)
	}

	if status, _ := get(t, server.URL+LatestChecksumsPath); status != http.StatusInternalServerError {
		t.Errorf("GET the latest checksums that fail = %d, want 500", status)
	}

	status, body := get(t, server.URL+release.ZipPath("arm64"))
	if status != http.StatusOK || len(body) != len("the arm64 zip") || string(body) == "the arm64 zip" {
		t.Errorf("GET a zip with a wrong checksum = %d, %q, want 200 and other bytes of the same size", status, body)
	}

	if status, body := get(t, server.URL+release.ChecksumsPath()); status != http.StatusOK || string(body) != release.Checksums() {
		t.Errorf("GET the checksums of the tag = %d, %q, want them untouched", status, body)
	}
}

func TestServer_ServesWhatATestPutsInPlaceOfAFile(t *testing.T) {
	t.Parallel()

	release := fakeRelease()
	server := NewServer(t, release)
	server.Serve(release.ChecksumsPath(), "not a sum\n")

	if status, body := get(t, server.URL+LatestChecksumsPath); status != http.StatusOK || string(body) != "not a sum\n" {
		t.Errorf("GET the latest checksums after Serve = %d, %q, want 200 and the new body", status, body)
	}
}

func TestServer_RefusesAPathItDoesNotServe(t *testing.T) {
	t.Parallel()

	server := NewServer(t, fakeRelease())

	for name, call := range map[string]func(){
		"Fail":  func() { server.Fail("/typo", ServerError) },
		"Serve": func() { server.Serve("/typo", "body") },
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("%s of a path the server lacks did not panic", name)
				}
			}()

			call()
		}()
	}
}
