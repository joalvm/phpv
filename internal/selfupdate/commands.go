package selfupdate

import (
	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// commands builds the cobra commands of the feature.
type commands struct {
	texts *i18n.Translator
	out   *console.Console

	// service builds the Service when the command runs.
	service func() (*Service, error)
}

// Commands returns phpv self-update, with its texts from texts and its
// result printed through out. service builds the Service when the command
// runs, not before, so the help of phpv needs no phpv folder.
func Commands(texts *i18n.Translator, out *console.Console, service func() (*Service, error)) []*cobra.Command {
	c := commands{texts: texts, out: out, service: service}

	return []*cobra.Command{c.selfUpdate()}
}

// ErrorTable maps the errors of self-update to the code, the message and
// the hint that the user reads. A download whose sum does not match is a
// versions error, which versions.ErrorTable maps, and so is the launcher
// that Windows keeps in use, which composer.ErrorTable maps.
func ErrorTable() console.Table {
	return console.Table{
		console.Typed(func(e *notAReleaseError) console.UserError {
			return userError("not_a_release", []any{e.version})
		}),
		console.Typed(func(e *noReleaseBuildError) console.UserError {
			return userError("no_release_build", []any{e.arch})
		}),
		console.Typed(func(e *inUseError) console.UserError {
			return userError("phpv_in_use", []any{e.path})
		}),
		console.Typed(func(e *folderNotWritableError) console.UserError {
			return userError("folder_not_writable", []any{e.folder})
		}),
		console.Typed(func(e *downloadError) console.UserError {
			return userError("download_failed", []any{e.url})
		}),
	}
}

// userError returns the user error of code, whose message and hint are
// the texts selfupdate.<code> and selfupdate.<code>_hint, formatted with
// messageArgs and hintArgs.
func userError(code string, messageArgs []any, hintArgs ...any) console.UserError {
	return console.UserError{
		Code: code, MessageKey: "selfupdate." + code, MessageArgs: messageArgs,
		HintKey: "selfupdate." + code + "_hint", HintArgs: hintArgs,
	}
}

// noArguments accepts no argument.
func noArguments(cmd *cobra.Command, args []string) error {
	return console.ExactArguments(cmd.CommandPath(), 0, len(args))
}

func (c commands) selfUpdate() *cobra.Command {
	return &cobra.Command{
		Use:   "self-update",
		Short: c.texts.Text("selfupdate.self_update_short"),
		Long:  c.texts.Text("selfupdate.self_update_long"),
		Args:  noArguments,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := c.service()
			if err != nil {
				return err
			}

			result, err := s.Run(cmd.Context())
			if result.launcherErr != nil {
				c.out.Trace("could not copy the new phpv as the Composer launcher: %v", result.launcherErr)
			}

			if result.leftErr != nil {
				c.out.Trace("could not remove a temporary file of the update: %v", result.leftErr)
			}

			if err != nil {
				return err
			}

			return c.report(result)
		},
	}
}

// report prints what phpv self-update did: for a phpv that Scoop or WinGet
// installed, what they run to update it; for the newest release, that it is
// that; after an update, the step of the download, a warning when Composer
// keeps the launcher in use, and DONE with both versions.
func (c commands) report(result Result) error {
	switch {
	case result.Scoop:
		return c.managedBy(result, "selfupdate.scoop", "selfupdate.scoop_next")
	case result.WinGet:
		return c.managedBy(result, "selfupdate.winget", "selfupdate.winget_next", result.wingetPackage)
	case !result.Updated:
		if err := c.out.Done("selfupdate.newest", result.Current); err != nil {
			return err
		}

		return c.out.Document(result)
	}

	if err := c.out.Leader(console.Leader{
		Label: console.Text{Key: "selfupdate.step_download", Args: []any{*result.Latest}},
		Datum: []console.Piece{console.Faint("selfupdate.step_download_datum", c.out.Megabytes(result.size), c.out.Elapsed(result.took))},
		State: console.Done(),
	}); err != nil {
		return err
	}

	if result.launcherLater {
		if err := c.out.Warning("selfupdate.launcher_later"); err != nil {
			return err
		}
	}

	if err := c.out.Done("selfupdate.updated", result.Current, *result.Latest); err != nil {
		return err
	}

	return c.out.Document(result)
}

// managedBy says that a package manager installed phpv, and the command that
// updates it. args are the arguments of that command.
func (c commands) managedBy(result Result, message, next string, args ...any) error {
	if err := c.out.Info(message); err != nil {
		return err
	}

	if err := c.out.Next(next, args...); err != nil {
		return err
	}

	return c.out.Document(result)
}
