package composer

import (
	"math"
	"regexp"
	"strconv"
	"strings"
)

var (
	// constraintVersion is a version of one to three numbers, with a v
	// before it, a stability suffix like -RC1 or b2 after it, and -dev at
	// its end. Its groups are the three numbers, the name of the suffix, the
	// numbers of the suffix, and the dev.
	constraintVersion = regexp.MustCompile(`^v?([0-9]+)(?:\.([0-9]+))?(?:\.([0-9]+))?` +
		`(?:[._-]?(?i:(alpha|beta|rc|a|b))((?:[.-]?[0-9]+)*))?(?:[.-]?(?i:(dev)))?$`)
	matchAllTerm = regexp.MustCompile(`^v?[xX*](\.[xX*])*$`)
	wildcardTerm = regexp.MustCompile(`^v?([0-9]+)(?:\.([0-9]+))?(?:\.([0-9]+))?(?:\.[xX*])+$`)
)

// maxFirstDigits is how many digits the first number of a version may have:
// Composer reads a longer one as a date, not as a version.
const maxFirstDigits = 5

// readVersion is a version that a constraint names.
type readVersion struct {
	numbers [3]int

	// count is how many numbers the text names, from 1 to 3: the missing
	// ones are 0 in numbers.
	count int

	// prerelease says that the text has a stability suffix or -dev.
	prerelease bool
}

// readTerm reads a term of a constraint, the part of it that is none of the
// separators: a form of the table of constraints of terminal.md.
func readTerm(term string) ([]bound, bool) {
	term, flagged := splitFlag(term)

	switch {
	case matchAllTerm.MatchString(term):
		return []bound{{how: anyVersion}}, true
	case strings.HasPrefix(term, "^"):
		return readCaret(term[1:])
	case strings.HasPrefix(term, "~"):
		return readTilde(term[1:])
	case wildcardTerm.MatchString(term):
		return readWildcard(term)
	case strings.Contains(term, " - "):
		return readRange(term)
	}

	return readComparison(term, flagged)
}

// splitFlag cuts the flag @dev, @alpha, @beta, @RC or @stable off the end of
// a term that has no space, as Composer does, and says whether the flag puts
// the version below its release. In a term with a space the @ stays, and no
// version has it; a flag alone leaves no version, and Composer reads it as *,
// which phpv does not.
func splitFlag(term string) (string, bool) {
	at := strings.LastIndexByte(term, '@')
	if at < 0 || strings.Contains(term, " ") {
		return term, false
	}

	switch strings.ToLower(term[at+1:]) {
	case "stable":
		return term[:at], false
	case "dev", "alpha", "beta", "rc":
		return term[:at], true
	}

	return term, false
}

// readComparison reads an optional comparison, spaces, and a version. A
// flag puts the version below its release for every comparison but equality,
// which Composer takes as a version alone.
func readComparison(term string, flagged bool) ([]bound, bool) {
	how, rest := splitComparison(term)

	v, ok := readConstraintVersion(strings.TrimLeft(rest, " "))
	if !ok {
		return nil, false
	}

	return []bound{{
		how:        how,
		numbers:    v.numbers,
		prerelease: v.prerelease || (flagged && how != equalTo),
	}}, true
}

// splitComparison cuts the comparison off the start of term. A term with
// none is a version alone, which is equality.
func splitComparison(term string) (comparison, string) {
	for _, candidate := range [...]struct {
		text string
		how  comparison
	}{
		{"<>", differentFrom}, {"!=", differentFrom}, {">=", atLeast}, {">", above},
		{"<=", atMost}, {"<", below}, {"==", equalTo}, {"=", equalTo},
	} {
		if rest, found := strings.CutPrefix(term, candidate.text); found {
			return candidate.how, rest
		}
	}

	return equalTo, term
}

// readCaret reads what follows ^: every version from it up to the next of
// its first number that is not 0.
func readCaret(text string) ([]bound, bool) {
	v, ok := readConstraintVersion(text)
	if !ok {
		return nil, false
	}

	position := 1

	if v.numbers[0] == 0 && v.count > 1 {
		position = 2

		if v.numbers[1] == 0 && v.count > 2 {
			position = 3
		}
	}

	return span(v.numbers, raised(v.numbers, position)), true
}

// readTilde reads what follows ~: every version from it up to the next of
// the number before its last, or of the first.
func readTilde(text string) ([]bound, bool) {
	v, ok := readConstraintVersion(text)
	if !ok {
		return nil, false
	}

	return span(v.numbers, raised(v.numbers, max(1, v.count-1))), true
}

// readWildcard reads a version that ends with .* or .x: every version that
// starts with its numbers.
func readWildcard(term string) ([]bound, bool) {
	numbers, count, ok := readNumbers(wildcardTerm.FindStringSubmatch(term)[1:])
	if !ok {
		return nil, false
	}

	return span(numbers, raised(numbers, count)), true
}

// readRange reads from - to: every version from the first, up to the second
// when it names a patch or a suffix, and up to the next of what it names
// otherwise.
func readRange(term string) ([]bound, bool) {
	from, to, _ := strings.Cut(term, " - ")

	start, ok := readConstraintVersion(from)
	if !ok {
		return nil, false
	}

	end, ok := readConstraintVersion(to)
	if !ok {
		return nil, false
	}

	lowest := bound{how: atLeast, numbers: start.numbers}

	if end.prerelease || end.count == 3 {
		return []bound{lowest, {how: atMost, numbers: end.numbers, prerelease: end.prerelease}}, true
	}

	return []bound{lowest, {how: below, numbers: raised(end.numbers, end.count)}}, true
}

// span returns the bounds of every version from low up to, and not with,
// high.
func span(low, high [3]int) []bound {
	return []bound{
		{how: atLeast, numbers: low},
		{how: below, numbers: high},
	}
}

// raised returns numbers up to position, counted from 1, with that one
// number one higher and the numbers after it 0.
func raised(numbers [3]int, position int) [3]int {
	var out [3]int

	copy(out[:position], numbers[:position])
	out[position-1]++

	return out
}

// readConstraintVersion reads text as one version that a constraint names.
func readConstraintVersion(text string) (readVersion, bool) {
	match := constraintVersion.FindStringSubmatch(text)
	if match == nil {
		return readVersion{}, false
	}

	numbers, count, ok := readNumbers(match[1:4])
	if !ok {
		return readVersion{}, false
	}

	return readVersion{numbers: numbers, count: count, prerelease: match[4] != "" || match[6] != ""}, true
}

// readNumbers reads the digits of the numbers of a version, in order, which
// are empty from the second on when the version names fewer than three. It
// returns the numbers and how many of them the version names.
func readNumbers(digits []string) ([3]int, int, bool) {
	var numbers [3]int

	count := 0

	for i, text := range digits {
		if text == "" {
			continue
		}

		number, ok := readNumber(text)
		if !ok || i == 0 && len(text) > maxFirstDigits {
			return [3]int{}, 0, false
		}

		numbers[i] = number
		count++
	}

	return numbers, count, true
}

// readNumber reads a number of a version as Composer does, or says that
// phpv leaves the version to Composer: with a zero before its digits, or
// not below the biggest int, so that one more is still an int.
func readNumber(digits string) (int, bool) {
	if len(digits) > 1 && digits[0] == '0' {
		return 0, false
	}

	number, err := strconv.Atoi(digits)
	if err != nil || number == math.MaxInt {
		return 0, false
	}

	return number, true
}
