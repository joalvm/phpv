package app_test

import (
	"fmt"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/joalvm/phpv/internal/app"
)

func TestRoot_PrintsTheHelpInEnglish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil)
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv = exit %d, stderr %q, want exit 0 and no stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestRoot_PrintsTheHelpInSpanish(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish())
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv = exit %d, stderr %q, want exit 0 and no stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestRoot_PrintsTheHelpWithColor(t *testing.T) {
	t.Parallel()

	got := newMachine(t, nil).colored().run()
	if got.code != 0 || got.stderr != "" {
		t.Errorf("phpv = exit %d, stderr %q, want exit 0 and no stderr", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestRoot_HelpFlagAndHelpCommandPrintTheSameHelp(t *testing.T) {
	t.Parallel()

	bare := runPhpv(t, spanish())

	for _, args := range [][]string{{"--help"}, {"-h"}, {"help"}} {
		got := runPhpv(t, spanish(), args...)
		if got.code != 0 || got.stdout != bare.stdout {
			t.Errorf("phpv %v = exit %d, stdout %q, want exit 0 and the help of phpv", args, got.code, got.stdout)
		}
	}
}

// The help of phpv follows the width of its terminal: its texts wrap under
// themselves in a narrow one.
func TestRoot_PrintsTheHelpAtTheWidthOfTheTerminal(t *testing.T) {
	t.Parallel()

	for _, columns := range []int{50, 80, 160} {
		t.Run(fmt.Sprintf("%d_columns", columns), func(t *testing.T) {
			t.Parallel()

			env := spanish()
			deps := app.Deps{Getenv: func(name string) string { return env[name] }, StdoutWidth: func() int { return columns }}

			got := runDeps(deps)
			if got.code != 0 {
				t.Fatalf("phpv exit = %d, want 0; stderr %q", got.code, got.stderr)
			}

			assertGolden(t, got.stdout)
		})
	}
}

// The longest helps, the ones that say what becomes of your settings, wrap in
// a narrow terminal too.
func TestRoot_WrapsALongHelpInANarrowTerminal(t *testing.T) {
	const columns = 50

	for _, command := range []string{"sync", "install", "update", "uninstall"} {
		t.Run(command, func(t *testing.T) {
			t.Parallel()

			env := spanish()
			got := runDeps(app.Deps{
				Args:        []string{command, "--help"},
				Getenv:      func(name string) string { return env[name] },
				StdoutWidth: func() int { return columns },
			})

			if got.code != 0 {
				t.Fatalf("phpv %s --help exit = %d, want 0; stderr %q", command, got.code, got.stderr)
			}

			for line := range strings.SplitSeq(got.stdout, "\n") {
				if utf8.RuneCountInString(line) > columns {
					t.Errorf("phpv %s --help has a line wider than %d columns: %q", command, columns, line)
				}
			}

			assertGolden(t, got.stdout)
		})
	}
}

func TestRoot_HelpOfASubcommand(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, spanish(), "help", "completion")
	if got.code != 0 {
		t.Fatalf("phpv help completion exit = %d, want 0; stderr %q", got.code, got.stderr)
	}

	assertGolden(t, got.stdout)
}

func TestRoot_PrintsItsVersion(t *testing.T) {
	t.Parallel()

	got := runPhpv(t, nil, "--version")
	if got.code != 0 || got.stdout != "phpv (devel)\n" {
		t.Errorf("phpv --version = exit %d, stdout %q, want exit 0 and %q", got.code, got.stdout, "phpv (devel)\n")
	}
}

func TestRoot_PrintsTheCompletionOfEachShell(t *testing.T) {
	t.Parallel()

	tests := []struct {
		shell string
		mark  string
	}{
		{shell: "powershell", mark: "Register-ArgumentCompleter"},
		{shell: "bash", mark: "complete -o default -F __start_phpv phpv"},
		{shell: "zsh", mark: "#compdef phpv"},
		{shell: "fish", mark: "complete -c phpv"},
	}

	for _, tc := range tests {
		t.Run(tc.shell, func(t *testing.T) {
			t.Parallel()

			got := runPhpv(t, nil, "completion", tc.shell)
			if got.code != 0 || !strings.Contains(got.stdout, tc.mark) {
				t.Errorf("phpv completion %s = exit %d, want exit 0 and a script with %q", tc.shell, got.code, tc.mark)
			}
		})
	}
}

func TestRoot_HelpShowsOnOffFlagsWithoutAValue(t *testing.T) {
	t.Parallel()

	for _, env := range []map[string]string{nil, spanish()} {
		got := runPhpv(t, env)
		if strings.Contains(got.stdout, "[=") {
			t.Errorf("phpv help with %v shows a flag value:\n%s", env, got.stdout)
		}
	}
}

func TestRoot_OnOffFlagsTakeAnOptionalValue(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"--version"}, {"--version=true"}, {"--version", "--json=false"}, {"--verbose", "--version"}} {
		got := runPhpv(t, nil, args...)
		if got.code != 0 || got.stdout != "phpv (devel)\n" {
			t.Errorf("phpv %v = exit %d, stdout %q, want exit 0 and %q", args, got.code, got.stdout, "phpv (devel)\n")
		}
	}

	if got := runPhpv(t, nil, "--version=false"); got.code != 0 || !strings.Contains(got.stdout, "\n  Versions\n") {
		t.Errorf("phpv --version=false = exit %d, stdout %q, want exit 0 and the help", got.code, got.stdout)
	}
}
