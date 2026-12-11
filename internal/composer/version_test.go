package composer

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// versionOf parses text, and fails the test when it is no version.
func versionOf(t *testing.T, text string) version {
	t.Helper()

	v, ok := parseVersion(text)
	if !ok {
		t.Fatalf("parseVersion(%q) = no version, want one", text)
	}

	return v
}

func TestParseVersion_ReadsThreeNumbersAndAnOptionalSuffix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		text string
		want version
	}{
		{text: "2.11.4", want: version{text: "2.11.4", numbers: [3]int{2, 11, 4}}},
		{text: "2.2.34", want: version{text: "2.2.34", numbers: [3]int{2, 2, 34}}},
		{text: "0.0.0", want: version{text: "0.0.0"}},
		{text: "10.20.300", want: version{text: "10.20.300", numbers: [3]int{10, 20, 300}}},
		{text: "2.12.0-RC1", want: version{text: "2.12.0-RC1", numbers: [3]int{2, 12, 0}, suffix: "RC1"}},
		{text: "2.9.0-rc.1", want: version{text: "2.9.0-rc.1", numbers: [3]int{2, 9, 0}, suffix: "rc.1"}},
		{text: "2.9.0-dev+3b5b6d6", want: version{text: "2.9.0-dev+3b5b6d6", numbers: [3]int{2, 9, 0}, suffix: "dev+3b5b6d6"}},
		{text: "2.9.0-beta-2", want: version{text: "2.9.0-beta-2", numbers: [3]int{2, 9, 0}, suffix: "beta-2"}},
	}

	for _, tc := range tests {
		t.Run(strings.ReplaceAll(tc.text, ".", "_"), func(t *testing.T) {
			t.Parallel()

			got, ok := parseVersion(tc.text)
			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(version{})); !ok || diff != "" {
				t.Errorf("parseVersion(%q) = %+v, %v; (-want +got):\n%s", tc.text, got, ok, diff)
			}
		})
	}
}

func TestParseVersion_RejectsWhatIsNoVersion(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		"empty":                  "",
		"two_numbers":            "2.11",
		"one_number":             "2",
		"v_prefix":               "v2.11.4",
		"four_numbers":           "2.11.4.1",
		"empty_suffix":           "2.11.4-",
		"commit_hash":            "a1b2c3d4e5f60718293a4b5c6d7e8f9012345678",
		"short_commit_hash":      "3b5b6d6",
		"a_letter_for_a_number":  "2.11.x",
		"a_leading_space":        " 2.11.4",
		"a_trailing_space":       "2.11.4 ",
		"the_whole_version_line": "2.11.4 2026-12-10 12:00:00",
		"a_space_in_the_suffix":  "2.11.4-RC 1",
		"a_sign":                 "-2.11.4",
		"a_non_ascii_suffix":     "2.11.4-ñ",
		"a_number_too_big":       "99999999999999999999.0.0",
		"a_branch_name":          "main",
		"a_branch_alias":         "2.9-dev",
		"a_wildcard":             "2.*",
	}

	for name, text := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got, ok := parseVersion(text); ok {
				t.Errorf("parseVersion(%q) = %+v, want no version", text, got)
			}
		})
	}
}

func TestVersion_CompareReadsNumbersThenTheSuffix(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		left  string
		right string
		want  int
	}{
		{name: "equal", left: "2.11.4", right: "2.11.4", want: 0},
		{name: "patch_decides", left: "2.11.5", right: "2.11.4", want: 1},
		{name: "minor_decides", left: "2.12.0", right: "2.11.9", want: 1},
		{name: "major_decides", left: "3.0.0", right: "2.99.99", want: 1},
		{name: "lower", left: "2.2.34", right: "2.11.4", want: -1},
		{name: "numbers_not_text", left: "2.10.0", right: "2.9.9", want: 1},
		{name: "numbers_not_text_for_the_patch", left: "2.11.10", right: "2.11.9", want: 1},
		{name: "a_suffix_is_older_than_none", left: "2.12.0-RC1", right: "2.12.0", want: -1},
		{name: "none_is_newer_than_a_suffix", left: "2.12.0", right: "2.12.0-RC1", want: 1},
		{name: "a_suffixed_patch_is_older_than_its_release", left: "2.11.4-RC1", right: "2.11.4", want: -1},
		{name: "two_suffixes_are_equal", left: "2.12.0-RC1", right: "2.12.0-RC2", want: 0},
		{name: "two_suffixes_of_other_kinds_are_equal", left: "2.12.0-beta1", right: "2.12.0-RC9", want: 0},
		{name: "numbers_come_before_the_suffix", left: "2.12.0-RC1", right: "2.11.4", want: 1},
		{name: "a_release_is_older_than_the_next_suffixed", left: "2.11.4", right: "2.12.0-RC1", want: -1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			left, right := versionOf(t, tc.left), versionOf(t, tc.right)

			if got := left.compare(right); got != tc.want {
				t.Errorf("%s.compare(%s) = %d, want %d", tc.left, tc.right, got, tc.want)
			}

			if got := right.compare(left); got != -tc.want {
				t.Errorf("%s.compare(%s) = %d, want %d, the opposite of the reverse", tc.right, tc.left, got, -tc.want)
			}
		})
	}
}

func TestVersion_SameLineIsTheSameMajorAndMinor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		left  string
		right string
		want  bool
	}{
		{left: "2.2.30", right: "2.2.34", want: true},
		{left: "2.11.4", right: "2.11.4-RC1", want: true},
		{left: "2.2.34", right: "2.11.4", want: false},
		{left: "2.11.4", right: "2.1.4", want: false},
		{left: "3.2.0", right: "2.2.0", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.left+"_"+tc.right, func(t *testing.T) {
			t.Parallel()

			if got := versionOf(t, tc.left).sameLine(versionOf(t, tc.right)); got != tc.want {
				t.Errorf("%s.sameLine(%s) = %v, want %v", tc.left, tc.right, got, tc.want)
			}
		})
	}
}

func TestVersion_StringIsTheTextItWasReadFrom(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"2.11.4", "2.12.0-RC1"} {
		if got := versionOf(t, text).String(); got != text {
			t.Errorf("parseVersion(%q).String() = %q, want the same text", text, got)
		}
	}
}

func TestVersion_OnlyAVersionThatWasReadIsKnown(t *testing.T) {
	t.Parallel()

	if !versionOf(t, "2.11.4").known() {
		t.Errorf("parseVersion(%q).known() = false, want true", "2.11.4")
	}

	if (version{}).known() {
		t.Errorf("the zero version is known, want it to be the one that phpv could not read")
	}
}
