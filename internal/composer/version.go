package composer

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
)

// versionPattern matches a Composer version: three numbers joined by
// dots, like 2.11.4, and an optional suffix after a dash, like the RC1 of
// 2.12.0-RC1. A prefix like v, a missing number, a fourth number and a
// commit hash are not a version.
var versionPattern = regexp.MustCompile(`^([0-9]+)\.([0-9]+)\.([0-9]+)(?:-([0-9A-Za-z.+-]+))?$`)

// version is a Composer version, read from text.
type version struct {
	// text is the version as it was written, like 2.12.0-RC1.
	text string

	// numbers are its major, minor and patch numbers.
	numbers [3]int

	// suffix is what follows the dash, like RC1, or "" for a release.
	suffix string
}

// parseVersion reads text as a version, and returns false for anything
// that is not one, a number too big for an int included.
func parseVersion(text string) (version, bool) {
	match := versionPattern.FindStringSubmatch(text)
	if match == nil {
		return version{}, false
	}

	v := version{text: text, suffix: match[4]}

	for i := range v.numbers {
		n, err := strconv.Atoi(match[i+1])
		if err != nil {
			return version{}, false
		}

		v.numbers[i] = n
	}

	return v, true
}

// compare returns -1, 0 or 1 as v is older than, as old as, or newer than
// other. Two versions compare by their numbers. With the same numbers, a
// version with a suffix is older than one without, and two with a suffix
// are equal: phpv does not rank the pre-releases of one version.
func (v version) compare(other version) int {
	if c := slices.Compare(v.numbers[:], other.numbers[:]); c != 0 {
		return c
	}

	return cmp.Compare(rank(v), rank(other))
}

// rank puts a version with a suffix before the same numbers without one.
func rank(v version) int {
	if v.suffix == "" {
		return 1
	}

	return 0
}

// sameLine reports whether v and other have the same major and minor
// numbers: they belong to the same line of releases, like 2.2.
func (v version) sameLine(other version) bool {
	return v.numbers[0] == other.numbers[0] && v.numbers[1] == other.numbers[1]
}

// known reports whether v was read from a text: the zero version is the
// one that phpv could not read.
func (v version) known() bool {
	return v.text != ""
}

// String returns the text that v was read from.
func (v version) String() string {
	return v.text
}
