package composer

import (
	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// runGroup is what the composer group runs: it prints its help when no
// word follows it, and reports the word that is none of its commands as a
// bad usage otherwise.
func runGroup(cmd *cobra.Command, args []string) error {
	if err := console.GroupArguments(cmd.CommandPath(), args); err != nil {
		return err
	}

	return cmd.Help()
}

// commands builds the cobra commands of the feature.
type commands struct {
	texts *i18n.Translator
	out   *console.Console

	// service builds the Service when a command runs.
	service func() (*Service, error)
}

// Commands returns the composer group of commands, with phpv composer
// install and update in it. Their texts come from texts and their results go through
// out. service builds the Service of a command when it runs, not before,
// so the help of phpv needs no phpv folder.
func Commands(texts *i18n.Translator, out *console.Console, service func() (*Service, error)) []*cobra.Command {
	c := commands{texts: texts, out: out, service: service}

	group := &cobra.Command{
		Use:   "composer",
		Short: texts.Text("composer.composer_short"),
		Long:  texts.Text("composer.composer_long"),
		RunE:  runGroup,
	}

	group.AddCommand(c.install(), c.update())

	return []*cobra.Command{group}
}

// ErrorTable maps the errors of composer to the code, the message and the
// hint that the user reads. It leaves out the errors of the phpv folder
// and of a download whose sum does not match, which versions.ErrorTable
// maps and reads right for Composer too, and comes after it, so a
// download that fails on a sum reads as that first.
func ErrorTable() console.Table {
	return console.Table{
		console.Sentinel(ErrNotInstalled, userError("composer_not_installed", nil)),
		console.Sentinel(ErrNoActiveVersion, userError("no_active_version", nil)),
		console.Typed(func(e *phpFailedError) console.UserError {
			return userError("php_failed", []any{e.exe})
		}),
		console.Typed(func(e *releasesError) console.UserError {
			return userError("composer_releases_invalid", []any{e.url})
		}),
		console.Typed(func(e *inUseError) console.UserError {
			return userError("composer_in_use", []any{e.path})
		}),
		console.Typed(func(e *downloadError) console.UserError {
			return userError("download_failed", []any{e.url})
		}),
		console.Typed(func(e *projectMissingError) console.UserError {
			return userError("composer_json_missing", []any{e.dir})
		}),
		console.Typed(func(e *projectInvalidError) console.UserError {
			return userError("composer_json_invalid", []any{e.file})
		}),
		console.Typed(func(e *launcherInUseError) console.UserError {
			return userError("launcher_in_use", []any{e.path})
		}),
	}
}

// userError returns the user error of code, whose message and hint are
// the texts composer.<code> and composer.<code>_hint, formatted with
// messageArgs and hintArgs.
func userError(code string, messageArgs []any, hintArgs ...any) console.UserError {
	return console.UserError{
		Code: code, MessageKey: "composer." + code, MessageArgs: messageArgs,
		HintKey: "composer." + code + "_hint", HintArgs: hintArgs,
	}
}

// noArguments accepts no argument.
func noArguments(cmd *cobra.Command, args []string) error {
	return console.ExactArguments(cmd.CommandPath(), 0, len(args))
}

// install returns phpv composer install, which downloads composer.phar
// when it is missing and says so when it is there.
func (c commands) install() *cobra.Command {
	return &cobra.Command{
		Use:   "install",
		Short: c.texts.Text("composer.composer_install_short"),
		Long:  c.texts.Text("composer.composer_install_long"),
		Args:  noArguments,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := c.service()
			if err != nil {
				return err
			}

			result, err := s.Install(cmd.Context(), c.announceDownload)
			if err != nil {
				return err
			}

			return c.out.Print(c.installText(result), result)
		},
	}
}

// announceDownload tells on stderr which URL phpv downloads, before the
// download starts.
func (c commands) announceDownload(url string) error {
	return c.out.Warn(c.texts.Text("composer.downloading", url))
}

// installText returns what phpv composer install prints on stdout: the
// release it installed and the path of composer.phar, or the path of the
// composer.phar that was there with the phpv composer update that brings
// its newest release.
func (c commands) installText(result InstallResult) string {
	if result.AlreadyInstalled {
		return c.texts.Text("composer.install_present", result.Path)
	}

	return c.texts.Text("composer.install_done", result.Version, result.Path)
}

// update returns phpv composer update, which brings composer.phar to the
// newest release of its line when that release is newer.
func (c commands) update() *cobra.Command {
	return &cobra.Command{
		Use:   "update",
		Short: c.texts.Text("composer.composer_update_short"),
		Long:  c.texts.Text("composer.composer_update_long"),
		Args:  noArguments,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := c.service()
			if err != nil {
				return err
			}

			result, err := s.Update(cmd.Context(), c.announceDownload)
			if err != nil {
				return err
			}

			return c.out.Print(c.updateText(result), result)
		},
	}
}

// updateText returns what phpv composer update prints on stdout: the
// version that replaced the one before it, the version that replaced a
// composer.phar that phpv could not read, or the version that was the
// newest of its line already.
func (c commands) updateText(result UpdateResult) string {
	switch {
	case result.Updated && result.From == "":
		return c.texts.Text("composer.update_replaced", result.To)
	case result.Updated:
		return c.texts.Text("composer.update_done", result.From, result.To)
	default:
		return c.texts.Text("composer.up_to_date", result.From)
	}
}
