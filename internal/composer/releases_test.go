package composer

import (
	"errors"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/download"
)

// validEntry is the entry of the stable array of the one release that a
// broken list still holds.
const validEntry = `{"path":"/download/2.2.34/composer.phar","version":"2.2.34"}`

// sumOfEveryDigit is a SHA-256 sum with every hexadecimal digit, in both
// cases.
const sumOfEveryDigit = "0123456789abcdef0123456789ABCDEF0123456789abcdef0123456789abcdef"

// listWithBrokenEntries returns a release list whose stable array holds one
// valid entry, 2.2.34, after entries that each break a rule. Each broken one
// has a version above the valid one, so an entry that got through would win.
func listWithBrokenEntries() string {
	entries := []string{
		`{"version":"3.0.0"}`,
		`{"version":"3.1.0","path":""}`,
		`{"version":"3.2.0","path":"download/3.2.0/composer.phar"}`,
		`{"version":"3.3.0-RC1","path":"/download/3.3.0-RC1/composer.phar"}`,
		`{"version":"v3.4.0","path":"/download/v3.4.0/composer.phar"}`,
		`{"version":"3.5","path":"/download/3.5/composer.phar"}`,
		`{"version":"3.6.0.1","path":"/download/3.6.0.1/composer.phar"}`,
		`{"version":"3f1c2a9b7d4e5f60718293a4b5c6d7e8f9012345","path":"/composer.phar"}`,
		`{"version":99999999999999999999.0,"path":"/big.phar"}`,
		`{"version":"99999999999999999999.0.0","path":"/overflow.phar"}`,
		`{"path":"/download/3.7.0/composer.phar"}`,
		`"3.8.0"`,
		`7`,
		`null`,
		validEntry,
	}

	return `{"stable":[` + strings.Join(entries, ",") + `]}`
}

// brokenList is a release list that serves no release.
type brokenList struct {
	name string
	body string
}

// brokenLists returns the release lists that serve no release.
func brokenLists() []brokenList {
	return []brokenList{
		{name: "no_stable", body: `{"preview":[` + validEntry + `]}`},
		{name: "empty_stable", body: `{"stable":[]}`},
		{name: "null_stable", body: `{"stable":null}`},
		{name: "stable_is_an_object", body: `{"stable":` + validEntry + `}`},
		{name: "only_invalid_entries", body: `{"stable":[{"version":"2.12.0-RC1","path":"/x"},{"version":"2.11.4"}]}`},
		{name: "top_level_array", body: `[` + validEntry + `]`},
		{name: "not_json", body: "<html>Not Found</html>"},
		{name: "empty_body", body: ""},
		{name: "cut_json", body: `{"stable":[` + validEntry},
	}
}

// sumText is the text of a .sha256sum file.
type sumText struct {
	name string
	body string
}

// sumTexts returns the texts whose first field is sumOfEveryDigit.
func sumTexts() []sumText {
	return []sumText{
		{name: "as_getcomposer_org_writes_it", body: sumOfEveryDigit + "  composer.phar\n"},
		{name: "no_name", body: sumOfEveryDigit},
		{name: "tabs_and_blank_lines", body: "\n\t" + sumOfEveryDigit + "\tcomposer.phar\r\n\r\n"},
		{name: "more_lines", body: sumOfEveryDigit + "  composer.phar\nanything else\n"},
	}
}

// noSumTexts returns the texts whose first field is no SHA-256 sum.
func noSumTexts() []sumText {
	return []sumText{
		{name: "empty", body: ""},
		{name: "blank", body: " \n\t\n"},
		{name: "short", body: strings.Repeat("a", 63) + "  composer.phar\n"},
		{name: "long", body: strings.Repeat("a", 65) + "  composer.phar\n"},
		{name: "not_hexadecimal", body: strings.Repeat("g", 64) + "  composer.phar\n"},
		{name: "sum_after_the_name", body: "composer.phar " + strings.Repeat("a", 64) + "\n"},
		{name: "html_page", body: "<html>Not Found</html>"},
	}
}

