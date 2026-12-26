package matrix

import (
	"errors"
	"os"
	"path/filepath"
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
)

// errorTable is the error table that the screen gets from app, which the tests
// have no other way to get: the rows of app that an apply can reach, the one of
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

// said returns what the last of notes puts on the screen, in lang and in one
// line: the badge and the words that the root of the screen prints for it,
// and for an error its hint after an arrow.
func said(t *testing.T, lang i18n.Lang, notes []NoticeMsg) string {
	t.Helper()

	if len(notes) == 0 {
		t.Fatal("the matrix sent no notice")
	}

	note := notes[len(notes)-1]

	var out strings.Builder

	texts := console.New(console.Options{Stdout: &out, Stderr: &out, Translator: translator(t, lang)})

	var err error

	switch {
	case note.Err != nil:
		err = problemSaid(texts, note)
	case note.Kind == Done:
		err = texts.Done(note.Text.Key, note.Text.Args...)
	case note.Kind == Warning:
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
func problemSaid(texts *console.Console, note NoticeMsg) error {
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

// afterResult returns the model of a screen in lang, with one pending
// change, once the apply ends with msg, and the notice that it sent.
func afterResult(t *testing.T, lang i18n.Lang, msg AppliedMsg) (Model, []NoticeMsg) {
	t.Helper()

	m := screenOf(t, Options{Translator: translator(t, lang)}, twoVersions(), 80, 14)
	key, change := gdOnGlobally()
	m.pending[key] = change
	m.applying = true

	next, _ := m.update(msg)
	if next.notice == nil {
		t.Fatalf("an apply that ended with %+v sent no notice", msg)
	}

	return next, []NoticeMsg{*next.notice}
}

func TestApply_AFailedCheckSendsPHPsStartupLineWithTheHintOfTheScreen(t *testing.T) {
	t.Parallel()

	line := "PHP Warning:  PHP Startup: Unable to load dynamic library 'php_gd.dll' (tried: C:\\php\\8.5\\ext\\php_gd.dll " +
		"(The specified module could not be found), C:\\php\\8.5\\ext\\php_php_gd.dll.dll) in Unknown on line 0"
	err := &phpini.CheckError{Version: "8.5", Err: &phpexec.StartupError{Lines: []string{line}}}

	tests := []struct {
		lang i18n.Lang
		want []string
	}{
		{i18n.English, []string{"ERROR PHP 8.5 does not start with its new php.ini", line, "Change what PHP names in the global column or in the column of PHP 8.5, then press ctrl+s again"}},
		{"es", []string{"ERROR PHP 8.5 no arranca con su php.ini nuevo", line, "Cambia lo que PHP nombra en la columna global o en la columna de PHP 8.5 y pulsa ctrl+s otra vez"}},
	}

	for _, test := range tests {
		t.Run(string(test.lang), func(t *testing.T) {
			t.Parallel()

			got, notes := afterResult(t, test.lang, AppliedMsg{Err: err})
			if got.applying || len(got.pending) != 1 {
				t.Errorf("after a failed check applying = %v and %d changes are pending, want false and the one", got.applying, len(got.pending))
			}

			printed := said(t, test.lang, notes)
			for _, want := range test.want {
				if !strings.Contains(printed, strings.Join(strings.Fields(want), " ")) {
					t.Errorf("the notice of a failed check lacks %q:\n%s", want, printed)
				}
			}
		})
	}
}

func TestApply_APlainErrorKeepsThePendingChangesAndAFailedRenameDropsThem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		err       error
		wantReads bool
	}{
		{"a_check_fails", &phpini.CheckError{Version: "8.5", Err: &phpexec.StartupError{}}, false},
		{"an_unknown_error", errors.New("boom"), false},
		{"a_rename_fails_after_the_layers_were_written", &phpini.RenameError{Versions: []string{"8.4"}, Err: errors.New("busy")}, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			m := screenOf(t, Options{Translator: translator(t, i18n.English)}, twoVersions(), 80, 14)
			key, change := gdOnGlobally()
			m.pending[key] = change
			m.applying = true

			got, cmd := m.update(AppliedMsg{Err: test.err})

			if len(got.pending) != 1 || (cmd != nil) != test.wantReads || got.applying != test.wantReads {
				t.Errorf("after %v: %d changes pending, a read asked = %v, applying = %v; want 1, %v and %v: the changes clear once the read ends",
					test.err, len(got.pending), cmd != nil, got.applying, test.wantReads, test.wantReads)
			}

			done, _ := got.Update(loadedMsg{extensions: twoVersions(), settings: phpini.SettingMatrix{Versions: twoVersions().Versions}})
			if test.wantReads && (len(done.pending) != 0 || done.applying) {
				t.Errorf("after the read %d changes are pending and applying = %v, want none and false", len(done.pending), done.applying)
			}
		})
	}
}

