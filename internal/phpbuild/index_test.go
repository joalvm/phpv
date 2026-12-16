package phpbuild

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// testBase is the base URL the tests parse under. Parse fetches nothing,
// so the real one costs nothing.
const testBase = "https://downloads.php.net/~windows/"

// sum8513 is the line of sha256sum.txt for the 8.5.13 build, in the
// fixture as on downloads.php.net.
const sum8513 = "4ae6c72bc0ca4f6b8f3e9b107874bae0135699f3aabe6c26a1f6103d040eea97"

func readFixture(tb testing.TB, name string) string {
	tb.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		tb.Fatalf("read the fixture %s: %v", name, err)
	}

	return string(data)
}

// parseFixtures parses the trimmed copies of the real listings and
// checksums, read from downloads.php.net on 2026-12-09.
func parseFixtures(t *testing.T) Index {
	t.Helper()

	index, err := Parse(readFixture(t, "releases.html"), readFixture(t, "archives.html"), readFixture(t, "sha256sum.txt"), testBase)
	if err != nil {
		t.Fatalf("Parse(the fixtures) error = %v", err)
	}

	return index
}

// build returns the NTS x64 build of version and compiler, as a file of
// folder under testBase, with sum, and its copy in releases/archives/
// when folder is releases/. The file name writes the compiler as
// given, and the build keeps it in lowercase.
func build(t *testing.T, folder, version, compiler, sum string) Build {
	t.Helper()

	file := "php-" + version + "-nts-Win32-" + compiler + "-x64.zip"

	b := Build{Version: mustVersion(t, version), Compiler: strings.ToLower(compiler), File: file, URL: testBase + folder + file, SHA256: sum}
	if folder == "releases/" {
		b.ArchiveURL = testBase + "releases/archives/" + file
	}

	return b
}

func TestParse_RealListingsGiveTheLatestPatchOfEachMinorVersion(t *testing.T) {
	t.Parallel()

	const releases = "releases/"

	want := []Build{
		build(t, "releases/archives/", "7.0.33", "VC14", ""),
		build(t, "releases/archives/", "7.3.33", "VC15", ""),
		build(t, releases, "7.4.33", "vc15", "14ae3250d4447c8ccfc4c45a70d90adfbcd61e728d85f0be56a7ddf8f9c8aace"),
		build(t, releases, "8.0.30", "vs16", "dfb70498ffa2c617f2f655a155564697e3c9cca41709938fd1a5997d1d5b0785"),
		build(t, releases, "8.1.34", "vs16", "9cfe246cb144076c16f5913a3ef88a474c3dd7e60f0f0c8bb95faf68674016cc"),
		build(t, releases, "8.2.36", "vs16", "0b541b7e9db3c55b9324f3f1f30f084a340657d1b57ca4f7a3acaca6b2e8a799"),
		build(t, releases, "8.3.37", "vs16", "38808a798485e1c0938dfcce7e942131415fc6c7834f83a5a85a4c4edb5539d6"),
		build(t, releases, "8.4.28", "vs17", "c1f9280588b7b6ad7b518969022f0b0175f106fab9d0639ad0e4ce7cd47ac1ed"),
		build(t, releases, "8.5.13", "vs17", sum8513),
		build(t, releases, "8.6.0", "vs18", "d4783fffe1f4ab072600daff1622a7a2df936957a787a338c59e3dbd4d846d98"),
	}

	if diff := cmp.Diff(want, parseFixtures(t).Latest()); diff != "" {
		t.Errorf("Parse(the fixtures).Latest() (-want +got):\n%s", diff)
	}
}