func TestLatest_TakesTheHighestStableVersionWhateverItsPlace(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		releases []composertest.Release
		want     string
	}{
		{
			name:     "highest_in_the_middle",
			releases: []composertest.Release{{Version: "2.9.1"}, {Version: "2.11.4"}, {Version: "2.10.12"}},
			want:     "2.11.4",
		},
		{
			name:     "lts_line_first",
			releases: []composertest.Release{{Version: "2.2.34", Path: "/lts/composer.phar"}, {Version: "2.11.4"}},
			want:     "2.11.4",
		},
		{
			name:     "numbers_not_text",
			releases: []composertest.Release{{Version: "2.9.10"}, {Version: "2.10.2"}, {Version: "2.10.10"}, {Version: "2.10.9"}},
			want:     "2.10.10",
		},
		{
			name:     "one_release",
			releases: []composertest.Release{{Version: "2.2.34"}},
			want:     "2.2.34",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, tc.releases...)

			got, err := newService(newHome(t), server.URL).latest(t.Context())
			if err != nil {
				t.Fatalf("latest() error = %v, want none", err)
			}

			if got.version.String() != tc.want {
				t.Errorf("latest().version = %s, want %s", got.version, tc.want)
			}
		})
	}
}

func TestLatest_KeepsThePathOfTheRelease(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t,
		composertest.Release{Version: "2.2.34", Path: "/lts/composer.phar"},
		composertest.Release{Version: "2.11.4", Path: "/files/2.11.4/composer.phar"},
	)

	got, err := newService(newHome(t), server.URL).latest(t.Context())
	if err != nil {
		t.Fatalf("latest() error = %v, want none", err)
	}

	if got.path != "/files/2.11.4/composer.phar" {
		t.Errorf("latest().path = %q, want %q", got.path, "/files/2.11.4/composer.phar")
	}
}

func TestLatest_LeavesOutTheOtherArraysOfTheList(t *testing.T) {
	t.Parallel()

	// The fake server lists 99.0.0 in preview and a commit in snapshot.
	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})

	got, err := newService(newHome(t), server.URL).latest(t.Context())
	if err != nil {
		t.Fatalf("latest() error = %v, want none", err)
	}

	if got.version.String() != "2.11.4" {
		t.Errorf("latest().version = %s, want 2.11.4, the highest of stable", got.version)
	}
}

func TestLatest_LeavesOutTheEntriesThatBreakTheRules(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.2.34"})
	server.Serve("/versions", listWithBrokenEntries())

	got, err := newService(newHome(t), server.URL).latest(t.Context())
	if err != nil {
		t.Fatalf("latest() error = %v, want none", err)
	}

	want := release{version: versionOf(t, "2.2.34"), path: "/download/2.2.34/composer.phar"}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(release{}, version{})); diff != "" {
		t.Errorf("latest() (-want +got):\n%s", diff)
	}
}

func TestLatest_RejectsAListThatBreaksTheRules(t *testing.T) {
	t.Parallel()

	for _, tc := range brokenLists() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, composertest.Release{Version: "2.2.34"})
			server.Serve("/versions", tc.body)

			_, err := newService(newHome(t), server.URL).latest(t.Context())

			invalid, ok := errors.AsType[*releasesError](err)
			if !ok {
				t.Fatalf("latest() error = %v, want a *releasesError", err)
			}

			if want := server.URL + "/versions"; invalid.url != want {
				t.Errorf("the error names %q, want the URL of the list, %q", invalid.url, want)
			}
		})
	}
}

func TestLatest_ReportsADownloadThatFailed(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, composertest.Release{Version: "2.11.4"})
	server.Fail("/versions", composertest.ServerError)

	_, err := newService(newHome(t), server.URL).latest(t.Context())

	failed, ok := errors.AsType[*downloadError](err)
	if !ok {
		t.Fatalf("latest() error = %v, want a *downloadError", err)
	}

	if want := server.URL + "/versions"; failed.url != want {
		t.Errorf("the error names %q, want the URL of the list, %q", failed.url, want)
	}

	if status, ok := errors.AsType[*download.StatusError](err); !ok || status.Code != http.StatusInternalServerError {
		t.Errorf("latest() error = %v, want the 500 of the server inside", err)
	}
}