func TestApply_AnErrorThatNoTableMapsReadsAsTheUnexpectedOneAndAsksForItsChain(t *testing.T) {
	t.Parallel()

	_, notes := afterResult(t, i18n.English, AppliedMsg{Err: errors.New("boom")})

	want := "ERROR Something went wrong"
	if got := said(t, i18n.English, notes); !strings.HasPrefix(got, want) || !strings.Contains(got, "Press ctrl+s to try again") {
		t.Errorf("the notice of an error that no table maps = %q, want it to open with %q and give the retry hint", got, want)
	}

	if !notes[len(notes)-1].Chain {
		t.Error("the notice of an error that no table maps does not ask for the error chain")
	}
}

func TestApply_NamesWhatItRegeneratedOrThatItRegeneratedNothing(t *testing.T) {
	t.Parallel()

	both := phpini.ApplyResult{Versions: []phpini.VersionResult{{Version: "8.4", Written: true}, {Version: "8.5", Written: true}}}

	tests := []struct {
		name    string
		pending bool
		result  phpini.ApplyResult
		want    string
	}{
		{"two_versions", true, both, "DONE Applied. php.ini regenerated: 8.4, 8.5"},
		{"changes_and_no_php_ini", true, phpini.ApplyResult{}, "DONE Applied to the layers. No php.ini was regenerated"},
		{"nothing_pending_and_nothing_stale", false, phpini.ApplyResult{}, "DONE Nothing regenerated: no php.ini is missing or behind the layers"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			m := screenOf(t, Options{Translator: translator(t, i18n.English)}, twoVersions(), 100, 14)
			if test.pending {
				key, change := gdOnGlobally()
				m.pending[key] = change
			}

			m.applying = true

			got, cmd := m.update(AppliedMsg{Result: test.result, wrote: test.pending})
			if got.notice == nil {
				t.Fatal("an apply that ended sent no notice")
			}

			if printed := said(t, i18n.English, []NoticeMsg{*got.notice}); !strings.HasPrefix(printed, test.want) || strings.Contains(printed, "already matches") {
				t.Errorf("the notice of the result = %q, want it to open with %q and never claim that every php.ini matches", printed, test.want)
			}

			if cmd == nil || !got.applying {
				t.Errorf("after a success a read was asked = %v and applying = %v, want both: the screen reads the layers again", cmd != nil, got.applying)
			}
		})
	}
}

func TestApply_AFailedReadAfterTheApplyShowsItAndEndsNothing(t *testing.T) {
	t.Parallel()

	m := screenOf(t, Options{Translator: translator(t, i18n.English)}, twoVersions(), 100, 14)
	key, change := gdOnGlobally()
	m.pending[key] = change
	m.applying = true

	got, cmd := m.Update(loadedMsg{err: errors.New("read the extensions: boom")})

	for _, msg := range messagesOf(cmd) {
		if _, failed := msg.(FailedMsg); failed {
			t.Error("a failed read after an apply asked the screen to end")
		}
	}

	if got.applying || len(got.pending) != 0 {
		t.Errorf("a failed read after an apply: applying = %v, pending = %d; want the written changes gone", got.applying, len(got.pending))
	}

	if printed := said(t, i18n.English, noticesOf(cmd)); !strings.HasPrefix(printed, "ERROR Something went wrong") {
		t.Errorf("the notice after a failed read = %q, want the unexpected error", printed)
	}
}