func TestParse_PicksTheBuildOfEachPatch(t *testing.T) {
	t.Parallel()

	const (
		vs17 = "php-8.5.13-nts-Win32-vs17-x64.zip"
		vs18 = "php-8.5.13-nts-Win32-vs18-x64.zip"
		line = sum8513 + " *" + vs17 + "\n"
	)

	tests := []struct {
		name     string
		releases string
		archives string
		sums     string
		want     Build
	}{
		{
			name:     "patch_in_both_listings_comes_from_releases",
			releases: vs17, archives: vs17, sums: line,
			want: build(t, "releases/", "8.5.13", "vs17", sum8513),
		},
		{
			name:     "patch_only_in_archives_has_no_checksum",
			archives: vs17, sums: line,
			want: build(t, "releases/archives/", "8.5.13", "vs17", ""),
		},
		{
			name:     "release_without_a_line_waits_for_Checksum_to_refuse_it",
			releases: vs17,
			want:     build(t, "releases/", "8.5.13", "vs17", ""),
		},
		{
			name:     "higher_compiler_listed_last",
			releases: vs17 + " " + vs18,
			want:     build(t, "releases/", "8.5.13", "vs18", ""),
		},
		{
			name:     "higher_compiler_listed_first",
			releases: vs18 + " " + vs17,
			want:     build(t, "releases/", "8.5.13", "vs18", ""),
		},
		{
			name:     "compiler_compared_as_number",
			releases: "php-8.5.13-nts-Win32-vs100-x64.zip php-8.5.13-nts-Win32-vs17-x64.zip",
			want:     build(t, "releases/", "8.5.13", "vs100", ""),
		},
		{
			name:     "uppercase_compiler",
			releases: "php-8.5.13-nts-Win32-VS17-x64.zip",
			want:     build(t, "releases/", "8.5.13", "VS17", ""),
		},
		{
			name:     "mixed_case_compiler",
			archives: "php-7.3.33-nts-Win32-Vc15-x64.zip",
			want:     build(t, "releases/archives/", "7.3.33", "Vc15", ""),
		},
		{
			name:     "oldest_compiler",
			archives: "php-7.0.33-nts-Win32-VC14-x64.zip",
			want:     build(t, "releases/archives/", "7.0.33", "VC14", ""),
		},
		{
			name:     "releases_wins_over_a_higher_compiler_in_archives",
			releases: vs17, archives: vs18,
			want: build(t, "releases/", "8.5.13", "vs17", ""),
		},
		{
			name:     "patch_compared_as_number",
			archives: "php-8.5.9-nts-Win32-vs17-x64.zip php-8.5.13-nts-Win32-vs17-x64.zip php-8.5.10-nts-Win32-vs17-x64.zip",
			want:     build(t, "releases/archives/", "8.5.13", "vs17", ""),
		},
		{
			name:     "newer_patch_of_archives_beats_an_older_release",
			releases: "php-8.5.12-nts-Win32-vs17-x64.zip", archives: vs17,
			want: build(t, "releases/archives/", "8.5.13", "vs17", ""),
		},
		{
			name:     "compiler_never_seen",
			releases: "php-8.5.13-nts-Win32-vs19-x64.zip",
			want:     build(t, "releases/", "8.5.13", "vs19", ""),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			index, err := Parse(tc.releases, tc.archives, tc.sums, testBase)
			if err != nil {
				t.Fatalf("Parse() error = %v", err)
			}

			if diff := cmp.Diff([]Build{tc.want}, index.Latest()); diff != "" {
				t.Errorf("Parse().Latest() (-want +got):\n%s", diff)
			}
		})
	}
}

func TestParse_IgnoresWhatIsNotAnNTSx64Build(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file string
	}{
		{name: "debug_pack", file: "php-debug-pack-8.5.13-nts-Win32-vs17-x64.zip"},
		{name: "developer_pack", file: "php-devel-pack-8.5.13-nts-Win32-vs17-x64.zip"},
		{name: "test_pack", file: "php-test-pack-8.5.13.zip"},
		{name: "source", file: "php-8.5.13-src.zip"},
		{name: "thread_safe", file: "php-8.5.13-Win32-vs17-x64.zip"},
		{name: "thirty_two_bit", file: "php-8.5.13-nts-Win32-vs17-x86.zip"},
		{name: "software_bill_of_materials", file: "php-8.5.13-nts-Win32-vs17-x64.zip.cdx.json"},
		{name: "longer_extension", file: "php-8.5.13-nts-Win32-vs17-x64.zip.sha256"},
		{name: "republished_build", file: "php-8.5.12-1-nts-Win32-vs17-x64.zip"},
		{name: "republished_build_with_an_uppercase_compiler", file: "php-7.3.33-1-nts-Win32-VC15-x64.zip"},
		{name: "development_build", file: "php-8.5.0-dev-nts-Win32-vs17-x64.zip"},
		{name: "release_candidate", file: "php-8.6.0RC1-nts-Win32-vs18-x64.zip"},
		{name: "compiler_older_than_vc14", file: "php-5.6.40-nts-Win32-VC11-x64.zip"},
		{name: "lowercase_compiler_older_than_vc14", file: "php-5.6.40-nts-Win32-vc11-x64.zip"},
		{name: "compiler_one_short_of_vc14", file: "php-8.5.13-nts-Win32-vs13-x64.zip"},
		{name: "compiler_without_number", file: "php-8.5.13-nts-Win32-vs-x64.zip"},
		{name: "other_compiler", file: "php-8.5.13-nts-Win32-gcc14-x64.zip"},
		{name: "longer_prefix", file: "xphp-8.5.13-nts-Win32-vs17-x64.zip"},
		{name: "version_too_large", file: "php-99999999999999999999.5.13-nts-Win32-vs17-x64.zip"},
		{name: "compiler_too_large", file: "php-8.5.13-nts-Win32-vs99999999999999999999-x64.zip"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			index, err := Parse(tc.file, tc.file, "", testBase)
			if err != nil {
				t.Fatalf("Parse(%q) error = %v", tc.file, err)
			}

			if got := index.Latest(); len(got) != 0 {
				t.Errorf("Parse(%q).Latest() = %+v, want no build", tc.file, got)
			}
		})
	}
}

