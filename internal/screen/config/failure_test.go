package config

import (
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/screen/window"
)

// errorTable is the error table that the screen gets from app, which the tests
// have no other way to get: the rows of app that a save can reach, the one of
// versions for a phpv folder that another phpv holds, and those of phpini.
func errorTable() console.Table {
	row := func(code, key string, args ...any) console.UserError {
		return console.UserError{Code: code, MessageKey: key, MessageArgs: args, HintKey: key + "_hint"}
	}

	return append(console.Table{
		console.Typed(func(e *phpexec.TimeoutError) console.UserError {
			return row("php_timeout", "app.php_timeout", e.Exe, e.Wait.Seconds())
		}),
		console.Typed(func(e *home.ReadOnlyError) console.UserError {
			return row("file_read_only", "app.file_read_only", e.Path)
		}),
		console.Typed(func(e *platform.WriteError) console.UserError { return row("write_failed", "app.write_failed", e.Path) }),
		console.Typed(func(e *home.LockedError) console.UserError { return row("locked", "versions.locked", e.Path) }),
	}, phpini.ErrorTable()...)
}

// said returns what the last of notices puts on the screen, in lang and in one
// line: the badge and the words that the screen prints for it, and for an
// error its hint after an arrow.
func said(t *testing.T, lang i18n.Lang, notices []window.NoticeMsg) string {
	t.Helper()

	if len(notices) == 0 {
		t.Fatal("the tabs sent no notice")
	}

	note := notices[len(notices)-1]
	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatalf("i18n.New(%q) error = %v", lang, err)
	}

	var out strings.Builder

	texts := console.New(console.Options{Stdout: &out, Stderr: &out, Translator: translator})

	switch {
	case note.Err != nil:
		err = problemSaid(texts, note)
	case note.Kind == window.Done:
		err = texts.Done(note.Text.Key, note.Text.Args...)
	case note.Kind == window.Warning:
		err = texts.Warning(note.Text.Key, note.Text.Args...)
	default:
		err = texts.Problem(note.Text.Key, note.Text.Args...)
	}

	if err != nil {
		t.Fatalf("print the notice %+v: %v", note, err)
	}

	return strings.Join(strings.Fields(out.String()), " ")
}

// problemSaid prints the notice of an error, after the DONE block of what was
// done before it, if it says so.
func problemSaid(texts *console.Console, note window.NoticeMsg) error {
	if note.Text.Key != "" {
		if err := texts.Done(note.Text.Key, note.Text.Args...); err != nil {
			return err
		}
	}

	if err := texts.ProblemOf(note.Err, errorTable()); err != nil || !note.Chain {
		return err
	}

	return texts.Chain(note.Err)
}

// hintCase is an error that ApplyChanges can return, the key of the hint that
// the screen gives it, and the words that the screen holds for it in English
// and in Spanish.
type hintCase struct {
	key string
	err error
	en  []string
	es  []string
}

