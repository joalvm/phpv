package matrix

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
	"github.com/joalvm/phpv/internal/platform"
)

// hintCase is an error that ApplyChanges can return, the key of the hint
// that the screen gives it, and the words that the footer holds for it in
// English and in Spanish.
type hintCase struct {
	key string
	err error
	en  []string
	es  []string
}

// hintCases are the errors that ApplyChanges can return to a screen, one
// for each hint of screen.toml.
func hintCases() []hintCase {
	return []hintCase{
		{
			"hint_edited",
			&phpini.EditedError{Files: []phpini.EditedFile{{Version: "8.5"}}},
			[]string{"PHP 8.5 by hand", "phpv ini import", "phpv config --force"},
			[]string{"phpv ini import", "phpv config --force"},
		},
		{
			"hint_not_renamed",
			&phpini.RenameError{Versions: []string{"8.4"}, Err: errors.New("busy")},
			[]string{"PHP 8.4 could not be replaced", "Close the programs that use that PHP, then press ctrl+s again"},
			[]string{"Cierra los programas que usan ese PHP y pulsa ctrl+s otra vez"},
		},
		{
			"hint_locked",
			&home.LockedError{Path: `C:\phpv\.lock`, Err: errors.New("late")},
			[]string{`C:\phpv\.lock`, "Wait until it ends, then press ctrl+s again"},
			[]string{"Espera a que termine y pulsa ctrl+s otra vez"},
		},
		{
			"hint_check",
			&phpini.CheckError{Version: "8.5", Err: &phpexec.StartupError{Lines: []string{"PHP Startup: boom"}}},
			[]string{"PHP 8.5 does not start with its new php.ini: PHP Startup: boom", "Change what PHP names in the global column or in the column of PHP 8.5, then press ctrl+s again"},
			[]string{"Cambia lo que PHP nombra en la columna global o en la columna de PHP 8.5 y pulsa ctrl+s otra vez"},
		},
		{
			"hint_layer_invalid",
			&phpini.LayerError{Path: `C:\phpv\config\global.toml`, Key: "memory_limit", Err: phpini.ErrSettingValue},
			[]string{`global.toml cannot be used at "memory_limit"`, "Fix the layer file, or move it away, then press ctrl+s again"},
			[]string{"Arregla el archivo de la capa, o muévelo a otra parte, y pulsa ctrl+s otra vez"},
		},
		{
			"hint_missing_dll",
			&phpini.MissingDLLError{Version: "8.5", Extension: "opcache"},
			[]string{"PHP 8.5 has no php_opcache.dll", "Press space on opcache in the column of PHP 8.5 until its cell shows missing with a *, which leaves it out of that layer, then press ctrl+s again"},
			[]string{"Pulsa espacio en opcache, en la columna de PHP 8.5, hasta que su celda muestre falta con un *, que la deja fuera de esa capa, y pulsa ctrl+s otra vez"},
		},
		{
			"hint_not_installed",
			&phpini.NotInstalledError{Version: "8.3"},
			[]string{"PHP 8.3 is not installed", "Press esc to drop the changes, then ctrl+s to read the installed versions again"},
			[]string{"Pulsa esc para descartar los cambios y ctrl+s para leer otra vez las versiones instaladas"},
		},
		{
			"hint_php_failed",
			&phpini.PHPError{Version: "8.5", Err: errors.New("no")},
			[]string{"PHP 8.5 did not run to read its modules and settings", "install the version again, then press ctrl+s again"},
			[]string{"o instala la versión otra vez, y pulsa ctrl+s otra vez"},
		},
		{
			"hint_php_timeout",
			&phpini.PHPError{Version: "8.5", Err: &phpexec.TimeoutError{Exe: "php.exe", Wait: 30 * time.Second}},
			[]string{"php.exe did not end within 30 seconds", "Turn off what holds PHP", "then press ctrl+s again"},
			[]string{"php.exe no terminó en 30 segundos", "Desactiva lo que retiene PHP", "y pulsa ctrl+s otra vez"},
		},
		{
			"hint_read_only",
			&home.ReadOnlyError{Path: `C:\phpv\config\8.5.toml`},
			[]string{`8.5.toml is read-only`, "Clear the read-only attribute of that file, then press ctrl+s again"},
			[]string{"Quita el atributo de solo lectura de ese archivo y pulsa ctrl+s otra vez"},
		},
		{
			"hint_write_failed",
			&platform.WriteError{Path: `C:\phpv\config\8.5.toml`, Err: errors.New("no space")},
			[]string{`could not write C:\phpv\config\8.5.toml`, "Check that the disk has free space", "then press ctrl+s again"},
			[]string{`no se pudo escribir C:\phpv\config\8.5.toml`, "y pulsa ctrl+s otra vez"},
		},
		{
			"hint_retry",
			errors.New("disk on fire"),
			[]string{"Something went wrong that phpv did not expect", "Press ctrl+s to try again", "error chain: disk on fire"},
			[]string{"Pulsa ctrl+s para intentarlo otra vez", "error chain: disk on fire"},
		},
	}
}

