package phpbuild

import (
	"errors"
	"net/url"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// mustBase returns testBase parsed.
func mustBase(tb testing.TB) *url.URL {
	tb.Helper()

	base, err := parseBase(testBase)
	if err != nil {
		tb.Fatal(err)
	}

	return base
}

func TestFetch_ReadsReleasesJSONWhenAListingFails(t *testing.T) {
	t.Parallel()

	for _, failing := range []string{"releases/", "releases/archives/", "releases/sha256sum.txt"} {
		t.Run(failing, func(t *testing.T) {
			t.Parallel()

			current := phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17", Files: map[string][]byte{"php.exe": []byte("8.5")}}
			next := phpbuildtest.Build{Version: "8.6.0", Compiler: "vs18", Files: map[string][]byte{"php.exe": []byte("8.6")}}
			retired := phpbuildtest.Build{Version: "7.3.33", Compiler: "vc15", Archived: true}
			server := phpbuildtest.NewServer(t, current, next, retired)
			src := Sources{Downloads: server.URL, ReleasesJSON: server.ReleasesJSONURL()}

			healthy, err := Fetch(t.Context(), fastClient(), src)
			if err != nil {
				t.Fatalf("Fetch() error = %v", err)
			}

			server.Fail(failing, phpbuildtest.Unavailable)

			index, err := Fetch(t.Context(), fastClient(), src)
			if err != nil {
				t.Fatalf("Fetch() with %s down error = %v", failing, err)
			}

			// releases.json names only the minor versions of releases/: the
			// retired one is missing, and the others are what the listings give.
			want := healthy.Latest()[1:]
			if diff := cmp.Diff(want, index.Latest()); diff != "" {
				t.Errorf("Fetch() with %s down (-listings +releases.json):\n%s", failing, diff)
			}
		})
	}
}

func TestFetch_AChecksumFileItCannotParseNeverFallsBack(t *testing.T) {
	t.Parallel()

	client := &fixtureClient{texts: map[string]string{
		testBase + "releases/":              "",
		testBase + "releases/archives/":     "",
		testBase + "releases/sha256sum.txt": "not a checksum line",
		"https://index.test/releases.json":  "{}",
	}}

	if _, err := Fetch(t.Context(), client, Sources{Downloads: testBase, ReleasesJSON: "https://index.test/releases.json"}); err == nil {
		t.Fatal("Fetch() error = nil, want the error of sha256sum.txt")
	}

	for _, asked := range client.asked {
		if strings.Contains(asked, "index.test") {
			t.Errorf("Fetch() asked for %s, want no fallback after a checksum file it cannot parse", asked)
		}
	}
}

func TestFetch_BothIndexesDownNamesBoth(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t, phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17"})
	server.Fail("releases/", phpbuildtest.Unavailable)
	server.Fail("releases/releases.json", phpbuildtest.Unavailable)

	_, err := Fetch(t.Context(), fastClient(), Sources{Downloads: server.URL, ReleasesJSON: server.ReleasesJSONURL()})

	if err == nil || !strings.Contains(err.Error(), server.URL+"releases/:") || !strings.Contains(err.Error(), server.ReleasesJSONURL()+":") {
		t.Errorf("Fetch() error = %v, want it to name releases/ and releases.json", err)
	}

	if _, ok := errors.AsType[*download.StatusError](err); !ok {
		t.Errorf("Fetch() error = %v, want a *download.StatusError inside", err)
	}
}

func TestParseReleasesJSON_RefusesWhatItCannotTrust(t *testing.T) {
	t.Parallel()

	const zip = "php-8.5.13-nts-Win32-vs17-x64.zip"

	tests := []struct {
		name string
		text string
	}{
		{name: "not JSON", text: "<html>"},
		{name: "a zip of another minor version", text: `{"8.5":{"nts-vs17-x64":{"zip":{"path":"php-8.4.28-nts-Win32-vs17-x64.zip","sha256":"` + sum8513 + `"}}}}`},
		{name: "a sum of 63 digits", text: `{"8.5":{"nts-vs17-x64":{"zip":{"path":"` + zip + `","sha256":"` + sum8513[1:] + `"}}}}`},
		{name: "a thread-safe zip under an NTS key", text: `{"8.5":{"nts-vs17-x64":{"zip":{"path":"php-8.5.13-Win32-vs17-x64.zip","sha256":"` + sum8513 + `"}}}}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := parseReleasesJSON(tc.text, mustBase(t))
			if err == nil {
				t.Errorf("parseReleasesJSON(%s) error = nil, want an error", tc.text)
			}

			if tc.name != "not JSON" && (err == nil || !strings.Contains(err.Error(), "PHP 8.5")) {
				t.Errorf("parseReleasesJSON() error = %v, want it to name PHP 8.5", err)
			}
		})
	}
}

func TestParseReleasesJSON_KeepsTheHigherCompilerAndSkipsWhatIsNotNTSx64(t *testing.T) {
	t.Parallel()

	text := `{
		"comment": {"note": "not a minor version"},
		"8.4": {"version": "8.4.28", "ts-vs17-x64": {"zip": {"path": "php-8.4.28-Win32-vs17-x64.zip", "sha256": "x"}}},
		"8.5": {
			"version": "8.5.13",
			"nts-vs16-x64": {"zip": {"path": "php-8.5.13-nts-Win32-vs16-x64.zip", "sha256": "` + strings.Repeat("1", 64) + `"}},
			"nts-vs17-x64": {"zip": {"path": "php-8.5.13-nts-Win32-vs17-x64.zip", "sha256": "` + strings.ToUpper(sum8513) + `"}},
			"nts-vs17-x86": {"zip": {"path": "php-8.5.13-nts-Win32-vs17-x86.zip", "sha256": "y"}}
		}
	}`

	index, err := parseReleasesJSON(text, mustBase(t))
	if err != nil {
		t.Fatalf("parseReleasesJSON() error = %v", err)
	}

	if diff := cmp.Diff([]Build{build(t, "releases/", "8.5.13", "vs17", sum8513)}, index.Latest()); diff != "" {
		t.Errorf("parseReleasesJSON().Latest() (-want +got):\n%s", diff)
	}
}

func FuzzParseReleasesJSON(f *testing.F) {
	const zip = "php-8.5.13-nts-Win32-vs17-x64.zip"

	base := mustBase(f)

	f.Add(`{"8.5":{"nts-vs17-x64":{"zip":{"path":"` + zip + `","sha256":"` + sum8513 + `"}}}}`)
	f.Add(`{"8.5":{"nts-vs16-x64":{"zip":{"path":"php-8.5.13-nts-Win32-vs16-x64.zip","sha256":"` + strings.Repeat("1", 64) + `"}},"nts-vs17-x64":{"zip":{"path":"` + zip + `","sha256":"` + strings.ToUpper(sum8513) + `"}}}}`)
	f.Add(`{"comment":{"note":"not a minor version"},"8.4":{"ts-vs17-x64":{"zip":{"path":"php-8.4.28-Win32-vs17-x64.zip","sha256":"x"}}}}`)
	f.Add(`{"8.5":{"nts-vs17-x64":{"zip":{"path":"php-8.4.28-nts-Win32-vs17-x64.zip","sha256":"` + sum8513 + `"}}}}`)
	f.Add(`{"8.5":{"nts-vs17-x64":{"zip":{"path":"` + zip + `","sha256":"` + sum8513[1:] + `"}}}}`)
	f.Add(`{"8.5":{"NTS-VS17-X64":{"zip":{"path":"` + zip + `","sha256":"` + sum8513 + `"}}}}`)
	f.Add(`{"8.5":null}`)
	f.Add("<html>")

	f.Fuzz(func(t *testing.T, text string) {
		index, err := parseReleasesJSON(text, base)
		if err != nil {
			return
		}

		assertWellFormedBuilds(t, index)
		assertEverySum(t, index)
	})
}
