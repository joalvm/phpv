package app

import (
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
)

// globalFlags are the flags every command takes.
type globalFlags struct {
	json    bool
	noColor bool
	verbose bool
	yes     bool
}

// addGlobalFlags declares --json, --no-color, --verbose and --yes on root,
// for every command and for the help. Their values come from readGlobalFlags.
func addGlobalFlags(root *cobra.Command, translator *i18n.Translator) {
	console.AddSwitch(root.PersistentFlags(), new(bool), "json", "", translator.Text("app.flag_json"))
	console.AddSwitch(root.PersistentFlags(), new(bool), "no-color", "", translator.Text("app.flag_no_color"))
	console.AddSwitch(root.PersistentFlags(), new(bool), "verbose", "", translator.Text("app.flag_verbose"))
	console.AddSwitch(root.PersistentFlags(), new(bool), "yes", "", translator.Text("app.flag_yes"))
}

// readGlobalFlags reads --json, --no-color, --verbose and --yes from args,
// up to --, before cobra parses them: the console of the run takes them
// when it is built, so even a usage error prints in the mode they choose.
// The last one wins, as in pflag. A value that does not parse counts as
// false here: cobra reports it as a usage error.
func readGlobalFlags(args []string) globalFlags {
	var flags globalFlags

	for _, arg := range args {
		if arg == "--" {
			break
		}

		name, value, found := strings.Cut(arg, "=")
		on := !found || isTrue(value)

		switch name {
		case "--json":
			flags.json = on
		case "--no-color":
			flags.noColor = on
		case "--verbose":
			flags.verbose = on
		case "--yes":
			flags.yes = on
		}
	}

	return flags
}

func isTrue(value string) bool {
	on, err := strconv.ParseBool(value)

	return err == nil && on
}
