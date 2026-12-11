package setup

import (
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
				return err
			}

			return c.out.Print(strings.Join(c.lines(result), "\n"), result)
		},
	}
}

// lines returns what phpv setup tells the user, one line per step that has
// something to say, and last, that open terminals keep the old PATH.
func (c commands) lines(result Result) []string {
	lines := []string{c.pathLine(result.Path)}

	if result.PhpvHome.Saved {
		lines = append(lines, c.texts.Text("setup.home_saved", result.PhpvHome.Value))
	}

	lines = append(lines, c.launcherLine(result.Launcher))
	lines = append(lines, c.migrationLines(result)...)

	for _, path := range result.OtherPHP {
		lines = append(lines, c.texts.Text("setup.other_php", path))
	}

	return append(lines, c.texts.Text("setup.new_terminal"))
}

// pathLine says which folders went into the user PATH, or that it had them.
func (c commands) pathLine(path PathResult) string {
	if len(path.Added) == 0 {
		return c.texts.Text("setup.path_unchanged")
	}

	return c.texts.Text("setup.path_added", strings.Join(path.Added, ", "))
}

// launcherLine says whether the run copied the launcher of Composer.
func (c commands) launcherLine(launcher LauncherResult) string {
	if launcher.Copied {
		return c.texts.Text("setup.launcher_copied", launcher.Path)
	}

	return c.texts.Text("setup.launcher_unchanged", launcher.Path)
}

// migrationLines says what the migration of a PowerShell phpv installation
// did, one line for each thing it changed: the versions whose php.ini moved
// into layers, the names that went to the global layer, the entries that
// left the user PATH, the old launchers it deleted, and last, the folder of
// the old script. A run that migrated nothing has no line.
func (c commands) migrationLines(result Result) []string {
	migration := result.Migration
	if migration == nil {
		return nil
	}

	var lines []string

	for _, version := range migration.Versions {
		backup := ""
		if version.Backup != nil {
			backup = *version.Backup
		}

		lines = append(lines, c.texts.Text("setup.migrated_version", version.Version, backup))
		lines = append(lines, c.leftOutLines(version)...)
	}

	if names := changedNames(migration.Global); names != "" {
		lines = append(lines, c.texts.Text("setup.migrated_global", names))
	}

	if len(result.Path.Removed) > 0 {
		lines = append(lines, c.texts.Text("setup.path_removed", strings.Join(result.Path.Removed, ", ")))
	}

	if len(migration.Deleted) > 0 {
		lines = append(lines, c.texts.Text("setup.old_launchers_deleted", strings.Join(migration.Deleted, ", ")))
	}

	if migration.OldScript != nil {
		lines = append(lines, c.texts.Text("setup.old_script", *migration.OldScript))
	}

	if len(migration.OldFiles) == 2 {
		lines = append(lines, c.texts.Text("setup.old_files", migration.OldFiles[0], migration.OldFiles[1]))
	}

	return lines
}

// leftOutLines names each entry of the php.ini of a version that the
// import left out of the layers, with its reason, as phpv ini import does.
// extension_dir has no line: every PowerShell php.ini sets it, and phpv sets
// it itself.
func (c commands) leftOutLines(version phpini.ImportedVersion) []string {
	var lines []string

	for _, out := range version.LeftOut {
		if out.Reason == phpini.LeftOutReserved {
			continue
		}

		lines = append(lines, c.texts.Text("setup.left_out_"+string(out.Reason), version.Version, out.Name))
	}

	return lines
}

// changedNames returns the names of changes, separated by commas.
func changedNames(changes []phpini.ChangedName) string {
	names := make([]string, len(changes))
	for i, change := range changes {
		names[i] = change.Name
	}

	return strings.Join(names, ", ")
}
