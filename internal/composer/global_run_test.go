package composer

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
)

// scripted returns the Service of a home with an active PHP and a
// composer.phar that runs lines, and the home.
func scripted(t *testing.T, lines ...string) (*Service, home.Home) {
	t.Helper()

	h := newHome(t)

	linkPHP(t, h, "")
	writeScriptPhar(t, h, lines...)

	return newService(h, ""), h
}

// runSaid runs c on s and returns what it printed on stdout, the lines that
// it said, sorted since two streams bring them, and its error.
func runSaid(t *testing.T, s *Service, c globalCommand) (string, []string, error) {
	t.Helper()

	var said []string

	stdout, err := s.runGlobal(t.Context(), c, func(line string) { said = append(said, line) })
	slices.Sort(said)

	return stdout, said, err
}

func TestRunGlobal_RunsComposerGlobalWithItsFlagsAndNoInput(t *testing.T) {
	t.Parallel()

	s, h := scripted(t, "args", "env COLUMNS", "env COMPOSER_HOME", "stdin", "setting display_errors")

	c := globalCommand{action: updateAction, pkg: "a/b", args: []string{"update", "a/b", "--with-dependencies"}, quiet: []string{"--no-progress"}}

	stdout, _, err := runSaid(t, s, c)
	if err != nil {
		t.Fatalf("runGlobal(%q) error = %v, want none", c.args, err)
	}

	want := []string{"global", "update", "a/b", "--with-dependencies", "--no-progress", "--no-interaction", "--no-ansi", "COLUMNS=4096", "COMPOSER_HOME=" + h.ComposerDir()}
	if got := strings.Split(strings.TrimSpace(stdout), "\n"); !slices.Equal(got[:min(len(want), len(got))], want) {
		t.Errorf("runGlobal(%q) printed %q, want it to start with %q: the arguments, one line and the folder of Composer", c.args, got, want)
	}
}

func TestRunGlobal_SaysEachLineWithoutWhatCannotBePrinted(t *testing.T) {
	t.Parallel()

	s, _ := scripted(t, "stdout \x1b[32m- Installing a/b\x07\t(1.0)\r", "stdout", "stderr  \x00 ", "stderr Actualización   ")

	_, said, err := runSaid(t, s, globalCommand{args: []string{"update"}})

	want := []string{"Actualización", "[32m- Installing a/b(1.0)"}
	if diff := cmp.Diff(want, said); err != nil || diff != "" {
		t.Errorf("runGlobal said, error %v (-want +got):\n%s", err, diff)
	}
}

func TestRunGlobal_NeedsNoLockAndNoListener(t *testing.T) {
	t.Parallel()

	s, h := scripted(t, "stdout done")

	lock, err := h.Lock(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = lock.Release() })

	stdout, err := s.runGlobal(t.Context(), globalCommand{args: []string{"update"}}, nil)
	if err != nil || stdout != "done\n" {
		t.Errorf("runGlobal while the lock is held = %q, %v, want what Composer printed", stdout, err)
	}
}

func TestRunGlobal_NamesTheMissingPiece(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	s := newService(h, "")

	if _, err := s.runGlobal(t.Context(), globalCommand{}, nil); !errors.Is(err, ErrNoActiveVersion) {
		t.Errorf("runGlobal without PHP error = %v, want %v", err, ErrNoActiveVersion)
	}

	linkPHP(t, h, "")

	if _, err := s.runGlobal(t.Context(), globalCommand{}, nil); !errors.Is(err, ErrNotInstalled) {
		t.Errorf("runGlobal without composer.phar error = %v, want %v", err, ErrNotInstalled)
	}
}

func TestRunGlobal_StopsWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	s, _ := scripted(t, "wait "+filepath.Join(t.TempDir(), "never"))

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := s.runGlobal(ctx, globalCommand{}, nil); !errors.Is(err, context.Canceled) {
		t.Errorf("runGlobal with a canceled context = %v, want an error that wraps context.Canceled", err)
	}
}

// indented returns the directive that prints line on stderr with its indent.
func indented(line string) string {
	return "quoted " + strconv.Quote(line)
}

// resolutionLines are what Composer 2.11.4 prints for requirements that it
// cannot resolve, as a script of the fake PHP says them.
func resolutionLines() []string {
	return []string{
		"stderr ./composer.json has been updated",
		"stderr Running composer update prueba/tool --with-dependencies",
		"stderr Loading composer repositories with package information",
		"stderr Your requirements could not be resolved to an installable set of packages.",
		"stderr",
		indented("  Problem 1"),
		indented("    - prueba/tool 2.0.0 requires php ^8.6 -> your php version (8.5.13) does not satisfy that requirement."),
		indented("    - Root composer.json requires prueba/tool ^2.0 -> satisfiable by prueba/tool[2.0.0]."),
		"stderr",
		"stderr To enable extensions, verify that they are enabled in your .ini files:",
		indented(`    - C:\php\php.ini`),
		"stderr Installation failed, reverting ./composer.json to its original content.",
		"exit 2",
	}
}