func TestParse_EmptyListingsGiveAnEmptyIndex(t *testing.T) {
	t.Parallel()

	index, err := Parse("", "", "", testBase)
	if err != nil {
		t.Fatalf("Parse(empty) error = %v", err)
	}

	if got := index.Latest(); len(got) != 0 {
		t.Errorf("Parse(empty).Latest() = %+v, want no build", got)
	}
}

func TestParse_ReadsChecksumLinesAsThePublisherWritesThem(t *testing.T) {
	t.Parallel()

	const vs17 = "php-8.5.13-nts-Win32-vs17-x64.zip"

	tests := []struct {
		name string
		sums string
	}{
		{name: "blank_lines_around", sums: "\n\n" + sum8513 + " *" + vs17 + "\n\n"},
		{name: "windows_line_ends", sums: sum8513 + " *" + vs17 + "\r\n"},
		{name: "no_final_line_end", sums: sum8513 + " *" + vs17},
		{name: "trailing_spaces", sums: sum8513 + " *" + vs17 + "  \n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			index, err := Parse(vs17, "", tc.sums, testBase)
			if err != nil {
				t.Fatalf("Parse(sums %q) error = %v", tc.sums, err)
			}

			if got, err := index.Find("8.5"); err != nil || got.SHA256 != sum8513 {
				t.Errorf("Parse(sums %q).Find(8.5) = %+v, %v; want the sum %s", tc.sums, got, err, sum8513)
			}
		})
	}
}

func TestParse_RejectsWhatItCannotTrust(t *testing.T) {
	t.Parallel()

	const vs17 = "php-8.5.13-nts-Win32-vs17-x64.zip"

	tests := []struct {
		name string
		sums string
		base string
	}{
		{name: "line_that_is_no_checksum", sums: "not a checksum\n", base: testBase},
		{name: "short_sum", sums: sum8513[1:] + " *" + vs17 + "\n", base: testBase},
		{name: "text_mode_separator", sums: sum8513 + "  " + vs17 + "\n", base: testBase},
		{name: "sum_without_a_file", sums: sum8513 + " *\n", base: testBase},
		{name: "base_that_is_no_URL", base: "http://[::1"},
		{name: "relative_base", base: "downloads.php.net/~windows/"},
		{name: "base_without_a_host", base: "https:/~windows/"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if _, err := Parse(vs17, "", tc.sums, tc.base); err == nil {
				t.Errorf("Parse(sums %q, base %q) error = nil, want an error", tc.sums, tc.base)
			}
		})
	}
}

func TestParse_JoinsABaseWithoutItsFinalSlash(t *testing.T) {
	t.Parallel()

	const vs17 = "php-8.5.13-nts-Win32-vs17-x64.zip"

	index, err := Parse(vs17, "", "", "https://downloads.php.net/~windows")
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	if got, err := index.Find("8.5"); err != nil || got.URL != testBase+"releases/"+vs17 {
		t.Errorf("Find(8.5) = %+v, %v; want the URL %s", got, err, testBase+"releases/"+vs17)
	}
}

func TestIndex_FindReturnsTheLatestBuildOfAMinorVersion(t *testing.T) {
	t.Parallel()

	got, err := parseFixtures(t).Find("8.5")
	if err != nil {
		t.Fatalf("Find(8.5) error = %v", err)
	}

	if diff := cmp.Diff(build(t, "releases/", "8.5.13", "vs17", sum8513), got); diff != "" {
		t.Errorf("Find(8.5) (-want +got):\n%s", diff)
	}
}

func TestIndex_FindReturnsAnArchivedBuildWithItsCompilerInLowercase(t *testing.T) {
	t.Parallel()

	got, err := parseFixtures(t).Find("7.3")
	if err != nil {
		t.Fatalf("Find(7.3) error = %v", err)
	}

	if got.File != "php-7.3.33-nts-Win32-VC15-x64.zip" || got.Compiler != "vc15" {
		t.Errorf("Find(7.3) = %+v, want php-7.3.33-nts-Win32-VC15-x64.zip with the compiler vc15", got)
	}
}

