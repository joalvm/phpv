package phpini

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform"
)

// The flags that the commands of phpini share.
const (
	// flagPHP picks the layer of a minor version, in place of the global
	// layer.
	flagPHP = "php"
	// flagForce overwrites a php.ini edited by hand.
	flagForce = "force"
	// flagDryRun writes nothing and says what the command would change.
	flagDryRun = "dry-run"
)

// runGroup is what a group of commands, ext or ini, runs: it prints its
// help when no word follows it, and reports the word that is none of its
// commands as a bad usage otherwise.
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
	// getwd returns the working folder, where phpv ext sync looks for the
	// files of a Composer project.
	getwd func() (string, error)
}

// Commands returns the groups of commands that read and change the
// layers: ext, for the extensions, and ini, for the settings. Their texts
// come from texts and their results go through out. service builds the
// Service of a command when it runs, not before, so the help of phpv needs
// no phpv folder. getwd returns the working folder, which phpv ext sync
// reads the Composer files of.
func Commands(
	texts *i18n.Translator, out *console.Console, service func() (*Service, error), getwd func() (string, error),
) []*cobra.Command {
	c := commands{texts: texts, out: out, service: service, getwd: getwd}

	return []*cobra.Command{c.ext(), c.ini()}
}

// ErrorTable maps the errors of phpini to the code, the message and the
// hint that the user reads: those of every command that writes a layer or
// generates a php.ini, install and update included. It leaves out the
// errors of the phpv folder and of a version that is not a minor version,
// which versions.ErrorTable maps.
func ErrorTable() console.Table {
	return slices.Concat(console.Table{
		console.Typed(func(e *NotInstalledError) console.UserError {
			return userError("version_not_installed", []any{e.Version}, e.Version)
		}),
		console.Typed(func(e *NameError) console.UserError {
			user := userError("name_invalid", []any{e.Name})
			user.BadUsage = true

			return user
		}),
		console.Typed(func(e *UnknownExtensionError) console.UserError {
			return userError("extension_unknown", []any{e.Name})
		}),
		console.Typed(layerInvalid),
		console.Typed(func(e *MissingDLLError) console.UserError {
			return userError("missing_dll", []any{e.Version, e.Extension}, e.Extension, e.Extension, e.Version)
		}),
		console.Typed(func(e *EditedError) console.UserError {
			versions := make([]string, 0, len(e.Files))
			for _, file := range e.Files {
				versions = append(versions, file.Version)
			}

			return userError("php_ini_edited", []any{strings.Join(versions, ", ")})
		}),
		console.Typed(func(e *RenameError) console.UserError {
			return userError("php_ini_not_renamed", []any{strings.Join(e.Versions, ", ")})
		}),
		console.Typed(func(e *ValueError) console.UserError {
			user := userError("value_invalid", []any{e.Directive, ruleText(e.Err)})
			user.BadUsage = true

			return user
		}),
		console.Typed(func(e *ReservedError) console.UserError {
			return userError("extension_dir_reserved", []any{e.Directive})
		}),
		console.Typed(func(e *ExtensionDirectiveError) console.UserError {
			return userError("extension_directive", []any{e.Directive})
		}),
		console.Typed(func(e *UnknownDirectiveError) console.UserError {
			return userError("directive_unknown", []any{e.Directive, e.Version})
		}),
		console.Typed(func(e *PHPError) console.UserError {
			return userError("php_failed", []any{e.Version})
		}),
	}, startupErrors(), versionErrors(), editorErrors())
}

// startupErrors maps the errors of a new php.ini that PHP does not start
// cleanly with. The one of an import comes first, since its chain holds the
// other, and its hint names the php.ini that it imports.
func startupErrors() console.Table {
	return console.Table{
		console.Typed(func(e *ImportCheckError) console.UserError {
			user := startupFailed(e.Check)
			user.HintKey, user.HintArgs = "phpini.php_startup_failed_import_hint", []any{e.Path}

			return user
		}),
		console.Typed(startupFailed),
	}
}

// startupFailed is the user error of a new php.ini that PHP does not start
// cleanly with.
func startupFailed(e *CheckError) console.UserError {
	return userError("php_startup_failed", []any{e.Version, strings.Join(e.Err.Lines, "; ")}, e.Version)
}

// versionErrors maps the errors of a command that needs a PHP version to
// work on and finds none: no active one, or no installed one.
func versionErrors() console.Table {
	return console.Table{
		console.Typed(func(*NoActiveVersionError) console.UserError {
			return userError("no_active_version", nil)
		}),
		console.Typed(func(*NoVersionsError) console.UserError {
			return userError("no_versions", nil)
		}),
	}
}

// editorErrors maps the errors of the text editor of phpv ini edit.
func editorErrors() console.Table {
	return console.Table{
		console.Sentinel(platform.ErrNoEditor, userError("no_editor", nil)),
		console.Typed(func(e *platform.EditorError) console.UserError {
			return userError("editor_failed", []any{e.Program})
		}),
	}
}

// userError returns the user error of code, whose message and hint are
// the texts phpini.<code> and phpini.<code>_hint, formatted with
// messageArgs and hintArgs.
func userError(code string, messageArgs []any, hintArgs ...any) console.UserError {
	return console.UserError{
		Code: code, MessageKey: "phpini." + code, MessageArgs: messageArgs,
		HintKey: "phpini." + code + "_hint", HintArgs: hintArgs,
	}
}

