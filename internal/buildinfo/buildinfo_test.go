package buildinfo

import (
	"runtime/debug"
	"testing"
)

func TestVersion_IsNeverEmpty(t *testing.T) {
	t.Parallel()

	if got := Version(); got == "" {
		t.Error(`Version() = "", want the version of the build or (devel)`)
	}
}

func TestStamped(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		info *debug.BuildInfo
		want string
	}{
		{name: "a_tagged_build", info: &debug.BuildInfo{Main: debug.Module{Version: "v0.1.0"}}, want: "v0.1.0"},
		{name: "a_pseudo_version", info: &debug.BuildInfo{Main: debug.Module{Version: "v0.0.0-20261211093000-3f2a9c1d4e5b"}}, want: "v0.0.0-20261211093000-3f2a9c1d4e5b"},
		{name: "a_build_without_a_version", info: &debug.BuildInfo{}, want: "(devel)"},
		{name: "a_binary_without_build_info", info: nil, want: "(devel)"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := stamped(tc.info); got != tc.want {
				t.Errorf("stamped(%+v) = %q, want %q", tc.info, got, tc.want)
			}
		})
	}
}

// releaseCase is a version and whether it is a release.
type releaseCase struct {
	version string
	want    bool
}

// releaseCases is the table of IsRelease, which the check of the tag in
// .github/scripts must agree with on every line.
func releaseCases() []releaseCase {
	return []releaseCase{
		{"v0.1.0", true},
		{"v1.20.3", true},
		{"v0.0.0", true},
		{"v10.0.100", true},
		{"0.1.0", false},
		{"v0.1", false},
		{"v0.1.0.1", false},
		{"v0.1.0-rc.1", false},
		{"v0.1.0+dirty", false},
		{"v01.2.3", false},
		{"v1.02.3", false},
		{"v1.2.03", false},
		{"v1.x.0", false},
		{"v-1.2.3", false},
		{"V0.1.0", false},
		{" v0.1.0", false},
		{"v0.1.0 ", false},
		{"v0.1.0\n", false},
		{"v1.2.3\nv4.5.6", false},
		{"v1..3", false},
		{"v.1.2", false},
		{"v1.2.", false},
		{"v٠.1.0", false},
		{"v0.0.0-20261211093000-3f2a9c1d4e5b", false},
		{"v0.1.1-0.20261211093000-3f2a9c1d4e5b", false},
		{"(devel)", false},
		{"", false},
	}
}

func TestIsRelease(t *testing.T) {
	t.Parallel()

	for _, tc := range releaseCases() {
		t.Run("version_"+nameOf(tc.version), func(t *testing.T) {
			t.Parallel()

			if got := IsRelease(tc.version); got != tc.want {
				t.Errorf("IsRelease(%q) = %t, want %t", tc.version, got, tc.want)
			}
		})
	}
}

func TestNewer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a, b string
		want bool
	}{
		{name: "by_numbers_not_by_text_minor", a: "v0.10.0", b: "v0.9.0", want: true},
		{name: "by_numbers_not_by_text_minor_reversed", a: "v0.9.0", b: "v0.10.0", want: false},
		{name: "by_numbers_not_by_text_patch", a: "v1.0.12", b: "v1.0.9", want: true},
		{name: "by_numbers_not_by_text_major", a: "v10.0.0", b: "v9.9.9", want: true},
		{name: "major_over_minor", a: "v1.0.0", b: "v0.99.99", want: true},
		{name: "minor_over_patch", a: "v0.2.0", b: "v0.1.99", want: true},
		{name: "patch", a: "v0.1.1", b: "v0.1.0", want: true},
		{name: "older_patch", a: "v0.1.0", b: "v0.1.1", want: false},
		{name: "equal_releases", a: "v0.1.0", b: "v0.1.0", want: false},
		{name: "numbers_past_an_int", a: "v99999999999999999999.0.0", b: "v99999999999999999998.0.0", want: true},
		{name: "non_release_on_the_left", a: "(devel)", b: "v0.1.0", want: false},
		{name: "non_release_on_the_right", a: "v0.2.0", b: "(devel)", want: false},
		{name: "pre_release_on_the_left", a: "v0.2.0-rc.1", b: "v0.1.0", want: false},
		{name: "pseudo_version_on_the_right", a: "v0.2.0", b: "v0.0.0-20261211093000-3f2a9c1d4e5b", want: false},
		{name: "both_non_releases", a: "", b: "", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := Newer(tc.a, tc.b); got != tc.want {
				t.Errorf("Newer(%q, %q) = %t, want %t", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

// nameOf turns a version into a subtest name made of letters, digits and
// underscores.
func nameOf(version string) string {
	if version == "" {
		return "empty"
	}

	name := make([]rune, 0, len(version))

	for _, r := range version {
		switch {
		case r >= '0' && r <= '9', r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z':
			name = append(name, r)
		default:
			name = append(name, '_')
		}
	}

	return string(name)
}
