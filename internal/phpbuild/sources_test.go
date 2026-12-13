package phpbuild

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestBuild_SourceURLsFollowTheOrderOfTheSpec(t *testing.T) {
	t.Parallel()

	mirrors := DefaultSources().Mirrors
	current := build(t, "releases/", "8.5.13", "vs17", sum8513)
	archived := build(t, "releases/archives/", "7.3.33", "VC15", "")

	tests := []struct {
		name    string
		build   Build
		mirrors []Mirror
		want    []string
	}{
		{
			name:    "a current build with its sum",
			build:   current,
			mirrors: mirrors,
			want: []string{
				testBase + "releases/php-8.5.13-nts-Win32-vs17-x64.zip",
				testBase + "releases/archives/php-8.5.13-nts-Win32-vs17-x64.zip",
				"https://github.com/shivammathur/php-builder-windows/releases/download/php8.5/php-8.5.13-nts-Win32-vs17-x64.zip",
				"https://dl.cloudsmith.io/public/shivammathur/php-builder-windows/raw/files/php-8.5.13-nts-Win32-vs17-x64.zip",
			},
		},
		{
			name:    "an archived build without a sum never reaches a mirror",
			build:   archived,
			mirrors: mirrors,
			want:    []string{testBase + "releases/archives/php-7.3.33-nts-Win32-VC15-x64.zip"},
		},
		{
			name:  "no mirrors",
			build: current,
			want: []string{
				testBase + "releases/php-8.5.13-nts-Win32-vs17-x64.zip",
				testBase + "releases/archives/php-8.5.13-nts-Win32-vs17-x64.zip",
			},
		},
		{
			name:    "a base URL without its final slash",
			build:   current,
			mirrors: []Mirror{{BaseURL: "https://mirror.test/files", PerMinor: true}},
			want: []string{
				testBase + "releases/php-8.5.13-nts-Win32-vs17-x64.zip",
				testBase + "releases/archives/php-8.5.13-nts-Win32-vs17-x64.zip",
				"https://mirror.test/files/php8.5/php-8.5.13-nts-Win32-vs17-x64.zip",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, tc.build.SourceURLs(tc.mirrors)); diff != "" {
				t.Errorf("SourceURLs() (-want +got):\n%s", diff)
			}
		})
	}
}

func TestDefaultSources_AreTheOfficialHostsThenTheMirrors(t *testing.T) {
	t.Parallel()

	src := DefaultSources()

	if src.Downloads != DownloadsURL || src.ReleasesJSON != ReleasesJSONURL {
		t.Errorf("DefaultSources() = %+v, want %s and %s", src, DownloadsURL, ReleasesJSONURL)
	}
}
