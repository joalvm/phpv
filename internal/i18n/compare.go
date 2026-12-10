package i18n

import (
	"maps"
	"regexp"
	"slices"
)

// verbPattern finds %% and every verb of a format text, with its explicit
// argument index, like %[2]s, when it has one.
var verbPattern = regexp.MustCompile(`%(?:%|(?:\[([1-9][0-9]?)\])?[-+# 0]*[0-9]*(?:\.[0-9]+)?([a-zA-Z]))`)

// Problem says how the two catalogs of a pair disagree on one key.
type Problem string

// The problems Compare reports.
const (
	MissingInEnglish Problem = "missing in the English catalog"
	MissingInSpanish Problem = "missing in the Spanish catalog"
	ArgumentsDiffer  Problem = "the texts take different arguments"
)

// Mismatch is one key on which the two catalogs of a pair disagree.
type Mismatch struct {
	Key     string
	Problem Problem
}

// Compare reports every key that one catalog of pair has and the other
// lacks, and every key whose two texts take different arguments. A text
// may reorder its arguments with explicit indexes, like %[2]s, as long
// as each argument keeps its verb.
func Compare(pair Pair) []Mismatch {
	var mismatches []Mismatch

	for _, key := range allKeys(pair) {
		english, inEnglish := pair.EN[key]
		spanish, inSpanish := pair.ES[key]

		switch {
		case !inEnglish:
			mismatches = append(mismatches, Mismatch{Key: key, Problem: MissingInEnglish})
		case !inSpanish:
			mismatches = append(mismatches, Mismatch{Key: key, Problem: MissingInSpanish})
		case !maps.Equal(arguments(english), arguments(spanish)):
			mismatches = append(mismatches, Mismatch{Key: key, Problem: ArgumentsDiffer})
		}
	}

	return mismatches
}

func allKeys(pair Pair) []string {
	keys := slices.Collect(maps.Keys(pair.EN))

	for key := range pair.ES {
		if _, found := pair.EN[key]; !found {
			keys = append(keys, key)
		}
	}

	slices.Sort(keys)

	return keys
}

// arguments maps the position of each argument a format text reads to
// its verb. After an explicit index, the next verb reads the argument
// that follows it, as in fmt.
func arguments(text string) map[int]string {
	args := map[int]string{}
	next := 0

	for _, match := range verbPattern.FindAllStringSubmatch(text, -1) {
		if match[0] == "%%" {
			continue
		}

		if match[1] != "" {
			next = argumentIndex(match[1]) - 1
		}

		args[next] = match[2]
		next++
	}

	return args
}

// argumentIndex reads the one or two digits that verbPattern admits in an
// explicit index.
func argumentIndex(digits string) int {
	index := 0
	for _, digit := range digits {
		index = index*10 + int(digit-'0')
	}

	return index
}
