package app_test

import (
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

func TestRoot_AMisspelledCommandNamesTheCloseOneInTheHint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		env     map[string]string
		args    []string
		message string
		hint    string
	}{
		{
			name: "one_letter_away", args: []string{"instal"},
			message: `phpv has no command "instal"`, hint: "Did you mean phpv install?",
		},
		{
			name: "in_spanish", env: spanish(), args: []string{"instal"},
			message: `phpv no tiene el comando "instal"`, hint: "¿Quisiste decir phpv install?",
		},
		{
			name: "after_help", args: []string{"help", "instal"},
			message: `phpv has no command "instal"`, hint: "Did you mean phpv install?",
		},
		{
			name: "no_command_is_close", args: []string{"xyz"},
			message: `phpv has no command "xyz"`, hint: "Run phpv --help",
		},
		{
			name: "an_empty_word", args: []string{""},
			message: `phpv has no command ""`, hint: "Run phpv --help",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runPhpv(t, tc.env, tc.args...)

			want := run{stderr: consoletest.ErrorBlock(tc.message, tc.hint), code: 2}
			if got != want {
				t.Errorf("phpv %q = exit %d, stdout %q, stderr %q, want exit 2, no stdout, stderr %q",
					tc.args, got.code, got.stdout, got.stderr, want.stderr)
			}
		})
	}
}