func TestIndex_FindWithoutABuild(t *testing.T) {
	t.Parallel()

	index := parseFixtures(t)

	for _, minor := range []string{"8.9", "5.6"} {
		_, err := index.Find(minor)
		if noBuild, ok := errors.AsType[*NoBuildError](err); !ok || noBuild.Minor != minor {
			t.Errorf("Find(%s) error = %v, want a *NoBuildError for %s", minor, err, minor)
		}
	}

	if _, err := (Index{}).Find("8.5"); err == nil {
		t.Errorf("Index{}.Find(8.5) error = nil, want a *NoBuildError")
	}
}

func TestIndex_FindWithoutABuildNamesTheMinorVersionsItHas(t *testing.T) {
	t.Parallel()

	// 8.9 has two patches and 8.10 comes after it, as a number.
	listing := "php-8.10.2-nts-Win32-vs17-x64.zip\nphp-8.9.1-nts-Win32-vs17-x64.zip\nphp-8.9.3-nts-Win32-vs17-x64.zip\nphp-7.4.33-nts-Win32-vc15-x64.zip\n"

	index, err := Parse(listing, "", "", testBase)
	if err != nil {
		t.Fatalf("Parse() error = %v", err)
	}

	tests := []struct {
		name  string
		index Index
		minor string
		want  []string
	}{
		{name: "an_index_with_builds", index: index, minor: "9.9", want: []string{"7.4", "8.9", "8.10"}},
		{name: "a_minor_version_between_two", index: index, minor: "8.0", want: []string{"7.4", "8.9", "8.10"}},
		{name: "an_index_with_no_build", index: Index{}, minor: "8.5", want: []string{}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := tc.index.Find(tc.minor)

			noBuild, ok := errors.AsType[*NoBuildError](err)
			if !ok {
				t.Fatalf("Find(%s) error = %v, want a *NoBuildError", tc.minor, err)
			}

			if diff := cmp.Diff(tc.want, noBuild.Published); diff != "" {
				t.Errorf("Find(%s) error Published (-want +got):\n%s", tc.minor, diff)
			}
		})
	}

	for _, minor := range []string{"7.4", "8.9", "8.10"} {
		if got, err := index.Find(minor); err != nil || got.File == "" {
			t.Errorf("Find(%s) = %+v, %v, want the build and no error", minor, got, err)
		}
	}
}

func TestIndex_FindRejectsWhatIsNotAMinorVersion(t *testing.T) {
	t.Parallel()

	index := parseFixtures(t)

	for _, minor := range []string{"8", "8.5.1", "", "8.x", "v8.5", "8.5 ", "8,5"} {
		_, err := index.Find(minor)
		if _, noBuild := errors.AsType[*NoBuildError](err); err == nil || noBuild {
			t.Errorf("Find(%q) error = %v, want an error that is no *NoBuildError", minor, err)
		}
	}
}

func TestIndex_LatestIsACopy(t *testing.T) {
	t.Parallel()

	index := parseFixtures(t)

	latest := index.Latest()
	if len(latest) == 0 {
		t.Fatalf("Latest() = no build, want the builds of the fixtures")
	}

	latest[0] = Build{}

	if got := index.Latest()[0]; got.File == "" {
		t.Errorf("Latest()[0] = %+v after a caller changed its copy, want the index unchanged", got)
	}
}

func TestNoBuildError_NamesTheMinorVersion(t *testing.T) {
	t.Parallel()

	err := &NoBuildError{Minor: "8.9"}

	if got, want := err.Error(), "no build of PHP 8.9"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}
}

func FuzzParse(f *testing.F) {
	const (
		vs17 = "php-8.5.13-nts-Win32-vs17-x64.zip"
		vs18 = "php-8.5.13-nts-Win32-vs18-x64.zip"
		line = sum8513 + " *" + vs17 + "\n"
	)

	f.Add(readFixture(f, "releases.html"), readFixture(f, "archives.html"), readFixture(f, "sha256sum.txt"))
	f.Add(vs17, vs17, line)
	f.Add("", vs17, line)
	f.Add(vs17+" "+vs18, "", "")
	f.Add("php-8.5.13-nts-Win32-vs100-x64.zip php-8.5.13-nts-Win32-vs17-x64.zip", "", "")
	f.Add(vs17, "", "\n\n"+sum8513+" *"+vs17+"\r\n\n")
	f.Add(vs17, "", sum8513[1:]+" *"+vs17+"\n")
	f.Add("php-99999999999999999999.0.0-nts-Win32-vs17-x64.zip", "", "")

	f.Fuzz(func(t *testing.T, releases, archives, sums string) {
		index, err := Parse(releases, archives, sums, testBase)
		if err != nil {
			return
		}

		assertWellFormedBuilds(t, index)
	})
}