// hintCases are the errors that ApplyChanges can return to a screen, one for
// each hint of screen.toml.
func hintCases() []hintCase {
	return []hintCase{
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
			[]string{"PHP 8.5 does not start with its new php.ini: PHP Startup: boom", "Change what PHP names, with the scope on every version or on PHP 8.5", "space on an extension, enter or delete on a setting. Then press ctrl+s again"},
			[]string{"con el alcance en todas las versiones o en PHP 8.5: espacio en una extensión, enter o delete en un ajuste"},
		},
		{
			"hint_layer_invalid",
			&phpini.LayerError{Path: `C:\phpv\config\global.toml`, Key: "memory_limit", Err: phpini.ErrSettingValue},
			[]string{`global.toml cannot be used at "memory_limit"`, "Fix that settings file, or move it away, then press ctrl+s again"},
			[]string{"Arregla ese archivo de ajustes, o muévelo a otra parte, y pulsa ctrl+s otra vez"},
		},
		{
			"hint_missing_dll",
			&phpini.MissingDLLError{Version: "8.5", Extension: "opcache"},
			[]string{"PHP 8.5 has no php_opcache.dll", "Press space on opcache, with the scope on PHP 8.5, to turn it off there, then press ctrl+s again"},
			[]string{"Pulsa espacio en opcache, con el alcance en PHP 8.5, para apagarla ahí"},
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

func TestHints_EveryErrorOfASaveShowsItsHintInBothLanguages(t *testing.T) {
	t.Parallel()

	for _, test := range hintCases() {
		for lang, words := range map[i18n.Lang][]string{i18n.English: test.en, "es": test.es} {
			t.Run(test.key+"_"+string(lang), func(t *testing.T) {
				t.Parallel()

				assertHint(t, said(t, lang, []window.NoticeMsg{failure(test.err)}), words)
			})
		}
	}
}

// assertHint checks that got, what a notice puts on the screen, holds each of
// words and does not send the user to the command line.
func assertHint(t *testing.T, got string, words []string) {
	t.Helper()

	for _, want := range words {
		if !strings.Contains(got, want) {
			t.Errorf("the notice lacks %q:\n%s", want, got)
		}
	}

	for _, bad := range []string{"run the command", "run the same command", "vuelve a ejecutar", "ejecuta el comando", "--verbose"} {
		if strings.Contains(got, bad) {
			t.Errorf("the notice sends the user to the command line with %q:\n%s", bad, got)
		}
	}
}

// TestHints_EachHintOfTheScreenHasACaseAndSaysToPressCtrlS checks each hint of
// screen.toml by its key. A user who follows a hint that says to run a command
// again quits the screen and loses every change that waits.
func TestHints_EachHintOfTheScreenHasACaseAndSaysToPressCtrlS(t *testing.T) {
	t.Parallel()

	command := regexp.MustCompile(`(?i)\bphpv (ext|ini|config|use|install|uninstall|update|list|current|composer|doctor|setup)\b|\s--\w|\b(command|comando)\b`)

	var keys []string
	for _, test := range hintCases() {
		keys = append(keys, test.key)
	}

	slices.Sort(keys)

	for _, lang := range []string{"en", "es"} {
		data, err := os.ReadFile(filepath.Join("..", "..", "i18n", "locales", lang, "screen.toml"))
		if err != nil {
			t.Fatalf("read the screen texts in %s: %v", lang, err)
		}

		var found []string

		for _, match := range regexp.MustCompile(`(?m)^(hint_\w+) = "(.*)"\r?$`).FindAllStringSubmatch(string(data), -1) {
			found = append(found, match[1])

			if command.MatchString(match[2]) || !strings.Contains(match[2], "ctrl+s") {
				t.Errorf("%s: %s = %q names a command, or does not say to press ctrl+s", lang, match[1], match[2])
			}
		}

		slices.Sort(found)

		if diff := cmp.Diff(keys, found); diff != "" {
			t.Errorf("%s: the hints of screen.toml and their cases differ (-cases +file):\n%s", lang, diff)
		}
	}
}

func TestSaved_AnErrorKeepsTheChangesAndAFailedRenameReadsTheLayersAgain(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		err   error
		reads bool
	}{
		{"a_check_fails", &phpini.CheckError{Version: "8.5", Err: &phpexec.StartupError{}}, false},
		{"an_unknown_error", errors.New("boom"), false},
		{"a_rename_fails_after_the_layers_were_written", &phpini.RenameError{Versions: []string{"8.4"}, Err: errors.New("busy")}, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, m := saveFixture(t)
			m, _ = play(t, m, gdOn()...)
			busy, _ := m.Update(keyOf("ctrl+s"))

			after, cmd := busy.Update(SavedMsg{Err: test.err, wrote: true})

			var told sent

			after = settle(t, after, cmd, &told)

			want := 1
			if test.reads {
				want = 0
			}

			if after.Pending() != want || after.Busy() || told.changed != test.reads || len(told.notices) != 1 {
				t.Errorf("after %v: pending = %d, busy = %t, changed = %t, %d notices; want %d, false, %t and 1",
					test.err, after.Pending(), after.Busy(), told.changed, len(told.notices), want, test.reads)
			}
		})
	}
}

func TestSaved_AFailedReadAfterItShowsTheFailureAndKeepsNoWrittenChange(t *testing.T) {
	t.Parallel()

	_, m := saveFixture(t)
	m, _ = play(t, m, gdOn()...)
	m, _ = m.Update(keyOf("ctrl+s"))

	m, cmd := m.Update(LoadedMsg{Err: errors.New("read the extensions: boom"), saved: true})

	var told sent

	m = settle(t, m, cmd, &told)

	if m.Err() != nil || m.Busy() || m.Pending() != 0 {
		t.Errorf("after the failed read: Err() = %v, busy = %t, pending = %d", m.Err(), m.Busy(), m.Pending())
	}

	if got := said(t, i18n.English, told.notices); !strings.HasPrefix(got, "ERROR Something went wrong") || !told.notices[0].Read {
		t.Errorf("notice = %q, want the unexpected error, as a notice of a read", got)
	}
}

