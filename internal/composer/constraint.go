package composer

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/phpbuild"
)

// ErrUnknownConstraint reports a constraint that phpv cannot read: Composer
// refuses it, or reads it in a way that phpv does not. It says nothing about
// whether a version meets the constraint: Composer has the last word.
var ErrUnknownConstraint = errors.New("phpv cannot read the constraint")

// alternativeSeparator is the || or | between the alternatives of a
// constraint, with the spaces around it.
var alternativeSeparator = regexp.MustCompile(` *\|\|? *`)

// Constraint is a constraint of Composer on the version of PHP, like
// ^8.1 || ^9.0, read by ParseConstraint. The zero Constraint allows no
// version.
type Constraint struct {
	// alternatives are the ways to meet it: a version meets the constraint
	// when it meets every bound of one of them.
	alternatives [][]bound
}

// comparison is how a bound compares a version with its own numbers.
type comparison int

const (
	anyVersion comparison = iota
	equalTo
	differentFrom
	below
	atMost
	above
	atLeast
)

// bound is one comparison of a constraint, like the >=8.1 of >=8.1 <8.3.
type bound struct {
	how     comparison
	numbers [3]int

	// prerelease says that the bound is a pre-release of its numbers, which
	// Composer puts below the release of the same numbers: a version of PHP
	// is a release, so it is above it. Only equal, different, above and at
	// most tell a pre-release from a release of the same numbers. For < and
	// >=, and for the ends of a ^, a ~, a wildcard and a range, which Composer
	// does write as pre-releases, the answer is the same, so it stays unset.
	prerelease bool
}

// ParseConstraint reads text as Composer reads a constraint on PHP, in the
// forms of the table of constraints of terminal.md. It returns an error that
// wraps ErrUnknownConstraint for text that Composer refuses and for text that
// it reads in a way that phpv does not: a version of four numbers, a branch,
// an alias, a number of more than five digits in the first place or too big
// for an int in the others, and any character outside printable ASCII.
func ParseConstraint(text string) (Constraint, error) {
	alternatives, ok := readAlternatives(text)
	if !ok {
		return Constraint{}, fmt.Errorf("%w: %q", ErrUnknownConstraint, text)
	}

	return Constraint{alternatives: alternatives}, nil
}

// Allows reports whether v meets the constraint.
func (c Constraint) Allows(v phpbuild.Version) bool {
	return c.allowsNumbers([4]int{v.Major, v.Minor, v.Patch})
}

// allowsNumbers reports whether the version of numbers meets the constraint.
func (c Constraint) allowsNumbers(numbers [4]int) bool {
	return slices.ContainsFunc(c.alternatives, func(bounds []bound) bool {
		return !slices.ContainsFunc(bounds, func(b bound) bool { return !b.allows(numbers) })
	})
}

// allows reports whether the version of numbers meets the bound, which names
// three of them: its fourth is 0.
func (b bound) allows(numbers [4]int) bool {
	order := slices.Compare(numbers[:], []int{b.numbers[0], b.numbers[1], b.numbers[2], 0})

	if order == 0 && b.prerelease {
		order = 1
	}

	switch b.how {
	case anyVersion:
		return true
	case equalTo:
		return order == 0
	case differentFrom:
		return order != 0
	case below:
		return order < 0
	case atMost:
		return order <= 0
	case above:
		return order > 0
	case atLeast:
		return order >= 0
	}

	return false
}

// readAlternatives reads the alternatives of text, which Composer splits at
// each || or |, after it trims the spaces around the whole text.
func readAlternatives(text string) ([][]bound, bool) {
	var alternatives [][]bound

	for _, group := range alternativeSeparator.Split(strings.Trim(text, " "), -1) {
		bounds, ok := readGroup(group)
		if !ok {
			return nil, false
		}

		alternatives = append(alternatives, bounds)
	}

	return alternatives, true
}

// readGroup reads the terms of group, which a version must all meet.
func readGroup(group string) ([]bound, bool) {
	terms, ok := splitTerms(group)
	if !ok {
		return nil, false
	}

	var bounds []bound

	for _, term := range terms {
		read, ok := readTerm(term)
		if !ok {
			return nil, false
		}

		bounds = append(bounds, read...)
	}

	return bounds, true
}

// splitTerms splits group at each run of spaces and commas that Composer
// splits at. A run with two commas, one at the start or one at the end gives
// no terms, because Composer reads none of them.
func splitTerms(group string) ([]string, bool) {
	var terms []string

	start := 0

	for i := 0; i < len(group); {
		if !isSeparator(group[i]) {
			i++

			continue
		}

		end := i
		for end < len(group) && isSeparator(group[end]) {
			end++
		}

		if i == 0 || end == len(group) || strings.Count(group[i:end], ",") > 1 {
			return nil, false
		}

		if !staysInTerm(group[i-1], group[end]) {
			terms = append(terms, group[start:i])
			start = end
		}

		i = end
	}

	return append(terms, group[start:]), true
}

// staysInTerm reports whether a gap between two characters is inside a term:
// after a comparison, like the space of >= 8.1, and beside the hyphen of a
// range, like the spaces of 8.1 - 8.3. A gap beside a hyphen that is not a
// single space makes no range, and readTerm refuses the term that holds it.
func staysInTerm(before, after byte) bool {
	return strings.IndexByte("=<>", before) >= 0 || before == '-' || after == '-'
}

// isSeparator reports whether c separates two terms.
func isSeparator(c byte) bool {
	return c == ' ' || c == ','
}