// footerCase is the footer that one error shows in one language.
type footerCase struct {
	name  string
	lang  i18n.Lang
	err   error
	words []string
}

// footerCases are the footers of every case of hintCases, in each language.
func footerCases() []footerCase {
	var cases []footerCase

	for _, test := range hintCases() {
		cases = append(cases,
			footerCase{test.key + "_en", i18n.English, test.err, test.en},
			footerCase{test.key + "_es", "es", test.err, test.es},
		)
	}

	return cases
}

// commandLineHints are the phrases of the hints of the command line that
// send the user to it, in lang.
func commandLineHints(lang i18n.Lang) []string {
	if lang == i18n.English {
		return []string{"run the command", "run the same command", "--verbose"}
	}

	return []string{"vuelve a ejecutar", "ejecuta el comando", "--verbose"}
}

func TestHints_EveryErrorOfAnApplyShowsItsHintInBothLanguages(t *testing.T) {
	t.Parallel()

	for _, test := range footerCases() {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, notes := afterResult(t, test.lang, AppliedMsg{Err: test.err})

			frame := said(t, test.lang, notes)
			for _, want := range test.words {
				if !strings.Contains(frame, want) {
					t.Errorf("the notice of %v lacks %q:\n%s", test.err, want, frame)
				}
			}

			for _, bad := range commandLineHints(test.lang) {
				if strings.Contains(frame, bad) {
					t.Errorf("the notice of %v has %q, a hint that sends the user to the command line:\n%s", test.err, bad, frame)
				}
			}
		})
	}
}

// hintTexts returns each hint_ text of the screen.toml of lang, by key.
func hintTexts(t *testing.T, lang string) map[string]string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "..", "i18n", "locales", lang, "screen.toml"))
	if err != nil {
		t.Fatalf("read the screen texts in %s: %v", lang, err)
	}

	texts := map[string]string{}
	for _, match := range regexp.MustCompile(`(?m)^(hint_\w+) = "(.*)"\r?$`).FindAllStringSubmatch(string(data), -1) {
		texts[match[1]] = match[2]
	}

	return texts
}

// hintProblem returns what is wrong with the text of the hint key, or an
// empty string. A hint names what to do in the screen, and ends in ctrl+s.
// Only hint_edited names commands: the screen cannot keep the edits of a
// php.ini or overwrite them, so the hint says how to leave it for that.
func hintProblem(key, text string) string {
	command := regexp.MustCompile(`(?i)\bphpv (ext|ini|config|use|install|uninstall|update|list|current|composer|doctor|setup)\b|\s--\w|\b(command|comando)\b`)

	switch {
	case key == "hint_edited" && (!strings.Contains(text, "phpv ini import") || !strings.Contains(text, "phpv config --force")):
		return "does not name phpv ini import and phpv config --force, the only ways out"
	case key == "hint_edited":
		return ""
	case command.MatchString(text):
		return "names a command, and not what to do in the screen"
	case !strings.Contains(text, "ctrl+s"):
		return "does not say to press ctrl+s"
	}

	return ""
}

// TestHints_NoHintOfTheScreenSendsTheUserToTheCommandLine checks each hint
// of screen.toml by its key. A user who follows a hint that says to run a
// command again quits the screen and loses every pending change.
func TestHints_NoHintOfTheScreenSendsTheUserToTheCommandLine(t *testing.T) {
	t.Parallel()

	cases := map[string]bool{}
	for _, test := range hintCases() {
		cases[test.key] = true
	}

	for _, lang := range []string{"en", "es"} {
		texts := hintTexts(t, lang)

		for key := range cases {
			if _, found := texts[key]; !found {
				t.Errorf("%s has no %s", lang, key)
			}
		}

		for key, text := range texts {
			if !cases[key] {
				t.Errorf("%s: %s has no case in hintCases, which every hint of the screen needs", lang, key)
			} else if problem := hintProblem(key, text); problem != "" {
				t.Errorf("%s: %s = %q %s", lang, key, text, problem)
			}
		}
	}
}

func TestHints_ABrokenLayerFileCanBeFixedAndAppliedAgain(t *testing.T) {
	t.Parallel()

	h, m := applyFixture(t)
	key, change := gdOnGlobally()
	m.pending[key] = change

	layer := h.GlobalLayerPath()
	if err := os.MkdirAll(filepath.Dir(layer), 0o750); err != nil {
		t.Fatalf("create the config folder: %v", err)
	}

	if err := os.WriteFile(layer, []byte("[settings\n"), 0o600); err != nil {
		t.Fatalf("break the global layer: %v", err)
	}

	m, notes := playAndSettle(t, m, "ctrl+s")

	printed := said(t, i18n.English, notes)
	if !strings.Contains(printed, "Fix the layer file, or move it away, then press ctrl+s again") || len(m.pending) != 1 {
		t.Fatalf("with a broken layer, %d changes are pending and the notice is:\n%s", len(m.pending), printed)
	}

	if err := os.Remove(layer); err != nil {
		t.Fatalf("move the layer away: %v", err)
	}

	m, notes = playAndSettle(t, m, "ctrl+s")
	if printed := said(t, i18n.English, notes); !strings.Contains(printed, "Applied. php.ini regenerated: 8.4, 8.5") || len(m.pending) != 0 {
		t.Errorf("after the layer was fixed, ctrl+s left %d changes pending and the notice:\n%s", len(m.pending), printed)
	}
}

