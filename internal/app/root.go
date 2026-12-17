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
	"github.com/joalvm/phpv/internal/project"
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
		SilenceErrors: true,
		SilenceUsage:  true,
		Args:          noArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if showVersion {
				return printVersion(out, deps.version())
			}

			if screenAvailable(deps) {
				return openScreen(cmd.Context(), translator, deps, startingTab(deps), false)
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
	root.SetHelpFunc(showHelp(out, translator, deps.version()))
	root.SetHelpCommand(newHelpCommand(translator))
	root.AddCommand(newCompletionCommand(translator))
	root.AddCommand(newConfigCommand(translator, deps))
	root.AddCommand(versions.Commands(translator, out, versionsService(deps, out), errorTable())...)
	root.AddCommand(phpini.Commands(translator, out, phpiniService(deps, out))...)
	addProject(root, translator, out, deps)
	root.AddCommand(composer.Commands(translator, out, composerService(deps, out))...)

	// phpv setup copies the launcher itself, and says so in its document.
	// phpv doctor changes nothing, and reports a stale launcher instead.
	setupCommands := setup.Commands(translator, out, setupService(deps, out))
	root.AddCommand(setupCommands...)
	doctorCommands := doctor.Commands(translator, out, doctorService(deps), errorTable())
	root.AddCommand(doctorCommands...)
	root.AddCommand(selfupdate.Commands(translator, out, selfupdateService(deps, out))...)
	suggestNear(root)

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

// addProject adds phpv sync to root, and phpv ext sync, which is its old name,
// to the group ext, which phpini added before.
func addProject(root *cobra.Command, translator *i18n.Translator, out *console.Console, deps Deps) {
	changer := versions.NewChanger(translator, out, versionsService(deps, out), errorTable())
	root.AddCommand(project.Commands(translator, out, projectService(deps, out), changer, deps.Getwd)...)
	addSyncAlias(root, project.ExtSync(translator, out, projectService(deps, out), changer, deps.Getwd))
}

// addSyncAlias adds phpv ext sync, which is phpv sync under its old name, to
// the group ext of root.
func addSyncAlias(root *cobra.Command, alias *cobra.Command) {
	for _, group := range root.Commands() {
		if group.Name() == "ext" {
			group.AddCommand(alias)
		}
	}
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
