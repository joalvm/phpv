package versions

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/platform"
)

// productVersionFile is the file beside the php.exe of a test that holds
// the product version a real php.exe has in its version resource. The
// php.exe of a fake build is the fake PHP, the same for every patch, so
// its patch cannot live inside it.
const productVersionFile = "product-version.txt"

// testBusyWait is how long a test gives a file or a folder that a program
// holds: milliseconds, where production waits 2 seconds.
const testBusyWait = 50 * time.Millisecond

// newFolder returns a phpv folder whose path has a space and non-ASCII
// letters, with a version folder for each minor version of patches,
// whose php.exe has that patch. An empty patch leaves the folder without
// php.exe. The php.exe is a link to the fake PHP, never a text file that
// Windows cannot start: a phpv update runs the active one.
func newFolder(t *testing.T, patches map[string]string) home.Home {
	t.Helper()

	root := filepath.Join(t.TempDir(), "phpv ñandú")
	h := home.New(root, home.Options{LockWait: 20 * time.Millisecond, BusyWait: testBusyWait})

	for minor, patch := range patches {
		dir := filepath.Join(h.VersionsDir(), minor)
		if err := os.MkdirAll(dir, 0o750); err != nil {
			t.Fatalf("create %s: %v", dir, err)
		}

		if patch != "" {
			if err := os.Link(phpexectest.Build(t), filepath.Join(dir, "php.exe")); err != nil {
				t.Fatalf("link the fake PHP as the php.exe of %s: %v", minor, err)
			}

			writeFile(t, filepath.Join(dir, productVersionFile), patch)
		}
	}

	return h
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()

	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

// readPatch reads the patch of the php.exe at path from the product
// version file beside it. Without that file, it fails, as
// platform.ReadProductVersion does for a php.exe without a version
// resource.
func readPatch(path string) (string, error) {
	data, err := os.ReadFile(filepath.Join(filepath.Dir(path), productVersionFile))
	if err != nil {
		return "", err
	}

	return string(data), nil
}

// activate points current at the folder of minor, as phpv use does.
func activate(t *testing.T, h home.Home, minor string) {
	t.Helper()

	if err := platform.SetJunction(h.CurrentPath(), filepath.Join(h.VersionsDir(), minor)); err != nil {
		t.Fatalf("activate %s: %v", minor, err)
	}
}

// brokenCurrent is a way current can point at no installed version.
type brokenCurrent struct {
	name string

	// apply breaks current in h, where 8.3 is installed.
	apply func(t *testing.T, h home.Home)
}

func brokenCurrents() []brokenCurrent {
	return []brokenCurrent{
		{name: "real_folder", apply: func(t *testing.T, h home.Home) {
			t.Helper()

			if err := os.MkdirAll(h.CurrentPath(), 0o750); err != nil {
				t.Fatal(err)
			}

			writeFile(t, filepath.Join(h.CurrentPath(), "php.ini"), "; of the user\n")
		}},
		{name: "outside_versions", apply: func(t *testing.T, h home.Home) {
			t.Helper()

			if err := platform.SetJunction(h.CurrentPath(), t.TempDir()); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "removed_version", apply: func(t *testing.T, h home.Home) {
			t.Helper()
			activate(t, h, "8.3")

			if err := os.RemoveAll(filepath.Join(h.VersionsDir(), "8.3")); err != nil {
				t.Fatal(err)
			}
		}},
	}
}

func TestList_SortsAsNumbersAndMarksTheActiveVersion(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"10.0": "10.0.1", "8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.5")

	got, err := New(h, Options{ProductVersion: readPatch}).list()
	if err != nil {
		t.Fatalf("list() error = %v", err)
	}

	want := []installedVersion{
		{Minor: "8.4", Patch: "8.4.16"},
		{Minor: "8.5", Patch: "8.5.13", Active: true},
		{Minor: "10.0", Patch: "10.0.1"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("list() (-want +got):\n%s", diff)
	}
}

func TestList_NoVersionIsAnEmptyListThatJSONPrintsAsAnArray(t *testing.T) {
	t.Parallel()

	got, err := New(newFolder(t, nil), Options{ProductVersion: readPatch}).list()
	if err != nil || got == nil || len(got) != 0 {
		t.Errorf("list() of an empty folder = %#v, %v, want an empty, non-nil list", got, err)
	}
}

func TestList_APatchThatCannotBeReadIsEmpty(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.5": ""})

	got, err := New(h, Options{ProductVersion: readPatch}).list()
	if diff := cmp.Diff([]installedVersion{{Minor: "8.5"}}, got); err != nil || diff != "" {
		t.Errorf("list() of a version without php.exe error = %v, (-want +got):\n%s", err, diff)
	}
}

func TestList_MarksNoVersionWhenCurrentPointsAtNone(t *testing.T) {
	t.Parallel()

	for _, tc := range brokenCurrents() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, map[string]string{"8.3": "8.3.28", "8.5": "8.5.13"})
			tc.apply(t, h)

			got, err := New(h, Options{ProductVersion: readPatch}).list()
			if err != nil {
				t.Fatalf("list() error = %v", err)
			}

			for _, version := range got {
				if version.Active {
					t.Errorf("list() marks %s active, want no active version", version.Minor)
				}
			}
		})
	}
}

