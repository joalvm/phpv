package app_test

import (
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/app"
)

// The tests of a double click do not call t.Parallel, like the ones that
// call t.Setenv: cobra keeps the text of a double click in package
// variables, so a run that writes them must finish before the parallel
// tests start, which read them in every run.

func TestRun_ExplainingADoubleClickGivesCobraTheTextInTheUsersLanguage(t *testing.T) {
	tests := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "english",
			env:  map[string]string{"PHPV_LANG": "en"},
			want: "phpv is a command-line tool, so it has no window of its own.\n\n" +
				"Open a terminal, then run phpv setup to make this machine ready, or phpv --help to see every command.\n",
		},
		{
			name: "spanish",
			env:  spanish(),
			want: "phpv es una herramienta de línea de comandos, así que no tiene ventana propia.\n\n" +
				"Abre una terminal y ejecuta phpv setup para preparar esta máquina, o phpv --help para ver todos los comandos.\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			restoreMousetrap(t)

			got := runDeps(app.Deps{Args: []string{"--version"}, Getenv: func(name string) string { return tc.env[name] }, ExplainDoubleClick: true})
			if got.code != 0 {
				t.Fatalf("phpv --version exit = %d, want 0; stderr %q", got.code, got.stderr)
			}

			if cobra.MousetrapHelpText != tc.want {
				t.Errorf("the text of a double click after a run in %s = %q, want %q", tc.name, cobra.MousetrapHelpText, tc.want)
			}

			if cobra.MousetrapDisplayDuration != 5*time.Second {
				t.Errorf("the display of a double click = %v, want 5s", cobra.MousetrapDisplayDuration)
			}
		})
	}
}

func TestRun_TheTextOfADoubleClickNamesTheCommandsThatHelp(t *testing.T) {
	for _, lang := range []string{"en", "es"} {
		t.Run(lang, func(t *testing.T) {
			restoreMousetrap(t)

			env := map[string]string{"PHPV_LANG": lang}
			runDeps(app.Deps{Args: []string{"--version"}, Getenv: func(name string) string { return env[name] }, ExplainDoubleClick: true})

			for _, command := range []string{"phpv setup", "phpv --help"} {
				if !strings.Contains(cobra.MousetrapHelpText, command) {
					t.Errorf("the text of a double click in %s = %q, want it to name %q", lang, cobra.MousetrapHelpText, command)
				}
			}
		})
	}
}

func TestRun_WithoutExplainingADoubleClickCobraKeepsItsTexts(t *testing.T) {
	restoreMousetrap(t)

	cobra.MousetrapHelpText = "text of the test"
	cobra.MousetrapDisplayDuration = time.Minute

	got := runPhpv(t, spanish(), "--version")
	if got.code != 0 {
		t.Fatalf("phpv --version exit = %d, want 0; stderr %q", got.code, got.stderr)
	}

	if cobra.MousetrapHelpText != "text of the test" || cobra.MousetrapDisplayDuration != time.Minute {
		t.Errorf("a run that does not explain a double click left %q for %v, want the text and the duration it found",
			cobra.MousetrapHelpText, cobra.MousetrapDisplayDuration)
	}
}

// restoreMousetrap puts back the texts of cobra that a test changed.
func restoreMousetrap(t *testing.T) {
	t.Helper()

	text, display := cobra.MousetrapHelpText, cobra.MousetrapDisplayDuration

	t.Cleanup(func() {
		cobra.MousetrapHelpText, cobra.MousetrapDisplayDuration = text, display
	})
}
