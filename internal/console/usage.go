package console

import "fmt"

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

// MostArguments returns nil when command, given got arguments, takes at
// most most, and the bad usage of command otherwise.
func MostArguments(command string, most, got int) error {
	if got <= most {
		return nil
	}

	cause := fmt.Errorf("%s takes at most %d arguments, got %d", command, most, got)

	return UsageError(command, cause, "console.many_arguments", command, most)
}
