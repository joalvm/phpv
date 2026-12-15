package app

import (
	"cmp"
	"fmt"
	"io"
	"maps"
	"slices"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/buildinfo"
	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/doctor"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/selfupdate"
	"github.com/joalvm/phpv/internal/setup"
	"github.com/joalvm/phpv/internal/versions"
)

// newRoot returns the phpv command for one run, with every text from
// translator and the commands of every feature, built from deps. Cobra
// prints nothing on its own: every error goes back to Run, which reports
// it through the console.
func newRoot(translator *i18n.Translator, out *console.Console, deps Deps) *cobra.Command {
	var showVersion bool

	root := &cobra.Command{
		Use:           "phpv",
		Short:         translator.Text("app.root_short"),
		Long:          translator.Text("app.root_long"),
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if showVersion {
				return printVersion(out, deps.version())
			}

			if screenAvailable(deps) {
				return openScreen(cmd.Context(), translator, deps, false)
			}

			return cmd.Help()
		},
	}

	// cobra's own completion command and help flag bring English texts.
	root.CompletionOptions.DisableDefaultCmd = true
	console.AddSwitch(root.PersistentFlags(), new(bool), "help", "h", translator.Text("app.flag_help"))
	console.AddSwitch(root.Flags(), &showVersion, "version", "", translator.Text("app.flag_version"))
	addGlobalFlags(root, translator)
	root.SetFlagErrorFunc(flagError)
	root.SetUsageTemplate(usageTemplate(translator))
	root.SetHelpCommand(newHelpCommand(translator))
	root.AddCommand(newCompletionCommand(translator))
	root.AddCommand(newConfigCommand(translator, deps))
	root.AddCommand(versions.Commands(translator, out, versionsService(deps, out), errorTable())...)
	root.AddCommand(phpini.Commands(translator, out, phpiniService(deps, out), deps.Getwd)...)
	root.AddCommand(composer.Commands(translator, out, composerService(deps, out))...)

	// phpv setup copies the launcher itself, and says so in its document.
	// phpv doctor changes nothing, and reports a stale launcher instead.
	setupCommands := setup.Commands(translator, out, setupService(deps, out))
	root.AddCommand(setupCommands...)
	doctorCommands := doctor.Commands(translator, out, doctorService(deps), errorTable())
	root.AddCommand(doctorCommands...)
	root.AddCommand(selfupdate.Commands(translator, out, selfupdateService(deps, out))...)

	// The refresh waits for the command that runs, so it comes after what
	// cobra does before it: the text of a double click ends the run first,
	// and a help or a flag error refreshes nothing.
	root.PersistentPreRun = func(cmd *cobra.Command, _ []string) {
		if !slices.Contains(setupCommands, cmd) && !slices.Contains(doctorCommands, cmd) {
			refreshLauncher(deps, out)
		}
	}

	return root
}

type versionResult struct {
	Version string `json:"version"`
}

func printVersion(out *console.Console, version string) error {
	return out.Print("phpv "+version, versionResult{Version: version})
}

// version returns the version of this phpv: the one deps gives, or the
// one go build stamped in the binary.
func (d Deps) version() string {
	return cmp.Or(d.Version, buildinfo.Version())
}

func newHelpCommand(translator *i18n.Translator) *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: translator.Text("app.help_short"),
		Long:  translator.Text("app.help_long"),
		Args:  knownCommand,
		RunE: func(cmd *cobra.Command, args []string) error {
			target, _, err := cmd.Root().Find(args)
			if err != nil {
				return fmt.Errorf("find the command %v: %w", args, err)
			}

			return target.Help()
		},
	}
}

func newCompletionCommand(translator *i18n.Translator) *cobra.Command {
	writers := shells()

	return &cobra.Command{
		Use:       "completion powershell|bash|zsh|fish",
		Short:     translator.Text("app.completion_short"),
		Long:      translator.Text("app.completion_long"),
		ValidArgs: slices.Sorted(maps.Keys(writers)),
		Args:      oneValidArg,
		RunE: func(cmd *cobra.Command, args []string) error {
			return writers[args[0]](cmd.Root(), cmd.OutOrStdout())
		},
	}
}

// shells maps each shell that completion knows to the cobra function that
// writes its script, with descriptions.
func shells() map[string]func(*cobra.Command, io.Writer) error {
	return map[string]func(*cobra.Command, io.Writer) error{
		"powershell": (*cobra.Command).GenPowerShellCompletionWithDesc,
		"bash": func(root *cobra.Command, w io.Writer) error {
			return root.GenBashCompletionV2(w, true)
		},
		"zsh": (*cobra.Command).GenZshCompletion,
		"fish": func(root *cobra.Command, w io.Writer) error {
			return root.GenFishCompletion(w, true)
		},
	}
}

// usageTemplate is cobra's usage template with its headings in the user's
// language. The text of more_help takes the command path as a template
// action, so cobra fills it for each command. A group of commands runs to
// print its help and to refuse a word that is none of its commands, so it
// shows no line of its own: only phpv itself does, with its commands.
func usageTemplate(translator *i18n.Translator) string {
	return translator.Text("app.usage_title") + `:{{if (and .Runnable (or (not .HasParent) (not .HasAvailableSubCommands)))}}
  {{.UseLine}}{{end}}{{if .HasAvailableSubCommands}}
  {{.CommandPath}} [command]{{end}}{{if .HasAvailableSubCommands}}

` + translator.Text("app.commands_title") + `:{{range .Commands}}{{if (or .IsAvailableCommand (eq .Name "help"))}}
  {{rpad .Name .NamePadding }} {{.Short}}{{end}}{{end}}{{end}}{{if .HasAvailableLocalFlags}}

` + translator.Text("app.flags_title") + `:
{{.LocalFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableInheritedFlags}}

` + translator.Text("app.global_flags_title") + `:
{{.InheritedFlags.FlagUsages | trimTrailingWhitespaces}}{{end}}{{if .HasAvailableSubCommands}}

` + translator.Text("app.more_help", "{{.CommandPath}}") + `.{{end}}
`
}