func TestRunGlobal_SummarizesWhyComposerFailed(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		lines []string
		want  []string
		own   console.Text
	}{
		{
			name: "an_exception_keeps_the_text_of_its_box",
			lines: []string{
				"stderr",
				"stderr In PackageDiscoveryTrait.php line 370:",
				indented("                                       "),
				indented("  No se encontró el paquete año/x.   "),
				indented("  Revisa su nombre."),
				"stderr",
				"stderr require [--dev] [--] [<packages>...]",
				"exit 1",
			},
			want: []string{"No se encontró el paquete año/x.", "Revisa su nombre."},
		},
		{
			name: "no_more_than_four_lines_of_it",
			lines: []string{
				"stderr In a.php line 1:", indented("  1"), indented("  2"), indented("  3"), indented("  4"), indented("  5"), "exit 1",
			},
			want: []string{"1", "2", "3", "4"},
		},
		{
			name:  "the_causes_of_the_problem_and_none_of_the_advice",
			lines: resolutionLines(),
			want: []string{
				"prueba/tool 2.0.0 requires php ^8.6 -> your php version (8.5.13) does not satisfy that requirement.",
				"Root composer.json requires prueba/tool ^2.0 -> satisfiable by prueba/tool[2.0.0].",
			},
		},
		{
			name: "the_causes_of_two_problems_up_to_four",
			lines: []string{
				indented("  Problem 1"), indented("    - a"), indented("    - b"), indented("    - c"),
				indented("  Problem 2"), indented("    - d"), indented("    - e"), "exit 2",
			},
			want: []string{"a", "b", "c", "d"},
		},
		{
			name:  "the_last_line_without_either",
			lines: []string{"stderr curl error 6", indented("  Could not resolve host: repo.packagist.org  "), "exit 100"},
			want:  []string{"Could not resolve host: repo.packagist.org"},
		},
		{
			name:  "a_header_with_no_text_under_it",
			lines: []string{"stderr In a.php line 1:", "exit 1"},
			want:  []string{"In a.php line 1:"},
		},
		{name: "a_composer_that_says_nothing", lines: []string{"exit 255"}, own: console.Text{Key: "composer.global_exit_code", Args: []any{255}}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s, _ := scripted(t, tc.lines...)

			c := globalCommand{action: addAction, pkg: "prueba/tool", args: []string{"require", "prueba/tool", "--with-dependencies"}, quiet: []string{"--no-progress"}}

			_, err := s.runGlobal(t.Context(), c, nil)

			failed, ok := errors.AsType[*GlobalError](err)
			if !ok {
				t.Fatalf("runGlobal of a script that fails = %v, want a *GlobalError", err)
			}

			want := &GlobalError{action: addAction, pkg: "prueba/tool", command: "composer global require prueba/tool --with-dependencies", reason: reason{words: strings.Join(tc.want, "; ")}}
			if tc.own.Key != "" {
				want.reason = reason{words: "exit code 255", text: tc.own}
			}

			if diff := cmp.Diff(want, failed, cmp.AllowUnexported(GlobalError{}, reason{})); diff != "" {
				t.Errorf("runGlobal of a script that fails (-want +got):\n%s", diff)
			}
		})
	}
}

func TestGlobalError_ReadsInTheLanguageOfTheUser(t *testing.T) {
	t.Parallel()

	failed := func(action globalAction) *GlobalError {
		return &GlobalError{action: action, pkg: "a/b", command: "composer global x a/b", reason: reason{words: "uno.; dos"}}
	}

	tests := []struct {
		name    string
		lang    i18n.Lang
		action  globalAction
		message string
	}{
		{name: "update", lang: i18n.English, action: updateAction, message: "Composer could not update a/b: uno.; dos"},
		{name: "add", lang: i18n.English, action: addAction, message: "Composer could not add a/b: uno.; dos"},
		{name: "remove", lang: i18n.English, action: removeAction, message: "Composer could not remove a/b: uno.; dos"},
		{name: "outdated", lang: i18n.English, action: outdatedAction, message: "Composer could not read the new versions of the global packages: uno.; dos"},
		{name: "actualizar", lang: "es", action: updateAction, message: "Composer no pudo actualizar a/b: uno.; dos"},
		{name: "agregar", lang: "es", action: addAction, message: "Composer no pudo agregar a/b: uno.; dos"},
		{name: "eliminar", lang: "es", action: removeAction, message: "Composer no pudo eliminar a/b: uno.; dos"},
		{name: "revisar", lang: "es", action: outdatedAction, message: "Composer no pudo leer las versiones nuevas de los paquetes globales: uno.; dos"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			translator, err := i18n.New(tc.lang)
			if err != nil {
				t.Fatal(err)
			}

			out := console.New(console.Options{Stdout: io.Discard, Stderr: io.Discard, Stdin: strings.NewReader(""), Translator: translator})

			hint := "Run composer global x a/b in a terminal to see all of it"
			if tc.lang == "es" {
				hint = "Ejecuta composer global x a/b en una terminal para verlo todo"
			}

			want := console.Failure{Code: "composer_global_failed", Message: tc.message, Hint: hint}
			if got := out.Diagnose(failed(tc.action), ErrorTable()); got != want {
				t.Errorf("Diagnose of a *GlobalError = %+v, want %+v", got, want)
			}
		})
	}
}
