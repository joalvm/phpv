package selfupdate

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/buildinfo"
)

const (
	sumAMD64 = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	sumARM64 = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func TestFindZip(t *testing.T) {
	t.Parallel()

	both := sumAMD64 + "  phpv_0.1.1_windows_amd64.zip\n" + sumARM64 + "  phpv_0.1.1_windows_arm64.zip\n"

	tests := []struct {
		name string
		text string
		arch string
		want release
		ok   bool
	}{
		{
			name: "the_zip_of_the_architecture", text: both, arch: "arm64", ok: true,
			want: release{version: "v0.1.1", zip: "phpv_0.1.1_windows_arm64.zip", sum: sumARM64},
		},
		{
			name: "the_other_architecture", text: both, arch: "amd64", ok: true,
			want: release{version: "v0.1.1", zip: "phpv_0.1.1_windows_amd64.zip", sum: sumAMD64},
		},
		{
			name: "windows_line_endings", text: strings.ReplaceAll(both, "\n", "\r\n"), arch: "amd64", ok: true,
			want: release{version: "v0.1.1", zip: "phpv_0.1.1_windows_amd64.zip", sum: sumAMD64},
		},
		{
			name: "a_binary_mode_mark_before_the_name", text: sumAMD64 + " *phpv_0.1.1_windows_amd64.zip\n", arch: "amd64", ok: true,
			want: release{version: "v0.1.1", zip: "phpv_0.1.1_windows_amd64.zip", sum: sumAMD64},
		},
		{
			name: "a_version_with_two_digits_in_each_number", text: sumAMD64 + "  phpv_10.20.30_windows_amd64.zip\n", arch: "amd64", ok: true,
			want: release{version: "v10.20.30", zip: "phpv_10.20.30_windows_amd64.zip", sum: sumAMD64},
		},
		{
			name: "other_files_around_it", arch: "amd64", ok: true,
			text: sumARM64 + "  install.ps1\n\n  \nnot a line\n" + sumARM64 + "  phpv_0.1.1_linux_amd64.zip\n" +
				sumARM64 + "  phpv_0.1.1_windows_amd64.tar.gz\n" + sumARM64 + "  other_0.1.1_windows_amd64.zip\n" + both,
			want: release{version: "v0.1.1", zip: "phpv_0.1.1_windows_amd64.zip", sum: sumAMD64},
		},
		{name: "an_architecture_the_release_lacks", text: both, arch: "386"},
		{name: "no_lines", text: "", arch: "amd64"},
		{name: "a_pre_release", text: sumAMD64 + "  phpv_0.2.0-rc.1_windows_amd64.zip\n", arch: "amd64"},
		{name: "a_version_with_a_leading_zero", text: sumAMD64 + "  phpv_01.2.3_windows_amd64.zip\n", arch: "amd64"},
		{name: "a_version_with_two_numbers", text: sumAMD64 + "  phpv_0.2_windows_amd64.zip\n", arch: "amd64"},
		{name: "a_sum_that_is_too_short", text: sumAMD64[:63] + "  phpv_0.1.1_windows_amd64.zip\n", arch: "amd64"},
		{name: "a_sum_that_is_not_hexadecimal", text: strings.Repeat("z", 64) + "  phpv_0.1.1_windows_amd64.zip\n", arch: "amd64"},
		{name: "a_sum_without_a_name", text: sumAMD64 + "\n", arch: "amd64"},
		{name: "a_line_with_a_third_field", text: sumAMD64 + "  phpv_0.1.1_windows_amd64.zip  extra\n", arch: "amd64"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := findZip(tc.text, tc.arch)
			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(release{})); ok != tc.ok || diff != "" {
				t.Errorf("findZip(%q, %q) = %+v, %t, want %+v, %t\n(-want +got):\n%s", tc.text, tc.arch, got, ok, tc.want, tc.ok, diff)
			}
		})
	}
}

func FuzzFindZip(f *testing.F) {
	both := sumAMD64 + "  phpv_0.1.1_windows_amd64.zip\n" + sumARM64 + "  phpv_0.1.1_windows_arm64.zip\n"

	f.Add(both, "arm64")
	f.Add(strings.ReplaceAll(both, "\n", "\r\n"), "amd64")
	f.Add(sumAMD64+" *phpv_0.1.1_windows_amd64.zip\n", "amd64")
	f.Add(sumAMD64+"  phpv_10.20.30_windows_amd64.zip\n", "amd64")
	f.Add(sumARM64+"  install.ps1\n\n  \nnot a line\n"+sumARM64+"  phpv_0.1.1_linux_amd64.zip\n"+both, "amd64")
	f.Add(sumAMD64+"  phpv_0.2.0-rc.1_windows_amd64.zip\n", "amd64")
	f.Add(sumAMD64+"  phpv_01.2.3_windows_amd64.zip\n", "amd64")
	f.Add(sumAMD64[:63]+"  phpv_0.1.1_windows_amd64.zip\n", "amd64")
	f.Add(strings.ToUpper(sumAMD64)+"  phpv_0.1.1_windows_amd64.zip\n", "amd64")
	f.Add(both, "386")

	f.Fuzz(func(t *testing.T, text, arch string) {
		found, ok := findZip(text, arch)
		if !ok {
			return
		}

		match := zipPattern.FindStringSubmatch(found.zip)
		if match == nil || match[2] != arch || found.version != "v"+match[1] || !buildinfo.IsRelease(found.version) {
			t.Errorf("findZip(%q, %q) = %+v, want the zip of a release for that architecture", text, arch, found)
		}

		if !sumPattern.MatchString(found.sum) || found.sum != strings.ToLower(found.sum) {
			t.Errorf("findZip(%q, %q) gives the sum %q, want 64 hexadecimal characters in lowercase", text, arch, found.sum)
		}
	})
}
