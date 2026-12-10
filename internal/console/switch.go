package console

import (
	"strconv"

	"github.com/spf13/pflag"
)

// switchValue is the value of a flag that is on or off. pflag prints a
// value that calls itself a bool flag as --name[=true|false] in the help;
// this one does not, so the help reads --name, and the NoOptDefVal that
// AddSwitch sets still lets --name stand alone.
type switchValue struct {
	on *bool
}

// Set turns the switch on or off from a value like true, false, 1 or 0.
// Any other value is an error, which pflag reports as an invalid value of
// the flag.
func (s switchValue) Set(value string) error {
	on, err := strconv.ParseBool(value)
	if err != nil {
		return err
	}

	*s.on = on

	return nil
}

// String returns true or false.
func (s switchValue) String() string {
	return strconv.FormatBool(*s.on)
}

// Type returns bool, so cobra reads the switch with GetBool.
func (switchValue) Type() string {
	return "bool"
}

// AddSwitch declares to flags the on/off flag --name, with the shorthand
// when it is not empty. The flag is on when it stands alone, and takes
// --name=true, --name=1, --name=false and --name=0 too. It starts as value
// holds it, and writes value when it is parsed.
func AddSwitch(flags *pflag.FlagSet, value *bool, name, shorthand, usage string) {
	flags.VarPF(switchValue{on: value}, name, shorthand, usage).NoOptDefVal = "true"
}
