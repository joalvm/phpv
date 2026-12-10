package app

import (
	"fmt"
	"io"
	"runtime/debug"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// newRoot returns the phpv command for one run, with every text from
// translator. Cobra prints nothing on its own: every error goes back to
// Run, which reports it through the console.
func newRoot(translator *i18n.Translator, out *console.Console) *cobra.Command {
	var showVersion bool

	root := &cobra.Command{
		Use:           "phpv",
		Short:         translator.Text("app.root_short"),
		Long:          translator.Text("app.root_long"),
		SilenceErrors: true,
		SilenceUsage:  true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if showVersion {
				return printVersion(out)
			}

			return cmd.Help()
		},
	}

	// cobra's own completion command and help flag bring English texts.
	root.CompletionOptions.DisableDefaultCmd = true
	root.PersistentFlags().BoolP("help", "h", false, translator.Text("app.flag_help"))
	root.Flags().BoolVar(&showVersion, "version", false, translator.Text("app.flag_version"))
	root.SetUsageTemplate(usageTemplate(translator))
	root.SetHelpCommand(newHelpCommand(translator))
	root.AddCommand(newCompletionCommand(translator))

	return root
}

type versionResult struct {
	Version string `json:"version"`
}

func printVersion(out *console.Console) error {
	v := version()

	return out.Print("phpv "+v, versionResult{Version: v})
}

// version returns the version go build stamped in the binary: the tag
// when built from one, a pseudo-version otherwise, and (devel) when the
// build carries none, as in tests.
func version() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "(devel)"
	}

	return info.Main.Version
}

func newHelpCommand(translator *i18n.Translator) *cobra.Command {
	return &cobra.Command{
		Use:   "help [command]",
		Short: translator.Text("app.help_short"),
		Long:  translator.Text("app.help_long"),
		RunE: func(cmd *cobra.Command, args []string) error {
			target, _, err := cmd.Root().Find(args)
			if err != nil {
				return fmt.Errorf("find the command of %v: %w", args, err)
			}

			return target.Help()
		},
	}
}

func newCompletionCommand(translator *i18n.Translator) *cobra.Command {
	return &cobra.Command{
		Use:       "completion powershell|bash|zsh|fish",
		Short:     translator.Text("app.completion_short"),
		Long:      translator.Text("app.completion_long"),
		ValidArgs: []string{"powershell", "bash", "zsh", "fish"},
		Args:      cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return writeCompletion(cmd.Root(), args[0], cmd.OutOrStdout())
		},
	}
}

func writeCompletion(root *cobra.Command, shell string, w io.Writer) error {
	switch shell {
	case "powershell":
		return root.GenPowerShellCompletionWithDesc(w)
	case "bash":
		return root.GenBashCompletionV2(w, true)
	case "zsh":
		return root.GenZshCompletion(w)
	case "fish":
		return root.GenFishCompletion(w, true)
	}

	return fmt.Errorf("unknown shell %q", shell)
}

// usageTemplate is cobra's usage template with its headings from the
// catalog. The text of more_help takes the command path as a template
// action, so cobra fills it for each command.
func usageTemplate(translator *i18n.Translator) string {
	return translator.Text("app.usage_title") + `:{{if .Runnable}}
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
