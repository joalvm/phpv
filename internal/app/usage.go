package app

import (
	"errors"
	"fmt"
	"slices"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/joalvm/phpv/internal/console"
)

// usageError returns the user error of a bad usage of cmd, with the hint
// to run its --help. cause keeps the English detail for --verbose.
func usageError(cmd *cobra.Command, cause error, messageKey string, messageArgs ...any) *console.UserError {
	return console.UsageError(cmd.CommandPath(), cause, messageKey, messageArgs...)
}

// flagError turns the flag errors of pflag into usage errors. It names
// the flag from the typed error, never from its English text, so the
// message reads in the user's language. A word that is no command of a
// group, typed before a flag that the group does not know, is what the user
// got wrong: pflag stops at the flag, with that word read.
func flagError(cmd *cobra.Command, err error) error {
	if e, ok := errors.AsType[*pflag.NotExistError](err); ok {
		if words := cmd.Flags().Args(); cmd.HasSubCommands() && len(words) > 0 {
			return unknownCommand(cmd, words[0])
		}

		return usageError(cmd, err, "app.unknown_flag", dashed(e.GetSpecifiedName(), e.GetSpecifiedShortnames()))
	}

	if e, ok := errors.AsType[*pflag.ValueRequiredError](err); ok {
		return usageError(cmd, err, "app.flag_needs_value", dashed(e.GetSpecifiedName(), e.GetSpecifiedShortnames()))
	}

	if e, ok := errors.AsType[*pflag.InvalidValueError](err); ok {
		return usageError(cmd, err, "app.invalid_flag_value", e.GetValue(), "--"+e.GetFlag().Name)
	}

	if e, ok := errors.AsType[*pflag.InvalidSyntaxError](err); ok {
		return usageError(cmd, err, "app.unknown_flag", e.GetSpecifiedFlag())
	}

	return err
}

// dashed writes a flag as the user typed it: -x inside a group of
// shorthands, --name otherwise.
func dashed(name, shorthands string) string {
	if shorthands != "" {
		return "-" + name
	}

	return "--" + name
}

// noArgs accepts no argument: an argument to a command without arguments,
// like phpv, names a command it does not have.
func noArgs(cmd *cobra.Command, args []string) error {
	if len(args) == 0 {
		return nil
	}

	return unknownCommand(cmd, args[0])
}

// suggestWithin is how many letters a typed command may be away from a
// command of phpv for the hint of an error to name it.
const suggestWithin = 2

// suggestNear makes cmd and each command below it name the commands that are
// within suggestWithin letters of a word, and not only the ones that start
// with it.
func suggestNear(cmd *cobra.Command) {
	cmd.SuggestionsMinimumDistance = suggestWithin

	for _, sub := range cmd.Commands() {
		suggestNear(sub)
	}
}

// unknownCommand returns the bad usage of cmd for word, a word that is none
// of its commands. Its hint names the command that word is closest to, when
// cobra finds one.
func unknownCommand(cmd *cobra.Command, word string) error {
	cause := fmt.Errorf("%q has no command %q", cmd.CommandPath(), word)
	user := usageError(cmd, cause, "console.unknown_command", cmd.CommandPath(), word)

	return console.DidYouMean(user, cmd.CommandPath(), word, cmd.SuggestionsFor(word))
}

// knownCommand accepts the path of a command of phpv, for help.
func knownCommand(cmd *cobra.Command, args []string) error {
	found, rest, err := cmd.Root().Find(args)
	if err != nil {
		return fmt.Errorf("find the command %v: %w", args, err)
	}

	if len(rest) == 0 {
		return nil
	}

	return unknownCommand(found, rest[0])
}

// oneValidArg accepts exactly one argument, one of cmd.ValidArgs.
func oneValidArg(cmd *cobra.Command, args []string) error {
	if err := console.ExactArguments(cmd.CommandPath(), 1, len(args)); err != nil {
		return err
	}

	if !slices.Contains(cmd.ValidArgs, args[0]) {
		cause := fmt.Errorf("%q does not know %q", cmd.CommandPath(), args[0])

		return usageError(cmd, cause, "app.unknown_shell", args[0])
	}

	return nil
}
