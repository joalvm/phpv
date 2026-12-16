package phpbuild

import "testing"

// assertWellFormedBuilds fails unless every build of index is one phpv can
// install: the version of each reads back through ParseVersion, its file
// name is that of a build, its sum is SHA-256 in hexadecimal, and each
// minor version has one build, in order. A sum may be empty, as the
// publisher of an archived build gives none: assertEverySum checks it.
func assertWellFormedBuilds(t *testing.T, index Index) {
	t.Helper()

	builds := index.Latest()

	for i, build := range builds {
		if got, err := ParseVersion(build.Version.String()); err != nil || got != build.Version {
			t.Errorf("ParseVersion(%q) = %+v, %v; want the version of the build", build.Version.String(), got, err)
		}

		if !buildPattern.MatchString(build.File) {
			t.Errorf("a build has the file name %q, want the name of an NTS x64 build", build.File)
		}

		if build.SHA256 != "" && !sha256Pattern.MatchString(build.SHA256) {
			t.Errorf("the build %s has the sum %q, want 64 hexadecimal characters", build.File, build.SHA256)
		}

		if i > 0 {
			assertNextMinor(t, builds[i-1], build)
		}
	}
}

// assertNextMinor fails unless next is of a later minor version than
// previous, which comes first.
func assertNextMinor(t *testing.T, previous, next Build) {
	t.Helper()

	if previous.Version.Major == next.Version.Major && previous.Version.Minor == next.Version.Minor {
		t.Errorf("the builds %s and %s are of one minor version, want one build for each", previous.File, next.File)
	}

	if previous.Version.Compare(next.Version) > 0 {
		t.Errorf("the build %s comes before %s, want the oldest first", previous.File, next.File)
	}
}

// assertEverySum fails for each build of index that has no sum.
func assertEverySum(t *testing.T, index Index) {
	t.Helper()

	for _, build := range index.Latest() {
		if build.SHA256 == "" {
			t.Errorf("the build %s has no sum, want the sum of its zip", build.File)
		}
	}
}