func TestCurrent_ReturnsTheActiveVersionAndItsPatch(t *testing.T) {
	t.Parallel()

	h := newFolder(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	activate(t, h, "8.4")

	got, err := New(h, Options{ProductVersion: readPatch}).current()
	if want := (installedVersion{Minor: "8.4", Patch: "8.4.16", Active: true}); err != nil || got != want {
		t.Errorf("current() = %+v, %v, want %+v", got, err, want)
	}
}

func TestCurrent_NoActiveVersion(t *testing.T) {
	t.Parallel()

	cases := append(brokenCurrents(), brokenCurrent{name: "no_current", apply: func(*testing.T, home.Home) {}})

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := newFolder(t, map[string]string{"8.3": "8.3.28", "8.5": "8.5.13"})
			tc.apply(t, h)

			got, err := New(h, Options{ProductVersion: readPatch}).current()
			if !errors.Is(err, errNoActiveVersion) {
				t.Errorf("current() = %+v, %v, want an error that matches errNoActiveVersion", got, err)
			}
		})
	}
}

func TestPublished_ListsEachMinorVersionWithTheInstalledPatch(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t,
		phpbuildtest.Build{Version: "7.4.33", Compiler: "vc15", Archived: true},
		phpbuildtest.Build{Version: "8.3.28", Compiler: "vs16"},
		phpbuildtest.Build{Version: "8.4.16", Compiler: "vs17"},
		phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17"},
	)
	h := newFolder(t, map[string]string{"8.3": "", "8.4": "8.4.16", "8.5": "8.5.1"})
	service := New(h, Options{ProductVersion: readPatch, Client: download.New(download.Options{}), Sources: phpbuild.Sources{Downloads: server.URL}})

	got, err := service.published(t.Context())
	if err != nil {
		t.Fatalf("published() error = %v", err)
	}

	unknown := phpbuild.SupportUnknown
	want := []publishedVersion{
		{Minor: "7.4", Patch: "7.4.33", Support: unknown},
		{Minor: "8.3", Patch: "8.3.28", Support: unknown, installed: true},
		{Minor: "8.4", Patch: "8.4.16", InstalledPatch: "8.4.16", Support: unknown, installed: true},
		{Minor: "8.5", Patch: "8.5.13", InstalledPatch: "8.5.1", Support: unknown, installed: true, outdated: true},
	}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(publishedVersion{})); diff != "" {
		t.Errorf("published() (-want +got):\n%s", diff)
	}
}

