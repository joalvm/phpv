package doctor

import (
	"bytes"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform"
)

// commandRun is one run of phpv doctor.
type commandRun struct {
	stdout string
	stderr string
	code   int
}

// runCommand runs phpv doctor the way app runs it: under the phpv root
// command, with the console in the mode that --json chooses, with color when
// color is true, and every error reported through notAJunctionTable.
func runCommand(t *testing.T, lang i18n.Lang, color bool, service func() (*Service, error), args ...string) commandRun {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}

	var stdout, stderr bytes.Buffer

	out := console.New(console.Options{
		Stdout:     &stdout,
		Stderr:     &stderr,
		Stdin:      strings.NewReader(""),
		Translator: translator,
		JSON:       slices.Contains(args, "--json"),
		Color:      color,
	})

	root := &cobra.Command{Use: "phpv", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.AddCommand(Commands(translator, out, service, notAJunctionTable())...)
	root.SetOut(&stdout)
	root.SetArgs(args)

	code := out.Report(root.Execute(), notAJunctionTable())

	return commandRun{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

// notAJunctionTable words the error of a current that is a real folder with
// texts that exist in both languages.
func notAJunctionTable() console.Table {
	return console.Table{
		console.Typed(func(e *platform.NotJunctionError) console.UserError {
			return console.UserError{
				Code: "current_not_junction", MessageKey: "versions.current_not_junction", MessageArgs: []any{e.Path},
				HintKey: "versions.current_not_junction_hint",
			}
		}),
	}
}

func TestCommands_AnArgumentIsABadUsage(t *testing.T) {
	t.Parallel()

	service := func() (*Service, error) { return nil, errors.New("must not build the service") }

	got := runCommand(t, i18n.English, false, service, "doctor", "now")
	if got.code != 2 || got.stdout != "" || !strings.HasPrefix(got.stderr, "\n  ERROR  ") {
		t.Errorf("phpv doctor now = %+v, want exit 2, nothing on stdout and a message on stderr", got)
	}
}

func TestCommands_AServiceThatCannotBeBuiltIsAnUnexpectedError(t *testing.T) {
	t.Parallel()

	service := func() (*Service, error) { return nil, errors.New("no phpv folder") }

	got := runCommand(t, i18n.English, false, service, "doctor", "--json")
	if got.code != 1 || got.stderr != "" || !strings.Contains(got.stdout, `"code": "unexpected"`) {
		t.Errorf("phpv doctor --json without a phpv folder = %+v, want exit 1 and the error unexpected", got)
	}
}

func TestCommands_ExitsZeroWhenEveryCheckIsSkipped(t *testing.T) {
	t.Parallel()

	// A build that is no release has no launcher to compare.
	f := newFixture(t)
	f.options.Version = "(devel)"
	service := func() (*Service, error) { return f.service(), nil }

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		got := runCommand(t, lang, false, service, "doctor")
		if got.code != 0 || got.stderr != "" || strings.Contains(got.stdout, "PROBLEM") {
			t.Errorf("phpv doctor in %s = %+v, want exit 0, nothing on stderr and no count of problems", lang, got)
		}

		if !strings.Contains(got.stdout, "\n  Terminal\n") {
			t.Errorf("phpv doctor in %s printed:\n%s\nwant the section Terminal", lang, got.stdout)
		}
	}
}

func TestPrint_VerboseShowsTheCauseOfACheckThatCouldNotRun(t *testing.T) {
	t.Parallel()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	const cause = "  error chain: the registry is unreadable\n"

	for _, verbose := range []bool{false, true} {
		var stdout, stderr bytes.Buffer

		out := console.New(console.Options{Stdout: &stdout, Stderr: &stderr, Translator: translator, Verbose: verbose})
		c := commands{texts: translator, out: out, errors: notAJunctionTable()}

		if err := c.print(brokenReport()); !errors.Is(err, console.ErrIncomplete) {
			t.Fatalf("print() error = %v, want %v", err, console.ErrIncomplete)
		}

		if got := strings.Contains(stderr.String(), cause); got != verbose {
			t.Errorf("phpv doctor with --verbose %t printed %q on stderr, want %q there: %t", verbose, stderr.String(), cause, verbose)
		}
	}
}

func TestCommands_ACheckThatCannotRunIsAProblemWithItsOwnMessageAndExitsOne(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.options.Version = "(devel)"
	// A current that is a real folder is not the link that phpv switches.
	writeFiles(t, f.home.CurrentPath(), "php.exe")

	service := func() (*Service, error) { return f.service(), nil }
	current := f.home.CurrentPath()

	tests := []struct {
		lang i18n.Lang
		want []string
	}{
		{lang: i18n.English, want: []string{
			"Could not run the check: PHP " + current + " is a real folder, not the link that phpv switches. " +
				"\u2192 Move that folder out of the phpv folder, then run the command again.",
			"2 PROBLEMS",
		}},
		{lang: "es", want: []string{
			"No se pudo ejecutar la comprobaci\u00f3n: PHP " + current + " es una carpeta real, no el enlace que phpv cambia. " +
				"\u2192 Mueve esa carpeta fuera de la carpeta de phpv y vuelve a ejecutar el comando.",
			"2 PROBLEMAS",
		}},
	}

	for _, tc := range tests {
		got := runCommand(t, tc.lang, false, service, "doctor")
		if got.code != 1 || got.stderr != "" {
			t.Errorf("phpv doctor in %s = exit %d, stderr %q, want exit 1 and no error line", tc.lang, got.code, got.stderr)
		}

		// A long path takes a line of its own, and a sentence wraps: the
		// words are what a user reads.
		words := strings.Join(strings.Fields(got.stdout), " ")

		for _, want := range tc.want {
			if !strings.Contains(words, want) {
				t.Errorf("phpv doctor in %s printed:\n%s\nwant it to say %q", tc.lang, got.stdout, want)
			}
		}
	}
}

func TestCommands_PrintsTheDocumentInEnglishWhateverTheLanguage(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.options.Version = "(devel)"
	writeFiles(t, f.home.CurrentPath(), "php.exe")

	service := func() (*Service, error) { return f.service(), nil }
	current := strings.ReplaceAll(f.home.CurrentPath(), `\`, `\\`)

	want := `{
  "checks": [
    {
      "id": "php_in_path",
      "status": "problem",
      "message": "` + current + ` is a real folder, not the link that phpv switches",
      "hint": "Move that folder out of the phpv folder, then run the command again",
      "items": []
    },
    {
      "id": "composer_in_path",
      "status": "skipped",
      "message": "The Composer launcher is not installed",
      "hint": "",
      "items": []
    },
    {
      "id": "launcher",
      "status": "skipped",
      "message": "The version of this phpv, (devel), is not a release, so the launcher is not compared",
      "hint": "",
      "items": []
    },
    {
      "id": "versions",
      "status": "skipped",
      "message": "No PHP version is installed",
      "hint": "",
      "items": []
    },
    {
      "id": "vc_runtime",
      "status": "skipped",
      "message": "No PHP version is installed",
      "hint": "",
      "items": []
    },
    {
      "id": "php_ini_read",
      "status": "problem",
      "message": "` + current + ` is a real folder, not the link that phpv switches",
      "hint": "Move that folder out of the phpv folder, then run the command again",
      "items": []
    },
    {
      "id": "php_ini_current",
      "status": "skipped",
      "message": "No PHP version is installed",
      "hint": "",
      "items": []
    },
    {
      "id": "php_ini_edited",
      "status": "skipped",
      "message": "No PHP version is installed",
      "hint": "",
      "items": []
    },
    {
      "id": "project_extensions",
      "status": "skipped",
      "message": "The working folder has neither composer.json nor composer.lock",
      "hint": "",
      "items": []
    },
    {
      "id": "home_access",
      "status": "ok",
      "message": "No other account can change what the phpv folder holds",
      "hint": "",
      "items": []
    }
  ],
  "problems": 2
}
`

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		got := runCommand(t, lang, false, service, "doctor", "--json")
		if got != (commandRun{stdout: want, code: 1}) {
			t.Errorf("phpv doctor --json in %s = %+v, want exit 1 and the document in English:\n%s", lang, got, want)
		}
	}
}
