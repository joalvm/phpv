package home

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestHome_PathsOfTheTree(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "Program Files", "phpv ñandú")
	h := New(root, Options{})

	tests := []struct {
		name string
		got  string
		want string
	}{
		{name: "versions", got: h.VersionsDir(), want: filepath.Join(root, "versions")},
		{name: "current", got: h.CurrentPath(), want: filepath.Join(root, "current")},
		{name: "config", got: h.ConfigDir(), want: filepath.Join(root, "config")},
		{name: "global_layer", got: h.GlobalLayerPath(), want: filepath.Join(root, "config", "global.toml")},
		{name: "bin", got: h.BinDir(), want: filepath.Join(root, "bin")},
		{name: "launcher", got: h.LauncherPath(), want: filepath.Join(root, "bin", "composer.exe")},
		{name: "launcher_version", got: h.LauncherVersionPath(), want: filepath.Join(root, "bin", ".launcher-version")},
		{name: "composer", got: h.ComposerDir(), want: filepath.Join(root, "composer")},
		{name: "composer_phar", got: h.ComposerPharPath(), want: filepath.Join(root, "composer", "composer.phar")},
		{name: "composer_bin", got: h.ComposerBinDir(), want: filepath.Join(root, "composer", "vendor", "bin")},
		{name: "lock", got: h.LockPath(), want: filepath.Join(root, ".lock")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.got != tc.want {
				t.Errorf("path of %s = %q, want %q", tc.name, tc.got, tc.want)
			}

			assertBelow(t, root, tc.got)
		})
	}
}

func TestHome_PathsOfAMinorVersion(t *testing.T) {
	t.Parallel()

	root := filepath.Join(t.TempDir(), "phpv ñandú")
	h := New(root, Options{})

	for _, minor := range []string{"8.5", "8.0", "10.0", "7.4", "0.0"} {
		version, err := h.VersionPath(minor)
		if want := filepath.Join(root, "versions", minor); err != nil || version != want {
			t.Errorf("VersionPath(%q) = %q, %v, want %q", minor, version, err, want)
		}

		layer, err := h.LayerPath(minor)
		if want := filepath.Join(root, "config", minor+".toml"); err != nil || layer != want {
			t.Errorf("LayerPath(%q) = %q, %v, want %q", minor, layer, err, want)
		}

		assertBelow(t, root, version)
		assertBelow(t, root, layer)

		if err := ValidateMinor(minor); err != nil {
			t.Errorf("ValidateMinor(%q) = %v, want nil", minor, err)
		}
	}
}

func TestHome_RefusesWhatIsNotAMinorVersion(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})
	paths := minorPaths(h)

	values := []string{
		"8", "8.5.1", "08.5", "8.05", "8.x", " 8.5", "8.5 ", `8.5\..\x`, "../8.5", "8.5/../x",
		"8..5", ".5", "8.", "+8.5", "-8.5", "8,5", "８.５", "8.5\x00", "latest", ".tmp-8.5",
	}

	for _, path := range paths {
		for _, value := range values {
			got, err := path.of(value)

			versionErr, ok := errors.AsType[*VersionError](err)
			if !ok || versionErr.Value != value || got != "" {
				t.Errorf("%s(%q) = %q, %v, want \"\" and a *VersionError with the value", path.name, value, got, err)
			}
		}
	}
}

func TestHome_EmptyMinorVersionIsErrEmptyVersion(t *testing.T) {
	t.Parallel()

	h := New(t.TempDir(), Options{})

	for _, path := range minorPaths(h) {
		if got, err := path.of(""); !errors.Is(err, ErrEmptyVersion) || got != "" {
			t.Errorf("%s(\"\") = %q, %v, want \"\" and ErrEmptyVersion", path.name, got, err)
		}
	}
}

func TestVersionError_NamesTheValue(t *testing.T) {
	t.Parallel()

	err := &VersionError{Value: "8.x"}
	if !strings.Contains(err.Error(), `"8.x"`) {
		t.Errorf("VersionError{Value: %q}.Error() = %q, want it to quote the value", err.Value, err.Error())
	}
}

func TestCompareMinor_OrdersAsNumbers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		a, b string
		want int
	}{
		{a: "8.9", b: "8.10", want: -1},
		{a: "8.10", b: "8.9", want: 1},
		{a: "8.5", b: "8.5", want: 0},
		{a: "7.4", b: "8.0", want: -1},
		{a: "9.9", b: "10.0", want: -1},
		{a: "10.0", b: "8.10", want: 1},
		{a: "8.0", b: "8.1", want: -1},
	}

	for _, tc := range tests {
		if got := CompareMinor(tc.a, tc.b); got != tc.want {
			t.Errorf("CompareMinor(%q, %q) = %d, want %d", tc.a, tc.b, got, tc.want)
		}
	}
}

func TestCompareMinor_SortsVersionsAsNumbers(t *testing.T) {
	t.Parallel()

	got := []string{"8.10", "10.0", "7.4", "8.9", "8.0", "8.1"}
	slices.SortFunc(got, CompareMinor)

	want := []string{"7.4", "8.0", "8.1", "8.9", "8.10", "10.0"}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("slices.SortFunc with CompareMinor (-want +got):\n%s", diff)
	}
}

// minorPath is a function of home that takes a minor version, and returns
// a path or, like ValidateMinor, only its check.
type minorPath struct {
	name string
	of   func(minor string) (string, error)
}

func minorPaths(h Home) []minorPath {
	return []minorPath{
		{name: "VersionPath", of: h.VersionPath},
		{name: "LayerPath", of: h.LayerPath},
		{name: "ValidateMinor", of: func(minor string) (string, error) { return "", ValidateMinor(minor) }},
	}
}

// assertBelow fails unless path lies inside root, and is not root itself.
func assertBelow(t *testing.T, root, path string) {
	t.Helper()

	rel, err := filepath.Rel(root, path)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		t.Errorf("%s is not below the root %s", path, root)
	}
}
