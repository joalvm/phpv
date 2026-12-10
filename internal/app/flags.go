package app

import (
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/i18n"
)

// globalFlags are the flags every command takes.
type globalFlags struct {
	json    bool
	verbose bool
}

// addGlobalFlags declares --json and --verbose on root, for every command
// and for the help. Their values come from readGlobalFlags.
func addGlobalFlags(root *cobra.Command, translator *i18n.Translator) {
	root.PersistentFlags().Bool("json", false, translator.Text("app.flag_json"))
	root.PersistentFlags().Bool("verbose", false, translator.Text("app.flag_verbose"))
}

// readGlobalFlags reads --json and --verbose from args, up to --, before
// cobra parses them, so even a usage error prints in the mode they
// choose. The last one wins, as in pflag. A value that does not parse
// counts as false here: cobra reports it as a usage error.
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
		case "--verbose":
			flags.verbose = on
		}
	}

	return flags
}

func isTrue(value string) bool {
	on, err := strconv.ParseBool(value)

	return err == nil && on
}
