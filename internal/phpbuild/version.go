package phpbuild

import (
	"cmp"
	"fmt"
	"regexp"
	"strconv"
)

var versionPattern = regexp.MustCompile(`^(\d+)\.(\d+)\.(\d+)$`)

// Version is a patch release of PHP, like 8.5.13. Its parts are numbers,
// so 8.5.13 is newer than 8.5.9.
type Version struct {
	Major int
	Minor int
	Patch int
}

// ParseVersion parses a patch release written as PHP writes it, like
// 8.5.13.
func ParseVersion(text string) (Version, error) {
	parts := versionPattern.FindStringSubmatch(text)
	if parts == nil {
		return Version{}, fmt.Errorf("parse the PHP version %q: want a patch release like 8.5.13", text)
	}

	var numbers [3]int

	for i, part := range parts[1:] {
		number, err := strconv.Atoi(part)
		if err != nil {
			return Version{}, fmt.Errorf("parse the PHP version %q: %w", text, err)
		}

		numbers[i] = number
	}

	return Version{Major: numbers[0], Minor: numbers[1], Patch: numbers[2]}, nil
}

// String returns the version as PHP writes it, like 8.5.13.
func (v Version) String() string {
	return fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
}

// Compare returns -1 when v is older than other, 0 when both are the same
// release, and +1 when v is newer.
func (v Version) Compare(other Version) int {
	return cmp.Or(
		cmp.Compare(v.Major, other.Major),
		cmp.Compare(v.Minor, other.Minor),
		cmp.Compare(v.Patch, other.Patch),
	)
}
