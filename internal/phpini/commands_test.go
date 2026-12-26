package phpini

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/spf13/cobra"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/platform"
)

// commandRun is one run of an ext or ini command.
type commandRun struct {
	stdout string
	stderr string
	code   int
}

// runCommand runs a command the way app runs it: under the phpv root
// command, with the console in the mode that --json chooses, stdin no
// terminal, and every error reported through ErrorTable.
func runCommand(t *testing.T, lang i18n.Lang, s *Service, args ...string) commandRun {
	t.Helper()

	return runLook(t, consoletest.Look{Lang: lang}, s, args...)
}

// runLook runs a command like runCommand, in the language and the color of l.
func runLook(t *testing.T, l consoletest.Look, s *Service, args ...string) commandRun {
	t.Helper()

	return runTyped(t, l, "", s, args...)
}

// runTyped is runLook in a terminal where the user types typed at the
// questions, when typed is not empty.
func runTyped(t *testing.T, l consoletest.Look, typed string, s *Service, args ...string) commandRun {
	t.Helper()

	var stdout, stderr bytes.Buffer

	options := console.Options{
		Stdout:      &stdout,
		Stderr:      &stderr,
		Stdin:       strings.NewReader(typed),
		Color:       l.Color,
		StderrColor: l.Color,
	}
	options.StdinIsTerminal, options.StderrIsTerminal = typed != "", typed != ""

	code := execute(t, l.Lang, options, s, args...)

	return commandRun{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

// execute runs phpv args on the commands of s, with a console of options in
// lang, and returns the exit code.
func execute(t *testing.T, lang i18n.Lang, options console.Options, s *Service, args ...string) int {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}

	options.Translator, options.JSON = translator, slices.Contains(args, "--json")
	out := console.New(options)

	root := &cobra.Command{Use: "phpv", SilenceErrors: true, SilenceUsage: true}
	root.PersistentFlags().Bool("json", false, "")
	root.AddCommand(Commands(translator, out, func() (*Service, error) { return s, nil })...)
	root.SetArgs(args)
	root.SetOut(options.Stdout)
	root.SetErr(options.Stderr)

	return out.Report(root.Execute(), ErrorTable())
}

// reportError reports err through ErrorTable the way app does, in lang,
// as text or as the JSON document.
func reportError(t *testing.T, lang i18n.Lang, asJSON bool, err error) commandRun {
	t.Helper()

	translator, newErr := i18n.New(lang)
	if newErr != nil {
		t.Fatal(newErr)
	}

	var stdout, stderr bytes.Buffer

	out := console.New(console.Options{Stdout: &stdout, Stderr: &stderr, Translator: translator, JSON: asJSON})
	code := out.Report(err, ErrorTable())

	return commandRun{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

func TestErrorTable_ReportsEachErrorInBothLanguages(t *testing.T) {
	t.Parallel()

	startup := &phpexec.StartupError{Exe: "php.exe", Ini: "php.ini", Lines: []string{"Warning: PHP Startup: broken"}}

	tests := []struct {
		name string
		err  error
		code string
		exit int
		en   string
		es   string
	}{
		{
			name: "version_not_installed",
			err:  &NotInstalledError{Version: "8.3"},
			code: "version_not_installed", exit: 1,
			en: consoletest.ErrorBlock("PHP 8.3 is not installed", "Install it with phpv install 8.3"),
			es: consoletest.ErrorBlock("PHP 8.3 no está instalada", "Instálala con phpv install 8.3"),
		},
		{
			name: "name_invalid",
			err:  &NameError{Name: "g d"},
			code: "name_invalid", exit: 2,
			en: consoletest.ErrorBlock("\"g d\" is not a valid name", "A name takes only letters, digits, _, . and -"),
			es: consoletest.ErrorBlock("\"g d\" no es un nombre válido", "Un nombre solo admite letras, dígitos, _, . y -"),
		},
		{
			name: "extension_unknown",
			err:  &UnknownExtensionError{Name: "nosuch"},
			code: "extension_unknown", exit: 1,
			en: consoletest.ErrorBlock("No installed version has php_nosuch.dll", "See the extensions that each version has with phpv ext list"),
			es: consoletest.ErrorBlock("Ninguna versión instalada tiene php_nosuch.dll", "Consulta las extensiones de cada versión con phpv ext list"),
		},
		{
			name: "layer_invalid_with_a_key",
			err:  &LayerError{Path: `C:\phpv\config\global.toml`, Key: "memory_limit", Err: ErrDoubleQuote},
			code: "layer_invalid", exit: 1,
			en: consoletest.ErrorBlock("Your settings in C:\\phpv\\config\\global.toml cannot be used at \"memory_limit\": a value cannot hold a double quote", "Fix the file, or move it away, then run the command again"),
			es: consoletest.ErrorBlock("Tus ajustes en C:\\phpv\\config\\global.toml no se pueden usar en \"memory_limit\": un valor no puede tener comillas dobles", "Corrige el archivo, o muévelo, y vuelve a ejecutar el comando"),
		},
		{
			name: "layer_invalid_without_a_key",
			err:  &LayerError{Path: `C:\phpv\config\8.5.toml`, Err: ErrSyntax},
			code: "layer_invalid", exit: 1,
			en: consoletest.ErrorBlock("Your settings in C:\\phpv\\config\\8.5.toml cannot be used: it is not valid TOML", "Fix the file, or move it away, then run the command again"),
			es: consoletest.ErrorBlock("Tus ajustes en C:\\phpv\\config\\8.5.toml no se pueden usar: no es TOML válido", "Corrige el archivo, o muévelo, y vuelve a ejecutar el comando"),
		},
		{
			name: "php_startup_failed",
			err:  &CheckError{Version: "8.5", Err: startup},
			code: "php_startup_failed", exit: 1,
			// The line of PHP is one piece: when it does not fit, it goes whole to the next line.
			en: "\n  ERROR  PHP 8.5 does not start with its new php.ini:\n         Warning: PHP Startup: broken.\n\n" +
				"  → Fix what PHP names in your settings for every version or for PHP 8.5, then\n    run the command again\n",
			es: consoletest.ErrorBlock("PHP 8.5 no arranca con su php.ini nuevo: Warning: PHP Startup: broken", "Corrige lo que PHP indica en tus ajustes de todas las versiones o en los de PHP 8.5 y vuelve a ejecutar el comando"),
		},
		{
			name: "php_startup_failed_in_an_import",
			err:  &ImportCheckError{Path: `C:\phpv\versions\8.5\php.ini`, Check: &CheckError{Version: "8.5", Err: startup}},
			code: "php_startup_failed", exit: 1,
			en: consoletest.ErrorBlock("PHP 8.5 does not start with its new php.ini: "+consoletest.Piece("Warning: PHP Startup: broken"), "Fix what PHP names in C:\\phpv\\versions\\8.5\\php.ini, which phpv imports, or in your settings, then run the command again"),
			es: consoletest.ErrorBlock("PHP 8.5 no arranca con su php.ini nuevo: "+consoletest.Piece("Warning: PHP Startup: broken"), "Corrige lo que PHP indica en C:\\phpv\\versions\\8.5\\php.ini, que phpv importa, o en tus ajustes, y vuelve a ejecutar el comando"),
		},
		{
			name: "missing_dll",
			err:  &MissingDLLError{Version: "8.5", Extension: "opcache"},
			code: "missing_dll", exit: 1,
			en: consoletest.ErrorBlock("PHP 8.5 has no php_opcache.dll, so your settings for that version cannot turn that extension on", "Choose a version that has php_opcache.dll, or run `phpv ext disable opcache --php 8.5` to turn it off in that version"),
			es: consoletest.ErrorBlock("PHP 8.5 no tiene php_opcache.dll, así que tus ajustes de esa versión no pueden activar esa extensión", "Elige una versión que tenga php_opcache.dll, o ejecuta `phpv ext disable opcache --php 8.5` para desactivarla en esa versión"),
		},
		{
			name: "php_ini_edited",
			err:  &EditedError{Files: []EditedFile{{Version: "8.4", Path: "8.4/php.ini"}, {Version: "8.5", Path: "8.5/php.ini"}}},
			code: "php_ini_edited", exit: 1,
			en: consoletest.ErrorBlock("Someone edited the php.ini of PHP 8.4, 8.5 by hand", "Keep the edits with phpv ini import, or run the command again with --force, which replaces the php.ini and keeps a copy of it"),
			es: consoletest.ErrorBlock("Alguien editó a mano el php.ini de PHP 8.4, 8.5", "Conserva las ediciones con phpv ini import, o repite el comando con --force, que reemplaza el php.ini y guarda una copia"),
		},
		{
			name: "php_ini_not_renamed",
			err:  &RenameError{Versions: []string{"8.4", "8.5"}, Err: errors.New("access denied")},
			code: "php_ini_not_renamed", exit: 1,
			en: consoletest.ErrorBlock("The php.ini of PHP 8.4, 8.5 could not be replaced, so it keeps its old content", "Your settings already hold the change. Close the programs that use that PHP, then run the same command again to write the php.ini"),
			es: consoletest.ErrorBlock("El php.ini de PHP 8.4, 8.5 no se pudo reemplazar, así que conserva su contenido anterior", "Tus ajustes ya tienen el cambio. Cierra los programas que usan ese PHP y ejecuta el mismo comando de nuevo para escribir el php.ini"),
		},
		{
			name: "value_invalid",
			err:  &ValueError{Directive: "error_log", Err: ErrDoubleQuote},
			code: "value_invalid", exit: 2,
			en: consoletest.ErrorBlock("The value of error_log cannot be used: a value cannot hold a double quote", "Give the value on one line, without a double quote"),
			es: consoletest.ErrorBlock("El valor de error_log no se puede usar: un valor no puede tener comillas dobles", "Da el valor en una sola línea, sin comillas dobles"),
		},
		{
			name: "extension_dir_reserved",
			err:  &ReservedError{Directive: "extension_dir"},
			code: "extension_dir_reserved", exit: 1,
			en: consoletest.ErrorBlock("extension_dir is set by phpv itself, so your settings cannot change it", "Each version loads its extensions from the ext folder beside its php.exe"),
			es: consoletest.ErrorBlock("phpv fija extension_dir por su cuenta, así que tus ajustes no pueden cambiarla", "Cada versión carga sus extensiones de la carpeta ext junto a su php.exe"),
		},
		{
			name: "extension_directive",
			err:  &ExtensionDirectiveError{Directive: "zend_extension"},
			code: "extension_directive", exit: 1,
			en: consoletest.ErrorBlock("zend_extension loads an extension, so it is not a directive that you can set", "Turn the extension on with phpv ext enable and its name, like `phpv ext enable gd` or `phpv ext enable xdebug`"),
			es: consoletest.ErrorBlock("zend_extension carga una extensión, así que no es una directiva que puedas fijar", "Activa la extensión con phpv ext enable y su nombre, como `phpv ext enable gd` o `phpv ext enable xdebug`"),
		},
		{
			name: "no_active_version",
			err:  &NoActiveVersionError{},
			code: "no_active_version", exit: 1,
			en: consoletest.ErrorBlock("No PHP version is active", "Choose one with phpv use, like phpv use 8.5, or name a version with --php"),
			es: consoletest.ErrorBlock("Ninguna versión de PHP está activa", "Elige una con phpv use, como phpv use 8.5, o indica una versión con --php"),
		},
		{
			name: "directive_unknown",
			err:  &UnknownDirectiveError{Directive: "nosuch.directive", Version: "8.5"},
			code: "directive_unknown", exit: 1,
			en: consoletest.ErrorBlock("You did not set nosuch.directive and PHP 8.5 does not know it", "Check the spelling, or turn on the extension that adds the directive"),
			es: consoletest.ErrorBlock("No fijaste nosuch.directive y PHP 8.5 no la conoce", "Revisa la ortografía, o activa la extensión que añade la directiva"),
		},
		{
			name: "php_failed",
			err:  &PHPError{Version: "8.5", Err: errors.New("exec format error")},
			code: "php_failed", exit: 1,
			en: consoletest.ErrorBlock("PHP 8.5 did not run to read its modules and settings", "Run the php.exe of that version by hand to see what it prints, or install the version again"),
			es: consoletest.ErrorBlock("PHP 8.5 no se ejecutó para leer sus módulos y ajustes", "Ejecuta a mano el php.exe de esa versión para ver qué imprime, o instala la versión de nuevo"),
		},
		{
			name: "no_editor",
			err:  platform.ErrNoEditor,
			code: "no_editor", exit: 1,
			en: consoletest.ErrorBlock("There is no text editor to open your settings in", "Set EDITOR to a program that waits until you close the file, like code --wait. "+"Without EDITOR, phpv opens Notepad, in a terminal and without --json and --yes"),
			es: consoletest.ErrorBlock("No hay un editor de texto en el que abrir tus ajustes", "Define EDITOR con un programa que espere hasta que cierres el archivo, como code --wait. "+"Sin EDITOR, phpv abre el Bloc de notas, en una terminal y sin --json ni --yes"),
		},
		{
			name: "editor_failed",
			err:  &platform.EditorError{Program: "code", Err: errors.New("exit status 1")},
			code: "editor_failed", exit: 1,
			en: consoletest.ErrorBlock("The text editor code did not start or ended with an error", "Check the EDITOR environment variable, or unset it to use Notepad"),
			es: consoletest.ErrorBlock("El editor de texto code no se inició o terminó con un error", "Revisa la variable de entorno EDITOR, o quítala para usar el Bloc de notas"),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			for lang, want := range map[i18n.Lang]string{"en": tc.en, "es": tc.es} {
				if got, wantRun := reportError(t, lang, false, tc.err), (commandRun{stderr: want, code: tc.exit}); got != wantRun {
					t.Errorf("Report(%v) in %s = %+v, want %+v", tc.err, lang, got, wantRun)
				}
			}

			got := reportError(t, "en", true, tc.err)

			var document struct {
				Error struct{ Code string }
			}
			if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || document.Error.Code != tc.code || got.code != tc.exit {
				t.Errorf("Report(%v) as JSON = exit %d, %q, %v, want exit %d and the code %s", tc.err, got.code, got.stdout, err, tc.exit, tc.code)
			}
		})
	}
}

func TestErrorTable_NamesTheRuleOfEverySentinelInTheUsersLanguage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		rule error
		en   string
		es   string
	}{
		{ErrSyntax, "it is not valid TOML", "no es TOML válido"},
		{ErrTable, "it is not one of the tables extensions and settings", "no es una de las tablas extensions y settings"},
		{ErrNestedTable, `it is a nested table, and a directive with a dot goes in quotes, like "xdebug.mode"`,
			`es una tabla anidada, y una directiva con un punto va entre comillas, como "xdebug.mode"`},
		{ErrArray, "it is an array", "es un arreglo"},
		{ErrName, "a name takes only letters, digits, _, . and -", "un nombre solo admite letras, dígitos, _, . y -"},
		{ErrExtensionValue, "an extension is true or false", "una extensión es true o false"},
		{ErrExtensionTwice, "an extension takes one line, whatever the case of its name",
			"una extensión va en una sola línea, sin importar las mayúsculas de su nombre"},
		{ErrSettingValue, "a setting is a string, a number or a boolean", "un ajuste es una cadena, un número o un booleano"},
		{ErrExtensionDir, "phpv sets extension_dir itself", "phpv fija extension_dir por su cuenta"},
		{ErrExtensionDirective, "extension and zend_extension are not settings: turn an extension on in the extensions table",
			"extension y zend_extension no son ajustes: activa una extensión en la tabla extensions"},
		{ErrLineBreak, "a value cannot hold a line break", "un valor no puede tener un salto de línea"},
		{ErrDoubleQuote, "a value cannot hold a double quote", "un valor no puede tener comillas dobles"},
		{ErrUnsafeEdit, "phpv cannot change this line without touching more than its key",
			"phpv no puede cambiar esta línea sin tocar más que su clave"},
		{errors.New("a rule from the future"), consoletest.Piece("a rule from the future"), consoletest.Piece("a rule from the future")},
	}

	for _, tc := range tests {
		t.Run(tc.rule.Error(), func(t *testing.T) {
			t.Parallel()

			err := &LayerError{Path: "global.toml", Key: "gd", Err: tc.rule}

			wants := map[i18n.Lang]string{
				"en": consoletest.ErrorBlock(`Your settings in global.toml cannot be used at "gd": `+tc.en, "Fix the file, or move it away, then run the command again"),
				"es": consoletest.ErrorBlock(`Tus ajustes en global.toml no se pueden usar en "gd": `+tc.es, "Corrige el archivo, o muévelo, y vuelve a ejecutar el comando"),
			}

			for lang, want := range wants {
				if got := reportError(t, lang, false, err); got.stderr != want {
					t.Errorf("Report(a layer that breaks %v) in %s = %q, want %q", tc.rule, lang, got.stderr, want)
				}
			}
		})
	}
}

