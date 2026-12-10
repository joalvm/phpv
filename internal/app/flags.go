package app

import (
	"strconv"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/joalvm/phpv/internal/i18n"
)

// globalFlags are the flags every command takes.
type globalFlags struct {
	json    bool
	verbose bool
	yes     bool
}

// addGlobalFlags declares --json, --verbose and --yes on root, for every
// command and for the help. Their values come from readGlobalFlags.
func addGlobalFlags(root *cobra.Command, translator *i18n.Translator) {
	addSwitch(root.PersistentFlags(), new(switchValue), "json", "", translator.Text("app.flag_json"))
	addSwitch(root.PersistentFlags(), new(switchValue), "verbose", "", translator.Text("app.flag_verbose"))
	addSwitch(root.PersistentFlags(), new(switchValue), "yes", "", translator.Text("app.flag_yes"))
}

// switchValue is the value of a flag that is on or off. pflag prints a
// value that calls itself a bool flag as --name[=true|false] in the help;
// this one does not, so the help reads --name, and the NoOptDefVal that
// addSwitch sets still lets --name stand alone.
type switchValue bool

// Set turns the switch on or off from a value like true, false, 1 or 0.
func (s *switchValue) Set(value string) error {
	on, err := strconv.ParseBool(value)
	if err != nil {
		return err
	}

	*s = switchValue(on)

	return nil
}

// String returns true or false.
func (s *switchValue) String() string {
	return strconv.FormatBool(bool(*s))
}

// Type returns bool, so cobra reads the switch with GetBool.
func (*switchValue) Type() string {
	return "bool"
}

// addSwitch declares an on/off flag, on when it stands alone.
func addSwitch(flags *pflag.FlagSet, value *switchValue, name, shorthand, usage string) {
	flags.VarPF(value, name, shorthand, usage).NoOptDefVal = "true"
}

// readGlobalFlags reads --json, --verbose and --yes from args, up to --,
// before cobra parses them: the console of the run takes them when it is
// built, so even a usage error prints in the mode they choose. The last
// one wins, as in pflag. A value that does not parse counts as false
// here: cobra reports it as a usage error.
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
