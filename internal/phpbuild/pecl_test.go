package phpbuild

import (
	"regexp"
	"slices"
	"testing"
)

func TestSourceOf_SaysWhereAnExtensionThatTheBuildDoesNotBringComesFrom(t *testing.T) {
	t.Parallel()

	tests := []struct {
		extension, url string
		want           Source
	}{
		{extension: "redis", want: SourcePECL, url: "https://downloads.php.net/~windows/pecl/releases/redis/"},
		{extension: "Redis", want: SourcePECL, url: "https://downloads.php.net/~windows/pecl/releases/redis/"},
		{extension: "pcntl", want: SourceNotOnWindows},
		{extension: "noexiste", want: SourceUnknown},
		// A word of the comment of the list is not one of its names.
		{extension: "extensions", want: SourceUnknown},
	}

	for _, tc := range tests {
		t.Run(tc.extension, func(t *testing.T) {
			t.Parallel()

			got := SourceOf(tc.extension)
			if got != tc.want || got.URL(tc.extension) != tc.url {
				t.Errorf("SourceOf(%q) = %q with URL %q, want %q with %q",
					tc.extension, got, got.URL(tc.extension), tc.want, tc.url)
			}
		})
	}
}

func TestSourceOf_ReadsAListThatIsSortedAndHoldsOnlyExtensionsOfWindows(t *testing.T) {
	t.Parallel()

	// The part of an ext-* name that Composer admits after the prefix.
	admitted := regexp.MustCompile(`^[a-z0-9](?:[_.-]?[a-z0-9]+)*$`)
	names := peclNames()

	if !slices.IsSorted(names) || len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Error("the names of pecl_windows.txt are not sorted or repeat")
	}

	for _, name := range names {
		if !admitted.MatchString(name) || SourceOf(name) != SourcePECL {
			t.Errorf("%q is not the name of an extension of PECL for Windows", name)
		}
	}
}