// layerInvalid is the user error of a layer file that breaks a rule: its
// message names the file, the key when one is at fault, and the rule in
// the user's language.
func layerInvalid(e *LayerError) console.UserError {
	user := userError("layer_invalid", []any{e.Path, e.Key, ruleText(e.Err)})

	if e.Key == "" {
		user.MessageKey = "phpini.layer_invalid_file"
		user.MessageArgs = []any{e.Path, ruleText(e.Err)}
	}

	return user
}

// ruleText returns the text of the rule that err is, in the user's
// language. An error that is none of the rules of a layer reads as its own
// English text.
func ruleText(err error) any {
	rules := []struct {
		rule error
		name string
	}{
		{ErrSyntax, "syntax"},
		{ErrTable, "table"},
		{ErrNestedTable, "nested_table"},
		{ErrArray, "array"},
		{ErrName, "name"},
		{ErrExtensionValue, "extension_value"},
		{ErrSettingValue, "setting_value"},
		{ErrExtensionDir, "extension_dir"},
		{ErrExtensionDirective, "extension_directive"},
		{ErrLineBreak, "line_break"},
		{ErrDoubleQuote, "double_quote"},
		{ErrUnsafeEdit, "unsafe_edit"},
	}

	for _, r := range rules {
		if errors.Is(err, r.rule) {
			return console.Text{Key: "phpini.rule_" + r.name}
		}
	}

	return err.Error()
}

// addForce adds the --force flag of a writing command to cmd, and returns
// where its value goes.
func (c commands) addForce(cmd *cobra.Command) *bool {
	force := new(bool)
	console.AddSwitch(cmd.Flags(), force, flagForce, "", c.texts.Text("phpini.flag_force"))

	return force
}

// target returns the minor version that --php names, or "" for the global
// layer. A --php that is not a minor version is an error of the phpv
// folder rules, which versions.ErrorTable maps as bad usage.
func target(cmd *cobra.Command) (string, error) {
	version, err := cmd.Flags().GetString(flagPHP)
	if err != nil {
		return "", fmt.Errorf("read --%s: %w", flagPHP, err)
	}

	if cmd.Flags().Changed(flagPHP) {
		if err := home.ValidateMinor(version); err != nil {
			return "", fmt.Errorf("read --%s: %w", flagPHP, err)
		}
	}

	return version, nil
}

// printWriting prints what a writing command did: each change, each name
// that stayed as it was and the versions regenerated, as the result, and
// then each skipped extension and each notice on stderr. With --json it
// prints the document alone.
func (c commands) printWriting(w Writing) error {
	return c.printResult(c.writingLines(w), w)
}

// printResult prints lines as the result of a writing command, or w as its
// document with --json, and then the skipped extensions and the notices of
// w on stderr.
func (c commands) printResult(lines []string, w Writing) error {
	if err := c.out.Print(strings.Join(lines, "\n"), w); err != nil {
		return err
	}

	return c.printNotices(w)
}

// writingLines returns the lines of the result of a writing command: each
// change, each name that stayed as it was and the versions regenerated.
func (c commands) writingLines(w Writing) []string {
	layer := c.layerText(w.Layer)
	lines := make([]string, 0, len(w.Changed)+len(w.Unchanged)+1)

	for _, changed := range w.Changed {
		lines = append(lines, c.changedLine(changed, layer))
	}

	for _, name := range w.Unchanged {
		lines = append(lines, c.texts.Text("phpini.unchanged", name, layer))
	}

	if len(w.Versions) > 0 {
		minors := make([]string, 0, len(w.Versions))
		for _, version := range w.Versions {
			minors = append(minors, version.Version)
		}

		lines = append(lines, c.texts.Text("phpini.regenerated", strings.Join(minors, ", ")))
	}

	return lines
}

// printNotices prints the skipped extensions and the notices of w on
// stderr, one line each.
func (c commands) printNotices(w Writing) error {
	for _, version := range w.Versions {
		for _, extension := range version.Skipped {
			if err := c.out.Warn(c.texts.Text("phpini.notice_skipped", version.Version, extension, extension)); err != nil {
				return err
			}
		}
	}

	for _, notice := range w.Notices {
		if err := c.out.Warn(c.noticeText(notice)); err != nil {
			return err
		}
	}

	return nil
}

// noticeText says notice in the user's language. A notice of an unknown
// directive names only the directive; the others name the version first.
func (c commands) noticeText(notice Notice) string {
	if notice.Code == NoticeDirectiveUnknown {
		return c.texts.Text("phpini.notice_"+notice.Code, notice.Name)
	}

	return c.texts.Text("phpini.notice_"+notice.Code, notice.Version, notice.Name)
}

// layerText says the layer of a Writing in a sentence.
func (c commands) layerText(layer string) string {
	if layer == globalLayerName {
		return c.texts.Text("phpini.layer_global")
	}

	return c.texts.Text("phpini.layer_version", layer)
}

// changedLine says one change in layer, as layerText says it.
func (c commands) changedLine(changed ChangedName, layer string) string {
	switch {
	case changed.Value == nil:
		return c.texts.Text("phpini.changed_inherit", changed.Name, layer)
	case changed.Kind == KindSetting:
		return c.texts.Text("phpini.changed_setting", changed.Name, *changed.Value, layer)
	}

	return c.texts.Text("phpini.changed_"+*changed.Value, changed.Name, layer)
}