func TestSave_AFailedCheckWritesNothingAndKeepsEveryChange(t *testing.T) {
	t.Parallel()

	h, m := saveFixture(t)
	before := textAt(t, iniOf(t, h, "8.5"))

	m, _ = play(t, m, gdOn()...)
	m.pending[changeKey{face: Settings, scope: "8.5", name: "phpv_test.startup_error"}] = change{value: new("broken on purpose")}

	m, told := play(t, m, "ctrl+s")

	got := said(t, i18n.English, told.notices)
	if !strings.Contains(got, "PHP 8.5 does not start with its new php.ini") || !strings.Contains(got, "PHP Startup: broken on purpose") {
		t.Errorf("the notice of a failed check lacks the version or the line of PHP:\n%s", got)
	}

	if _, err := os.Stat(h.GlobalLayerPath()); m.Pending() != 2 || told.changed || textAt(t, iniOf(t, h, "8.5")) != before || err == nil {
		t.Errorf("a failed check: pending = %d, changed = %t, and it wrote a file", m.Pending(), told.changed)
	}
}

func TestSave_ABrokenLayerCanBeFixedAndSavedAgain(t *testing.T) {
	t.Parallel()

	h, m := saveFixture(t)
	m, _ = play(t, m, gdOn()...)

	layer := h.GlobalLayerPath()
	writeFileAt(t, layer, "[settings\n")

	m, told := play(t, m, "ctrl+s")
	if got := said(t, i18n.English, told.notices); !strings.Contains(got, "Fix that settings file") || m.Pending() != 1 {
		t.Fatalf("with a broken layer %d changes are pending and the notice is %q", m.Pending(), got)
	}

	if err := os.Remove(layer); err != nil {
		t.Fatalf("move the layer away: %v", err)
	}

	m, told = play(t, m, "ctrl+s")
	if got := said(t, i18n.English, told.notices); got != "DONE Applied. php.ini regenerated: 8.4, 8.5" || m.Pending() != 0 {
		t.Errorf("after the layer was fixed: pending = %d and the notice %q", m.Pending(), got)
	}
}

// writeFileAt writes text at path, with the folders that it needs.
func writeFileAt(t *testing.T, path, text string) {
	t.Helper()

	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatalf("create the folder of %s: %v", path, err)
	}

	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func TestSave_AVersionThatWentAwayLeavesAfterEscAndCtrlS(t *testing.T) {
	t.Parallel()

	h, m := saveFixture(t)
	m, _ = play(t, m, "right", "/", "gd", "enter", "space")

	if err := os.RemoveAll(phpinitest.VersionFolder(t, h, "8.4")); err != nil {
		t.Fatalf("remove PHP 8.4: %v", err)
	}

	m, told := play(t, m, "ctrl+s")
	if got := said(t, i18n.English, told.notices); !strings.Contains(got, "PHP 8.4 is not installed") {
		t.Fatalf("the notice for a version that went away is %q", got)
	}

	// The first esc clears the search, and the second drops the changes.
	m, _ = play(t, m, "esc", "esc", "ctrl+s")
	if lines := strings.Join(shown(m), "\n"); m.Pending() != 0 || strings.Contains(lines, "8.4") || !strings.Contains(lines, "8.5") {
		t.Errorf("after esc and ctrl+s, %d changes are pending and the tab is:\n%s", m.Pending(), lines)
	}
}

// TestSave_ADLLThatAVersionLacksIsTurnedOffWithSpace follows the hint for an
// extension that a version has no DLL of.
func TestSave_ADLLThatAVersionLacksIsTurnedOffWithSpace(t *testing.T) {
	t.Parallel()

	h, service := phpinitest.NewService(t)

	layer, err := h.LayerPath("8.5")
	if err != nil {
		t.Fatalf("LayerPath(8.5) error = %v", err)
	}

	writeFileAt(t, layer, "[extensions]\nimagick = true\n")
	m := readBy(t, service, i18n.English)

	m, told := play(t, m, "ctrl+s")
	if got := said(t, i18n.English, told.notices); !strings.Contains(got, "PHP 8.5 has no php_imagick.dll") {
		t.Fatalf("the notice for an extension without its DLL is %q", got)
	}

	m, _ = play(t, m, "right", "right", "/", "imagick", "enter", "space")

	m, told = play(t, m, "ctrl+s")
	if got := said(t, i18n.English, told.notices); m.Pending() != 0 || !strings.HasPrefix(got, "DONE Applied") {
		t.Errorf("after space on imagick in 8.5: pending = %d and the notice %q", m.Pending(), got)
	}
}
