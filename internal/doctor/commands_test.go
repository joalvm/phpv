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

func TestCommands_PrintsTheSkippedChecksAndExitsZero(t *testing.T) {
	t.Parallel()

	// A build that is no release has no launcher to compare.
	f := newFixture(t)
	f.options.Version = "(devel)"
	service := func() (*Service, error) { return f.service(), nil }

	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{
			name: "english", lang: i18n.English,
			want: "skipped  No PHP version is active.\n" +
				"skipped  The Composer launcher is not installed.\n" +
				"skipped  The version of this phpv, (devel), is not a release, so the launcher is not compared.\n" +
				"skipped  No PHP version is installed.\n" +
				"skipped  No PHP version is active.\n" +
				"skipped  No PHP version is installed.\n" +
				"skipped  The working folder has neither composer.json nor composer.lock.\n" +
				"skipped  The phpv folder does not exist.\n",
		},
		{
			// The words are padded to the longest of the language, problema.
			name: "spanish", lang: "es",
			want: "omitido   Ninguna versión de PHP está activa.\n" +
				"omitido   El lanzador de Composer no está instalado.\n" +
				"omitido   La versión de este phpv, (devel), no es un release, así que no se compara el lanzador.\n" +
				"omitido   Ninguna versión de PHP está instalada.\n" +
				"omitido   Ninguna versión de PHP está activa.\n" +
				"omitido   Ninguna versión de PHP está instalada.\n" +
				"omitido   La carpeta de trabajo no tiene composer.json ni composer.lock.\n" +
				"omitido   La carpeta de phpv no existe.\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runCommand(t, tc.lang, false, service, "doctor")
			if got != (commandRun{stdout: tc.want}) {
				t.Errorf("phpv doctor = %+v, want exit 0 and %q", got, tc.want)
			}
		})
	}
}

func TestCommands_PrintsAProblemWithItsHintUnderTheMessageAndExitsOne(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	f.options.Version = "(devel)"
	// A current that is a real folder is not the link that phpv switches.
	writeFiles(t, f.home.CurrentPath(), "php.exe")

	service := func() (*Service, error) { return f.service(), nil }
	current := f.home.CurrentPath()

	tests := []struct {
		name string
		lang i18n.Lang
		want string
	}{
		{
			name: "english", lang: i18n.English,
			want: "problem  " + current + " is a real folder, not the link that phpv switches.\n" +
				"         Move that folder out of the phpv folder, then run the command again.\n" +
				"skipped  The Composer launcher is not installed.\n" +
				"skipped  The version of this phpv, (devel), is not a release, so the launcher is not compared.\n" +
				"skipped  No PHP version is installed.\n" +
				"problem  " + current + " is a real folder, not the link that phpv switches.\n" +
				"         Move that folder out of the phpv folder, then run the command again.\n" +
				"skipped  No PHP version is installed.\n" +
				"skipped  The working folder has neither composer.json nor composer.lock.\n" +
				"ok       No other account can change what the phpv folder holds.\n",
		},
		{
			// The status word is padded to the longest word of the language.
			name: "spanish", lang: "es",
			want: "problema  " + current + " es una carpeta real, no el enlace que phpv cambia.\n" +
				"          Mueve esa carpeta fuera de la carpeta de phpv y vuelve a ejecutar el comando.\n" +
				"omitido   El lanzador de Composer no está instalado.\n" +
				"omitido   La versión de este phpv, (devel), no es un release, así que no se compara el lanzador.\n" +
				"omitido   Ninguna versión de PHP está instalada.\n" +
				"problema  " + current + " es una carpeta real, no el enlace que phpv cambia.\n" +
				"          Mueve esa carpeta fuera de la carpeta de phpv y vuelve a ejecutar el comando.\n" +
				"omitido   Ninguna versión de PHP está instalada.\n" +
				"omitido   La carpeta de trabajo no tiene composer.json ni composer.lock.\n" +
				"ok        Ninguna otra cuenta puede cambiar lo que contiene la carpeta de phpv.\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runCommand(t, tc.lang, false, service, "doctor")
			if got != (commandRun{stdout: tc.want, code: 1}) {
				t.Errorf("phpv doctor = %+v, want exit 1, no error line, and %q", got, tc.want)
			}
		})
	}
}

func TestCommands_PaintsTheStatusWordsWithColor(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	writeFiles(t, f.home.CurrentPath(), "php.exe")

	service := func() (*Service, error) { return f.service(), nil }

	got := runCommand(t, i18n.English, true, service, "doctor")

	// The padding of the longest word is part of the painted cell.
	for _, word := range []string{"\x1b[91mproblem\x1b[0m  ", "\x1b[90mskipped\x1b[0m  "} {
		if !strings.Contains(got.stdout, word) {
			t.Errorf("phpv doctor with color printed %q, want it to hold %q", got.stdout, word)
		}
	}

	if got.code != 1 || got.stderr != "" {
		t.Errorf("phpv doctor with color = exit %d, stderr %q, want exit 1 and nothing on stderr", got.code, got.stderr)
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
