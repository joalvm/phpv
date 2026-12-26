package setup

import (
	"errors"
	"strings"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// commands builds the cobra commands of the feature.
type commands struct {
	texts *i18n.Translator
	out   *console.Console

	// service builds the Service when the command runs.
	service func() (*Service, error)
}

// Commands returns phpv setup, with its texts from texts and its result
// printed through out. service builds the Service when the command runs,
// not before, so the help of phpv needs no phpv folder.
func Commands(texts *i18n.Translator, out *console.Console, service func() (*Service, error)) []*cobra.Command {
	c := commands{texts: texts, out: out, service: service}

	return []*cobra.Command{c.setup()}
}

// ErrorTable maps the errors of setup to the code, the message and the hint
// that the user reads. The launcher that Windows keeps in use is a
// composer error, which composer.ErrorTable maps.
func ErrorTable() console.Table {
	return console.Table{
		console.Typed(func(e *userEnvError) console.UserError {
			return userError("user_env_failed", []any{e.value})
		}),
		console.Typed(func(e *editedError) console.UserError {
			return userError("php_ini_edited", []any{strings.Join(e.versions(), ", ")})
		}),
	}
}

// userError returns the user error of code, whose message and hint are
// the texts setup.<code> and setup.<code>_hint, formatted with
// messageArgs and hintArgs.
func userError(code string, messageArgs []any, hintArgs ...any) console.UserError {
	return console.UserError{
		Code: code, MessageKey: "setup." + code, MessageArgs: messageArgs,
		HintKey: "setup." + code + "_hint", HintArgs: hintArgs,
	}
}

// noArguments accepts no argument.
func noArguments(cmd *cobra.Command, args []string) error {
	return console.ExactArguments(cmd.CommandPath(), 0, len(args))
}

func (c commands) setup() *cobra.Command {
	return &cobra.Command{
		Use:   "setup",
		Short: c.texts.Text("setup.setup_short"),
		Long:  c.texts.Text("setup.setup_long"),
		Args:  noArguments,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := c.service()
			if err != nil {
				return err
			}

			result, err := s.Run(cmd.Context())
			if result.announceErr != nil {
				c.out.Trace("could not announce the change of the user environment: %v", result.announceErr)
			}

			if err != nil {
				return c.failed(result, err)
			}

			return c.print(result)
		},
	}
}

// failed ends a run that err stopped. A migration that left a php.ini
// unreplaced still has its result, so with --json the document says why for
// each version of it.
func (c commands) failed(result Result, err error) error {
	if _, renamed := errors.AsType[*phpini.RenameError](err); !renamed || result.Migration == nil {
		return err
	}

	phpini.DiagnoseImported(c.out, err, result.Migration.Versions)

	return c.out.Incomplete(result, err)
}
