package composer

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
)

// packageVersionPattern matches the version of a package of the platform: one
// to four numbers of up to nine digits, with a v before them or not, and a
// stability suffix like -dev or RC1 after them or not. Its groups are the four
// numbers and the suffix.
var packageVersionPattern = regexp.MustCompile(`^v?([0-9]{1,9})(?:\.([0-9]{1,9}))?(?:\.([0-9]{1,9}))?` +
	`(?:\.([0-9]{1,9}))?((?:[._-]?(?i:alpha|beta|rc|a|b)(?:[.-]?[0-9]+)*)?(?:[.-]?(?i:dev))?)$`)

// PackageVersion is the version of an extension, a library or an API of the
// platform, as Composer lists it: the version of ext-dom is 20031129, and the
// one of ext-mysqlnd is 0.
type PackageVersion struct {
	// text is the version as Composer wrote it.
	text string

	// numbers are its numbers, where a missing one is 0.
	numbers [4]int

	// unstable says that it has a stability suffix. phpv does not rank those,
	// so only * takes it.
	unstable bool
}

// ParsePackageVersion reads text as the version of a package of the platform,
// and returns an error that wraps errPackageVersion for any other text.
func ParsePackageVersion(text string) (PackageVersion, error) {
	match := packageVersionPattern.FindStringSubmatch(text)
	if match == nil {
		return PackageVersion{}, fmt.Errorf("%w: %q", errPackageVersion, text)
	}

	v := PackageVersion{text: text, unstable: match[5] != ""}

	for i := range v.numbers {
		if match[i+1] == "" {
			continue
		}

		number, err := strconv.Atoi(match[i+1])
		if err != nil {
			return PackageVersion{}, fmt.Errorf("%w: %q: %w", errPackageVersion, text, err)
		}

		v.numbers[i] = number
	}

	return v, nil
}

// String returns the text that v was read from.
func (v PackageVersion) String() string {
	return v.text
}

// AllowsPackage reports whether v meets the constraint. known is false for a
// pre-release, which only * takes for sure: against any other constraint phpv
// does not answer.
func (c Constraint) AllowsPackage(v PackageVersion) (allowed, known bool) {
	switch {
	case !v.unstable:
		return c.allowsNumbers(v.numbers), true
	case c.allowsAnyVersion():
		return true, true
	default:
		return false, false
	}
}

// allowsAnyVersion reports whether an alternative of the constraint takes
// every version, as * does.
func (c Constraint) allowsAnyVersion() bool {
	return slices.ContainsFunc(c.alternatives, func(bounds []bound) bool {
		return !slices.ContainsFunc(bounds, func(b bound) bool { return b.how != anyVersion })
	})
}