func TestErrorTable_LeavesAnErrorItDoesNotKnowToTheConsole(t *testing.T) {
	t.Parallel()

	if diff := cmp.Diff(1, reportError(t, "en", false, errors.New("boom")).code); diff != "" {
		t.Errorf("Report(unknown error) exit code (-want +got):\n%s", diff)
	}
}

func TestDiagnoseVersions_WordsOnlyTheVersionsThatKeptTheirPHPIni(t *testing.T) {
	t.Parallel()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	out := console.New(console.Options{Translator: translator})
	kept := &RenameError{Versions: []string{"8.5"}, Err: errors.New("busy")}
	versions := []RegeneratedVersion{{Version: "8.4", Written: true}, {Version: "8.5"}}
	imported := []ImportedVersion{{Version: "8.4"}, {Version: "8.5"}}

	DiagnoseVersions(out, kept, versions)
	DiagnoseImported(out, kept, imported)

	want := out.Diagnose(&RenameError{Versions: []string{"8.5"}}, ErrorTable())
	for _, got := range []*console.Failure{versions[1].Error, imported[1].Error} {
		if got == nil || *got != want {
			t.Errorf("the error of 8.5 = %v, want %v", got, want)
		}
	}

	if versions[0].Error != nil || imported[0].Error != nil {
		t.Errorf("the error of 8.4 = %v and %v, want none", versions[0].Error, imported[0].Error)
	}
}