func TestChecksum_ReadsTheFirstFieldOfTheFile(t *testing.T) {
	t.Parallel()

	for _, tc := range sumTexts() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			release := composertest.Release{Version: "2.11.4"}
			server := composertest.NewServer(t, release)
			server.Serve(release.URLPath()+".sha256sum", tc.body)

			got, err := newService(newHome(t), server.URL).checksum(t.Context(), toRelease(t, release))
			if err != nil {
				t.Fatalf("checksum() error = %v, want none", err)
			}

			if want := strings.ToLower(sumOfEveryDigit); got != want {
				t.Errorf("checksum() = %q, want %q, in lowercase", got, want)
			}
		})
	}
}

func TestChecksum_RejectsATextWhoseFirstFieldIsNoSum(t *testing.T) {
	t.Parallel()

	for _, tc := range noSumTexts() {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			release := composertest.Release{Version: "2.11.4"}
			server := composertest.NewServer(t, release)
			server.Serve(release.URLPath()+".sha256sum", tc.body)

			_, err := newService(newHome(t), server.URL).checksum(t.Context(), toRelease(t, release))

			invalid, ok := errors.AsType[*releasesError](err)
			if !ok {
				t.Fatalf("checksum() error = %v, want a *releasesError", err)
			}

			if want := server.URL + release.URLPath() + ".sha256sum"; invalid.url != want {
				t.Errorf("the error names %q, want the URL of the checksum, %q", invalid.url, want)
			}
		})
	}
}

func TestChecksum_ReportsADownloadThatFailed(t *testing.T) {
	t.Parallel()

	release := composertest.Release{Version: "2.11.4"}
	server := composertest.NewServer(t, release)
	server.Fail(release.URLPath()+".sha256sum", composertest.ServerError)

	_, err := newService(newHome(t), server.URL).checksum(t.Context(), toRelease(t, release))

	failed, ok := errors.AsType[*downloadError](err)
	if !ok {
		t.Fatalf("checksum() error = %v, want a *downloadError", err)
	}

	if want := server.URL + release.URLPath() + ".sha256sum"; failed.url != want {
		t.Errorf("the error names %q, want the URL of the checksum, %q", failed.url, want)
	}
}

func FuzzParseReleases(f *testing.F) {
	f.Add(`{"stable":[` + validEntry + `]}`)
	f.Add(`{"stable":[{"version":"2.9.10","path":"/a"},{"version":"2.10.2","path":"/b"}],"preview":[` + validEntry + `]}`)
	f.Add(listWithBrokenEntries())

	for _, list := range brokenLists() {
		f.Add(list.body)
	}

	f.Fuzz(func(t *testing.T, text string) {
		found, err := parseReleases(text)
		if err != nil {
			if len(found) != 0 {
				t.Errorf("parseReleases(%q) = %v with the error %v, want no release with an error", text, found, err)
			}

			return
		}

		if len(found) == 0 {
			t.Errorf("parseReleases(%q) accepted a list with no release", text)
		}

		for _, r := range found {
			if r.version.suffix != "" || !strings.HasPrefix(r.path, "/") {
				t.Errorf("parseReleases(%q) returned %s with the path %q, want no suffix and a path that starts with /",
					text, r.version, r.path)
			}
		}
	})
}

func FuzzParseSum(f *testing.F) {
	for _, text := range slices.Concat(sumTexts(), noSumTexts()) {
		f.Add(text.body)
	}

	lowercaseSum := regexp.MustCompile(`^[0-9a-f]{64}$`)

	f.Fuzz(func(t *testing.T, text string) {
		sum, ok := parseSum(text)
		if ok && !lowercaseSum.MatchString(sum) {
			t.Errorf("parseSum(%q) = %q, want 64 hexadecimal digits in lowercase", text, sum)
		}

		if !ok && sum != "" {
			t.Errorf("parseSum(%q) = %q with no sum, want nothing", text, sum)
		}
	})
}

// toRelease returns the release that Service reads from the entry of the
// fake release r.
func toRelease(t *testing.T, r composertest.Release) release {
	t.Helper()

	return release{version: versionOf(t, r.Version), path: r.URLPath()}
}
