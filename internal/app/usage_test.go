package app

import (
	"errors"
	"io"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/joalvm/phpv/internal/console"
)

// parseError returns the error pflag gives for args, on a flag set with a
// string flag, --php, and a bool flag, --json, also -j.
func parseError(t *testing.T, args ...string) error {
	t.Helper()

	flags := pflag.NewFlagSet("phpv", pflag.ContinueOnError)
	flags.SetOutput(io.Discard)
	flags.String("php", "", "")
	flags.BoolP("json", "j", false, "")

	err := flags.Parse(args)
	if err == nil {
		t.Fatalf("Parse(%v) error = nil, want a flag error", args)
	}

	return err
}

func TestFlagError_NamesTheFlagFromTheTypedError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		key  string
		want []any
	}{
		{name: "unknown_long", args: []string{"--bogus"}, key: "app.unknown_flag", want: []any{"--bogus"}},
		{name: "unknown_shorthand", args: []string{"-x"}, key: "app.unknown_flag", want: []any{"-x"}},
		{name: "needs_value", args: []string{"--php"}, key: "app.flag_needs_value", want: []any{"--php"}},
		{name: "invalid_value", args: []string{"--json=maybe"}, key: "app.invalid_flag_value", want: []any{"maybe", "--json"}},
		{name: "invalid_syntax", args: []string{"---json"}, key: "app.unknown_flag", want: []any{"---json"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			cmd := &cobra.Command{Use: "phpv"}
			cause := parseError(t, tc.args...)

			user, ok := errors.AsType[*console.UserError](flagError(cmd, cause))
			if !ok {
				t.Fatalf("flagError(%v) is not a *console.UserError", cause)
			}

			if user.MessageKey != tc.key || !user.BadUsage || user.Code != "usage" {
				t.Errorf("flagError(%v) = %+v, want key %s, code usage and bad usage", cause, user, tc.key)
			}

			if diff := cmp.Diff(tc.want, user.MessageArgs); diff != "" {
				t.Errorf("flagError(%v) message arguments (-want +got):\n%s", cause, diff)
			}

			if !errors.Is(user, cause) {
				t.Errorf("flagError(%v) lost its cause", cause)
			}
		})
	}
}

func TestFlagError_KeepsAnErrorItDoesNotKnow(t *testing.T) {
	t.Parallel()

	other := errors.New("other")

	if got := flagError(&cobra.Command{Use: "phpv"}, other); !errors.Is(got, other) {
		t.Errorf("flagError(other) = %v, want other unchanged", got)
	}
}