func TestMarkSupport_GivesEachVersionTheStateThatPHPGivesItsMinorVersion(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t)
	server.SetSupport(t, map[string]string{"8.5": "stable", "8.4": "security", "7.4": "eol", "8.2": "future"})

	service := New(newFolder(t, nil), Options{Client: download.New(download.Options{}), Sources: sourcesOf(server)})

	// 8.3 is not in the document, and 8.2 has a state that phpv does not know.
	versions := []publishedVersion{{Minor: "7.4"}, {Minor: "8.2"}, {Minor: "8.3"}, {Minor: "8.4"}, {Minor: "8.5"}}
	for i := range versions {
		versions[i].Support = phpbuild.SupportUnknown
	}

	if err := service.markSupport(t.Context(), versions); err != nil {
		t.Fatalf("markSupport() error = %v", err)
	}

	got := make([]phpbuild.Support, 0, len(versions))
	for _, version := range versions {
		got = append(got, version.Support)
	}

	want := []phpbuild.Support{
		phpbuild.SupportEOL, phpbuild.SupportUnknown, phpbuild.SupportUnknown, phpbuild.SupportSecurity, phpbuild.SupportSupported,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("markSupport() gave the versions 7.4, 8.2, 8.3, 8.4 and 8.5 (-want +got):\n%s", diff)
	}
}

func TestMarkSupport_AFailedDocumentIsTheErrorAndLeavesEveryVersionUnknown(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t)
	server.SetSupport(t, map[string]string{"8.5": "stable"})
	server.Fail(phpbuildtest.BranchesPath, phpbuildtest.ServerError)

	service := New(newFolder(t, nil), Options{Client: download.New(download.Options{Retries: -1}), Sources: sourcesOf(server)})
	versions := []publishedVersion{{Minor: "8.5", Support: phpbuild.SupportUnknown}}

	err := service.markSupport(t.Context(), versions)
	if err == nil || !strings.Contains(err.Error(), server.BranchesURL()) || versions[0].Support != phpbuild.SupportUnknown {
		t.Errorf("markSupport() of a document that fails = %v, then the support %q, want an error that names %s and the support unknown",
			err, versions[0].Support, server.BranchesURL())
	}
}

func TestMarkSupport_AsksNothingForNoVersion(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t)
	service := New(newFolder(t, nil), Options{Client: download.New(download.Options{}), Sources: sourcesOf(server)})

	if err := service.markSupport(t.Context(), []publishedVersion{}); err != nil || server.Asked(phpbuildtest.BranchesPath) != 0 {
		t.Errorf("markSupport() of no version = %v after %d requests, want no error and no request", err, server.Asked(phpbuildtest.BranchesPath))
	}
}

func TestPublished_AnIndexThatCannotBeReadIsADownloadError(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t, phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17"})
	server.Fail("releases/", phpbuildtest.ServerError)

	client := download.New(download.Options{Retries: -1})
	service := New(newFolder(t, nil), Options{ProductVersion: readPatch, Client: client, Sources: phpbuild.Sources{Downloads: server.URL}})

	got, err := service.published(t.Context())

	failed, ok := errors.AsType[*downloadError](err)
	if !ok || failed.url != server.URL {
		t.Fatalf("published() = %v, %v, want a *downloadError for %s", got, err, server.URL)
	}

	if _, ok := errors.AsType[*download.StatusError](err); !ok {
		t.Errorf("published() error = %v, want it to wrap the *download.StatusError", err)
	}
}

func TestNew_ReadsTheBuildsOfTheReleaseSourcesByDefault(t *testing.T) {
	t.Parallel()

	got := New(newFolder(t, nil), Options{}).sources
	if diff := cmp.Diff(phpbuild.DefaultSources(), got); diff != "" {
		t.Errorf("New with no Sources reads the builds of (-want +got):\n%s", diff)
	}

	only := phpbuild.Sources{Downloads: "https://downloads.test/"}
	if got := New(newFolder(t, nil), Options{Sources: only}).sources; !cmp.Equal(only, got) {
		t.Errorf("New with Sources %+v reads the builds of %+v, want them as given", only, got)
	}
}
