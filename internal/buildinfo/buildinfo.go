// Package buildinfo owns phpv's own version, as the build stamped it, and
// the rule of a release. phpv --version, the refresh of the Composer
// launcher and phpv self-update all read the version and apply the rule
// from here, so no two of them can disagree on what a release is.
package buildinfo

import (
	"cmp"
	"regexp"
	"runtime/debug"
	"strings"
)

// devel is what a build that carries no version reports, as go build
// itself writes it for the main module.
const devel = "(devel)"

// release matches a release of phpv, like v0.1.0: a v and three numbers
// that SemVer writes with no leading zero. The version of a build that is
// no release, like (devel) or a pseudo-version, never matches. Go's regular
// expressions match \d against ASCII digits only.
var release = regexp.MustCompile(`^v(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)$`)

// Version returns the version of this phpv, which phpv --version prints:
// the tag when go build ran from one, a pseudo-version for a commit that no
// tag names, and (devel) when the build carries none, as a test binary does.
// It never returns an empty string.
func Version() string {
	info, _ := debug.ReadBuildInfo()

	return stamped(info)
}

// stamped returns the main module's version of info, or (devel) when info is
// nil, as for a binary with no build info, or its build stamped no version.
func stamped(info *debug.BuildInfo) string {
	if info == nil || info.Main.Version == "" {
		return devel
	}

	return info.Main.Version
}

// IsRelease reports whether v is exactly vMAJOR.MINOR.PATCH, the form that
// phpv --version prints in a build from a tag.
func IsRelease(v string) bool {
	return release.MatchString(v)
}

// Newer reports whether release a is later than release b, comparing major,
// minor and patch as numbers, so v0.10.0 is later than v0.9.0. It is false
// when either one is not a release, and for two equal releases.
func Newer(a, b string) bool {
	left := release.FindStringSubmatch(a)
	right := release.FindStringSubmatch(b)

	if left == nil || right == nil {
		return false
	}

	for i := 1; i < len(left); i++ {
		if order := compareNumbers(left[i], right[i]); order != 0 {
			return order > 0
		}
	}

	return false
}

// compareNumbers orders two numbers written in digits, with no leading zero,
// as -1, 0 or 1. A longer number is greater and, among numbers of one
// length, the text order is the number order, so no number overflows.
func compareNumbers(a, b string) int {
	return cmp.Or(cmp.Compare(len(a), len(b)), strings.Compare(a, b))
}
