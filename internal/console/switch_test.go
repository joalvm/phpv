package console

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/spf13/pflag"
)

// switchFlags returns a flag set with one switch, --name or -n, that
// starts as initial, and the pointer the switch writes.
func switchFlags(initial bool) (*pflag.FlagSet, *bool) {
	flags := pflag.NewFlagSet("phpv", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)

	on := initial
	AddSwitch(flags, &on, "name", "n", "Turn the name on")

	return flags, &on
}

func TestAddSwitch_ReadsOnAndOff(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		initial bool
		args    []string
		want    bool
	}{
		{name: "absent_stays_off", args: nil, want: false},
		{name: "absent_stays_on", initial: true, args: nil, want: true},
		{name: "alone_turns_on", args: []string{"--name"}, want: true},
		{name: "shorthand_turns_on", args: []string{"-n"}, want: true},
		{name: "true", args: []string{"--name=true"}, want: true},
		{name: "one", args: []string{"--name=1"}, want: true},
		{name: "false", initial: true, args: []string{"--name=false"}, want: false},
		{name: "zero", initial: true, args: []string{"--name=0"}, want: false},
		{name: "the_last_wins", args: []string{"--name", "--name=false"}, want: false},
		{name: "a_word_after_it_is_an_argument", args: []string{"--name", "false"}, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			flags, on := switchFlags(tc.initial)

			if err := flags.Parse(tc.args); err != nil {
				t.Fatalf("Parse(%v) error = %v", tc.args, err)
			}

			if *on != tc.want {
				t.Errorf("Parse(%v) leaves the switch %v, want %v", tc.args, *on, tc.want)
			}

			got, err := flags.GetBool("name")
			if err != nil || got != tc.want {
				t.Errorf("GetBool(name) = %v, %v, want %v, nil", got, err, tc.want)
			}
		})
	}
}

func TestAddSwitch_AnotherValueIsAnInvalidValue(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"yes", "no", "on", "maybe", ""} {
		t.Run("value_"+value, func(t *testing.T) {
			t.Parallel()

			flags, on := switchFlags(false)

			err := flags.Parse([]string{"--name=" + value})

			invalid, ok := errors.AsType[*pflag.InvalidValueError](err)
			if !ok {
				t.Fatalf("Parse(--name=%s) error = %v, want a *pflag.InvalidValueError", value, err)
			}

			if invalid.GetValue() != value || invalid.GetFlag().Name != "name" {
				t.Errorf("Parse(--name=%s) names the value %q and the flag %q, want %q and name",
					value, invalid.GetValue(), invalid.GetFlag().Name, value)
			}

			if *on {
				t.Errorf("Parse(--name=%s) turned the switch on, want it off", value)
			}
		})
	}
}

func TestAddSwitch_HelpShowsTheNameAlone(t *testing.T) {
	t.Parallel()

	flags, _ := switchFlags(false)
	usage := flags.FlagUsages()

	if !strings.Contains(usage, "-n, --name") || !strings.Contains(usage, "Turn the name on") {
		t.Errorf("FlagUsages() = %q, want the flag --name with its shorthand and its text", usage)
	}

	if strings.Contains(usage, "[=true|false]") || strings.Contains(usage, "[=") {
		t.Errorf("FlagUsages() = %q, want no [=true|false] after the name", usage)
	}
}

func TestAddSwitch_DefaultIsTheCurrentValue(t *testing.T) {
	t.Parallel()

	flags, _ := switchFlags(true)

	if got := flags.Lookup("name").DefValue; got != "true" {
		t.Errorf("DefValue of a switch that starts on = %q, want true", got)
	}
}