func TestHints_AVersionThatWentAwayLeavesTheScreenAfterEscAndCtrlS(t *testing.T) {
	t.Parallel()

	h, m := applyFixture(t)
	key, change := memoryLimitIn("8.4", "1G")
	m.pending[key] = change

	if err := os.RemoveAll(phpinitest.VersionFolder(t, h, "8.4")); err != nil {
		t.Fatalf("remove PHP 8.4: %v", err)
	}

	m, notes := playAndSettle(t, m, "ctrl+s")

	printed := said(t, i18n.English, notes)
	if !strings.Contains(printed, "PHP 8.4 is not installed") || !strings.Contains(printed, "Press esc to drop the changes, then ctrl+s to read the installed versions again") {
		t.Fatalf("the notice for a version that went away is:\n%s", printed)
	}

	m, _ = playAndSettle(t, m, "esc", "ctrl+s")
	if frame := m.View().Content; len(m.pending) != 0 || strings.Contains(frame, "8.4") || !strings.Contains(frame, "8.5") {
		t.Errorf("after esc and ctrl+s, %d changes are pending and the screen is:\n%s", len(m.pending), frame)
	}
}

// opcacheOnWithoutItsDLL returns a screen that has read a phpv folder whose
// layer of 8.5 turns opcache on, although 8.5 has no php_opcache.dll, and
// the path of that layer.
func opcacheOnWithoutItsDLL(t *testing.T, lang i18n.Lang) (Model, string) {
	t.Helper()

	h, service := phpinitest.NewService(t)

	path, err := h.LayerPath("8.5")
	if err != nil {
		t.Fatalf("LayerPath(8.5) error = %v", err)
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("create the config folder: %v", err)
	}

	if err := os.WriteFile(path, []byte("[extensions]\nopcache = true\n"), 0o600); err != nil {
		t.Fatalf("write the layer of 8.5: %v", err)
	}

	return loadedFrom(t, options(t, service, lang)), path
}

// TestHints_ADLLThatAVersionLacksCanBeSetToInheritWithSpace follows the hint
// for an extension that a version has no DLL of: its cell has to show what
// the hint names after the presses of space, and then the apply works.
func TestHints_ADLLThatAVersionLacksCanBeSetToInheritWithSpace(t *testing.T) {
	t.Parallel()

	tests := []struct {
		lang i18n.Lang
		hint string
		cell string
	}{
		{i18n.English, "Press space on opcache in the column of PHP 8.5 until its cell shows missing with a *", "missing"},
		{"es", "Pulsa espacio en opcache, en la columna de PHP 8.5, hasta que su celda muestre falta con un *", "falta"},
	}

	for _, test := range tests {
		t.Run(string(test.lang), func(t *testing.T) {
			t.Parallel()

			m, path := opcacheOnWithoutItsDLL(t, test.lang)

			m, notes := playAndSettle(t, m, "ctrl+s")
			if printed := said(t, test.lang, notes); !strings.Contains(printed, test.hint) {
				t.Fatalf("the notice for an extension without its DLL lacks %q:\n%s", test.hint, printed)
			}

			// What the hint says: search opcache, go to the column of 8.5,
			// and press space until the cell shows what the hint names.
			m, _ = playAndSettle(t, m, "/", "o", "p", "c", "a", "c", "h", "e", "enter", "right", "right")
			assertCell(t, m, test.cell, "before any space")

			m, _ = playAndSettle(t, m, "space")
			assertCell(t, m, m.text("phpini.cell_off")+"*", "after one space")

			m, _ = playAndSettle(t, m, "space")
			assertCell(t, m, test.cell+"*", "after two spaces")

			m, notes = playAndSettle(t, m, "ctrl+s")
			if printed := said(t, test.lang, notes); len(m.pending) != 0 || !strings.Contains(printed, m.text("screen.applied", "8.5")) {
				t.Errorf("after the cell showed what the hint names, %d changes are pending and the notice is:\n%s", len(m.pending), printed)
			}

			if text, err := os.ReadFile(path); err != nil || strings.Contains(string(text), "opcache") {
				t.Errorf("the layer of 8.5 = %q, %v, want opcache gone", text, err)
			}
		})
	}
}

// assertCell checks the cell of opcache in the column of 8.5, the last of
// its row.
func assertCell(t *testing.T, m Model, want, when string) {
	t.Helper()

	cells := cellsOf(m.View().Content, "opcache")
	if len(cells) != 3 || cells[2] != want {
		t.Errorf("the cells of opcache %s = %q, want the last one to show %q", when, cells, want)
	}
}
