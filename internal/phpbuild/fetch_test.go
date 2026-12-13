package phpbuild

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// fixtureClient answers each URL with a text, and records what it was
// asked for.
type fixtureClient struct {
	texts map[string]string
	asked []string
}

func (c *fixtureClient) Text(_ context.Context, address string) (string, error) {
	c.asked = append(c.asked, address)

	text, found := c.texts[address]
	if !found {
		return "", errors.New("no fixture for " + address)
	}

	return text, nil
}

// fastClient returns a download client whose backoff counts milliseconds.
func fastClient() *download.Client {
	return download.New(download.Options{
		HeaderTimeout:  5 * time.Second,
		SilenceTimeout: 5 * time.Second,
		Backoff:        time.Millisecond,
	})
}

func TestFetch_ParsesTheThreeFilesUnderTheBase(t *testing.T) {
	t.Parallel()

	client := &fixtureClient{texts: map[string]string{
		testBase + "releases/":              readFixture(t, "releases.html"),
		testBase + "releases/archives/":     readFixture(t, "archives.html"),
		testBase + "releases/sha256sum.txt": readFixture(t, "sha256sum.txt"),
	}}

	index, err := Fetch(t.Context(), client, Sources{Downloads: testBase})
	if err != nil {
		t.Fatalf("Fetch(%s) error = %v", testBase, err)
	}

	if diff := cmp.Diff(parseFixtures(t).Latest(), index.Latest()); diff != "" {
		t.Errorf("Fetch(%s).Latest() (-want +got):\n%s", testBase, diff)
	}

	want := []string{testBase + "releases/", testBase + "releases/archives/", testBase + "releases/sha256sum.txt"}
	if diff := cmp.Diff(want, client.asked); diff != "" {
		t.Errorf("Fetch(%s) asked for (-want +got):\n%s", testBase, diff)
	}
}

func TestFetch_StopsAtTheFirstFileItCannotRead(t *testing.T) {
	t.Parallel()

	client := &fixtureClient{texts: map[string]string{testBase + "releases/": ""}}

	if _, err := Fetch(t.Context(), client, Sources{Downloads: testBase}); err == nil {
		t.Fatalf("Fetch(%s) error = nil, want the error of releases/archives/", testBase)
	}

	if want := []string{testBase + "releases/", testBase + "releases/archives/"}; !cmp.Equal(want, client.asked) {
		t.Errorf("Fetch(%s) asked for %q, want %q", testBase, client.asked, want)
	}
}

func TestFetch_RejectsABaseBeforeAskingForAnything(t *testing.T) {
	t.Parallel()

	for _, base := range []string{"downloads.php.net/~windows/", "https:/~windows/", "http://[::1"} {
		client := &fixtureClient{}

		if _, err := Fetch(t.Context(), client, Sources{Downloads: base}); err == nil {
			t.Errorf("Fetch(%q) error = nil, want an error for a base that is no absolute URL", base)
		}

		if len(client.asked) != 0 {
			t.Errorf("Fetch(%q) asked for %q, want nothing", base, client.asked)
		}
	}
}

func TestFetch_JoinsABaseWithoutItsFinalSlash(t *testing.T) {
	t.Parallel()

	client := &fixtureClient{texts: map[string]string{
		testBase + "releases/":              "",
		testBase + "releases/archives/":     "",
		testBase + "releases/sha256sum.txt": "",
	}}

	if _, err := Fetch(t.Context(), client, Sources{Downloads: strings.TrimSuffix(testBase, "/")}); err != nil {
		t.Errorf("Fetch(%s without its final slash) error = %v, asked for %q", testBase, err, client.asked)
	}
}

func TestFetch_ReadsTheBuildsTheServerPublishes(t *testing.T) {
	t.Parallel()

	current := phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17", Files: map[string][]byte{"php.exe": []byte("8.5")}}
	next := phpbuildtest.Build{Version: "8.6.0", Compiler: "vs18", Files: map[string][]byte{"php.exe": []byte("8.6")}}
	older := phpbuildtest.Build{Version: "8.5.12", Compiler: "vs17", Archived: true}
	retired := phpbuildtest.Build{Version: "8.4.27", Compiler: "vs17", Archived: true}
	server := phpbuildtest.NewServer(t, current, next, older, retired)

	index, err := Fetch(t.Context(), fastClient(), Sources{Downloads: server.URL})
	if err != nil {
		t.Fatalf("Fetch(%s) error = %v", server.URL, err)
	}

	served := func(b phpbuildtest.Build, sum string) Build {
		build := Build{Version: mustVersion(t, b.Version), Compiler: b.Compiler, File: b.File(), URL: server.URL + b.Path(), SHA256: sum}
		if !b.Archived {
			build.ArchiveURL = server.URL + "releases/archives/" + b.File()
		}

		return build
	}

	want := []Build{served(retired, ""), served(current, server.SHA256(current)), served(next, server.SHA256(next))}
	if diff := cmp.Diff(want, index.Latest()); diff != "" {
		t.Errorf("Fetch(%s).Latest() (-want +got):\n%s", server.URL, diff)
	}
}

func TestFetch_FailsWithTheURLOfAFileThatFails(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
	}{
		{name: "releases", path: "releases/"},
		{name: "archives", path: "releases/archives/"},
		{name: "checksums", path: "releases/sha256sum.txt"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := phpbuildtest.NewServer(t, phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17"})
			server.Fail(tc.path, phpbuildtest.ServerError)

			_, err := Fetch(t.Context(), fastClient(), Sources{Downloads: server.URL})

			statusErr, ok := errors.AsType[*download.StatusError](err)
			if want := (download.StatusError{URL: server.URL + tc.path, Code: 500}); !ok || *statusErr != want {
				t.Errorf("Fetch(%s) with a 500 on %s error = %v, want a *download.StatusError %+v", server.URL, tc.path, err, want)
			}
		})
	}
}

func TestFetch_BuildsDownloadWithTheirChecksum(t *testing.T) {
	t.Parallel()

	current := phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17", Files: map[string][]byte{"php.exe": []byte("8.5")}}
	server := phpbuildtest.NewServer(t, current)
	client := fastClient()

	index, err := Fetch(t.Context(), client, Sources{Downloads: server.URL})
	if err != nil {
		t.Fatalf("Fetch(%s) error = %v", server.URL, err)
	}

	build, err := index.Find("8.5")
	if err != nil {
		t.Fatalf("Find(8.5) error = %v", err)
	}

	dir := t.TempDir()

	if err := client.File(t.Context(), build.URL, filepath.Join(dir, "good.zip"), build.SHA256); err != nil {
		t.Errorf("File(%s) error = %v, want the zip to match its checksum", build.URL, err)
	}

	server.Fail(current.Path(), phpbuildtest.WrongChecksum)

	err = client.File(t.Context(), build.URL, filepath.Join(dir, "tampered.zip"), build.SHA256)
	if _, ok := errors.AsType[*download.ChecksumError](err); !ok {
		t.Errorf("File(%s) of a tampered zip error = %v, want a *download.ChecksumError", build.URL, err)
	}
}
