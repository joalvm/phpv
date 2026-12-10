package app

import (
	"errors"
	"fmt"
	"slices"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/joalvm/phpv/internal/console"
)

// codeUsage is the code of every bad usage, in --json output.
const codeUsage = "usage"

// usageError returns the user error of a bad usage of cmd, with the hint
// to run its --help. cause keeps the English detail for --verbose.
func usageError(cmd *cobra.Command, cause error, messageKey string, messageArgs ...any) *console.UserError {
	return &console.UserError{
		Code:        codeUsage,
		MessageKey:  messageKey,
		MessageArgs: messageArgs,
		HintKey:     "app.usage_hint",
		HintArgs:    []any{cmd.CommandPath()},
		BadUsage:    true,
		Cause:       cause,
	}
}

// flagError turns the flag errors of pflag into usage errors. It names
// the flag from the typed error, never from its English text, so the
// message reads in the user's language.
func flagError(cmd *cobra.Command, err error) error {
	if e, ok := errors.AsType[*pflag.NotExistError](err); ok {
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

	cause := fmt.Errorf("%q has no command %q", cmd.CommandPath(), args[0])

	return usageError(cmd, cause, "app.unknown_command", args[0])
}

// knownCommand accepts the path of a command of phpv, for help.
func knownCommand(cmd *cobra.Command, args []string) error {
	_, rest, err := cmd.Root().Find(args)
	if err != nil {
		return fmt.Errorf("find the command %v: %w", args, err)
	}

	if len(rest) == 0 {
		return nil
	}

	cause := fmt.Errorf("%q has no command %q", cmd.Root().CommandPath(), rest[0])

	return usageError(cmd, cause, "app.unknown_command", rest[0])
}

// oneValidArg accepts exactly one argument, one of cmd.ValidArgs.
func oneValidArg(cmd *cobra.Command, args []string) error {
	if len(args) != 1 {
		cause := fmt.Errorf("%q takes 1 argument, got %d", cmd.CommandPath(), len(args))

		return usageError(cmd, cause, "app.wrong_arguments", cmd.CommandPath(), 1)
	}

	if !slices.Contains(cmd.ValidArgs, args[0]) {
		cause := fmt.Errorf("%q does not know %q", cmd.CommandPath(), args[0])

		return usageError(cmd, cause, "app.unknown_shell", args[0])
	}

	return nil
}