func TestApply_AFailedCheckWritesNothingAndKeepsEveryPendingChange(t *testing.T) {
	t.Parallel()

	h, m := applyFixture(t)
	before := readTree(t, h.Root())

	gdKey, gd := gdOnGlobally()
	brokenKey := cellKey{face: Settings, layer: "8.5", name: "phpv_test.startup_error"}
	m.pending[gdKey], m.pending[brokenKey] = gd, pendingCell{value: new("broken on purpose")}

	m, notes := playAndSettle(t, m, "ctrl+s")

	printed := said(t, i18n.English, notes)
	if !strings.Contains(printed, "PHP 8.5 does not start with its new php.ini") || !strings.Contains(printed, "PHP Startup: broken on purpose") {
		t.Errorf("the notice of a failed check lacks the version or the PHP Startup line:\n%s", printed)
	}

	if len(m.pending) != 2 || m.applying {
		t.Errorf("after the failed check %d changes are pending and applying = %v, want 2 and false", len(m.pending), m.applying)
	}

	if diff := cmp.Diff(before, readTree(t, h.Root())); diff != "" {
		t.Errorf("a failed check changed the files (-before +after):\n%s", diff)
	}
}

// handEdited returns a fixture whose php.ini of 8.5 someone edited, with
// gd pending in the global layer.
func handEdited(t *testing.T) (home.Home, Model) {
	t.Helper()

	h, m := applyFixture(t)
	m, _ = playAndSettle(t, m, "ctrl+s")

	ini := filepath.Join(phpinitest.VersionFolder(t, h, "8.5"), "php.ini")

	text, err := os.ReadFile(ini)
	if err != nil {
		t.Fatalf("read the php.ini of 8.5: %v", err)
	}

	if err := os.WriteFile(ini, append(text, "; mine\n"...), 0o600); err != nil {
		t.Fatalf("edit the php.ini of 8.5: %v", err)
	}

	key, change := gdOnGlobally()
	m.pending[key] = change

	return h, m
}

func TestApply_AHandEditedPHPIniStopsTheChangeAndOverwriteKeepsACopy(t *testing.T) {
	t.Parallel()

	h, m := handEdited(t)
	ini := filepath.Join(phpinitest.VersionFolder(t, h, "8.5"), "php.ini")

	got, _ := playAndSettle(t, m, "ctrl+s")
	if len(got.pending) != 1 || !holdsEdit(t, ini) {
		t.Fatalf("ctrl+s over a hand edit left %d changes pending, want 1 and the edit in its php.ini", len(got.pending))
	}

	got, cmd := got.Overwrite()
	got, notes := settle(t, got, cmd)

	if len(got.pending) != 0 || holdsEdit(t, ini) {
		t.Errorf("Overwrite left %d changes pending, want none and a new php.ini", len(got.pending))
	}

	if !holdsEdit(t, ini+".phpv-bak") {
		t.Error("Overwrite kept a copy without the hand edit")
	}

	want := filepath.Join("versions", "8.5", "php.ini.phpv-bak")
	if len(notes) == 0 || !slices.Contains(notes[len(notes)-1].Backups, want) {
		t.Errorf("the notices of Overwrite = %+v, want the backup %q", notes, want)
	}
}

// holdsEdit reports whether the file at path holds the hand edit of handEdited.
func holdsEdit(t *testing.T, path string) bool {
	t.Helper()

	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return strings.Contains(string(text), "; mine")
}

func TestApply_AnotherPhpvHoldingTheLockStopsTheChange(t *testing.T) {
	t.Parallel()

	h, m := applyFixture(t)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatalf("take the lock: %v", err)
	}

	t.Cleanup(func() { _ = holder.Release() })

	m.opts.Service = phpini.New(home.New(h.Root(), home.Options{LockWait: 10 * time.Millisecond}))

	key, change := gdOnGlobally()
	m.pending[key] = change

	got, notes := playAndSettle(t, m, "ctrl+s")
	if printed := said(t, i18n.English, notes); !strings.Contains(printed, "Another phpv holds the lock") || !strings.Contains(printed, "press ctrl+s again") || len(got.pending) != 1 {
		t.Errorf("with the lock held: %d changes pending and the notice:\n%s", len(got.pending), printed)
	}
}
