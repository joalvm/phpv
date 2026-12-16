package console

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
)

// CodeUsage is the code of every bad usage, in --json output.
const CodeUsage = "usage"

// usageHintKey is the text of the hint of every bad usage: it takes the
// command that prints the help, like phpv ext enable --help.
const usageHintKey = "console.usage_hint"

// UsageError returns the bad usage of command, with the hint to run its
// --help. command is the full path, like phpv ext enable. messageKey is
// the text of the message, which takes messageArgs. cause keeps the
// English detail for --verbose.
func UsageError(command string, cause error, messageKey string, messageArgs ...any) *UserError {
	return &UserError{
		Code:        CodeUsage,
		MessageKey:  messageKey,
		MessageArgs: messageArgs,
		HintKey:     usageHintKey,
		HintArgs:    []any{command + " --help"},
		BadUsage:    true,
		Cause:       cause,
	}
}

// didYouMeanKey is the text of the hint of a word that is close to a command
// of the one it follows: it takes that command, like phpv install.
const didYouMeanKey = "console.did_you_mean"

// DidYouMean returns user, the bad usage of command for word, with the hint
// changed to name the one of closest, the commands that are close to word,
// that is nearest to it, like phpv install. An empty word has no close
// command, and user keeps its hint when closest is empty.
func DidYouMean(user *UserError, command, word string, closest []string) *UserError {
	if word == "" || len(closest) == 0 {
		return user
	}

	nearest := slices.MinFunc(closest, func(a, b string) int {
		return cmp.Compare(distance(word, a), distance(word, b))
	})

	user.HintKey = didYouMeanKey
	user.HintArgs = []any{command + " " + nearest}

	return user
}

// distance returns how many letters of a must change, or go, or come, to make
// b, the same whatever the case.
func distance(a, b string) int {
	target := []rune(strings.ToLower(b))
	previous := make([]int, len(target)+1)

	for j := range previous {
		previous[j] = j
	}

	for _, letter := range strings.ToLower(a) {
		row := make([]int, 0, len(previous))
		row = append(row, previous[0]+1)

		for j, other := range target {
			cost := 1
			if letter == other {
				cost = 0
			}

			row = append(row, min(previous[j]+cost, previous[j+1]+1, row[j]+1))
		}

		previous = row
	}

	return previous[len(target)]
}

// ExactArguments returns nil when command, given got arguments, takes
// exactly want, and the bad usage of command otherwise.
func ExactArguments(command string, want, got int) error {
	if got == want {
		return nil
	}

	cause := fmt.Errorf("%s takes %d arguments, got %d", command, want, got)

	return UsageError(command, cause, "console.wrong_arguments", command, want)
}

// LeastArguments returns nil when command, given got arguments, takes at
// least least, and the bad usage of command otherwise.
func LeastArguments(command string, least, got int) error {
	if got >= least {
		return nil
	}

	cause := fmt.Errorf("%s takes at least %d arguments, got %d", command, least, got)

	return UsageError(command, cause, "console.few_arguments", command, least)
}

// GroupArguments returns nil when args, the words that follow the command
// that groups other commands, like phpv ext, are none, and the bad usage
// of command for the first word otherwise: the word is none of its
// commands, since cobra took each word that is one. closest gives the
// commands that are close to a word, for the hint. Such a command prints
// its help when it runs alone.
func GroupArguments(command string, args []string, closest func(word string) []string) error {
	if len(args) == 0 {
		return nil
	}

	cause := fmt.Errorf("%q has no command %q", command, args[0])
	user := UsageError(command, cause, "console.unknown_command", command, args[0])

	return DidYouMean(user, command, args[0], closest(args[0]))
}

// MostArguments returns nil when command, given got arguments, takes at
// most most, and the bad usage of command otherwise.
func MostArguments(command string, most, got int) error {
	if got <= most {
		return nil
	}

	cause := fmt.Errorf("%s takes at most %d arguments, got %d", command, most, got)

	return UsageError(command, cause, "console.many_arguments", command, most)
}
