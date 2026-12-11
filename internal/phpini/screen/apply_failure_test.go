package screen

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/lipgloss/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpini"
)

// lockedRow is the row of the error table of app for a phpv folder that
// another phpv holds, which the screen tests have no other way to get.
func lockedRow() console.Row {
	return console.Typed(func(e *home.LockedError) console.UserError {
		return console.UserError{Code: "locked", MessageKey: "versions.locked", MessageArgs: []any{e.Path}, HintKey: "versions.locked_hint"}
	})
}

// afterResult returns the model of a screen in lang, with one pending
// change, once the apply ends with msg.
func afterResult(t *testing.T, lang i18n.Lang, msg applyMsg) model {
	t.Helper()

	opts := Options{Translator: translator(t, lang), Errors: append(phpini.ErrorTable(), lockedRow())}
	m := screenOf(t, opts, twoVersions(), 80, 14)
	key, change := gdOnGlobally()
	m.pending[key] = change
	m.applying = true

	next, _ := m.Update(msg)

	return asModel(t, next)
}

func TestApply_AFailedCheckShowsPHPsStartupLineWrappedToTheTerminal(t *testing.T) {
	t.Parallel()

	line := "PHP Warning:  PHP Startup: Unable to load dynamic library 'php_gd.dll' (tried: C:\\php\\8.5\\ext\\php_gd.dll " +
		"(The specified module could not be found), C:\\php\\8.5\\ext\\php_php_gd.dll.dll) in Unknown on line 0"
	err := &phpini.CheckError{Version: "8.5", Err: &phpexec.StartupError{Lines: []string{line}}}

	got := afterResult(t, i18n.English, applyMsg{err: err})
	frame := got.View().Content

	for _, row := range strings.Split(frame, "\n") {
		if lipgloss.Width(row) > 80 {
			t.Errorf("the line %q is %d columns wide, want at most 80", row, lipgloss.Width(row))
		}
	}

	if got.applying || len(got.pending) != 1 {
		t.Errorf("after a failed check applying = %v and %d changes are pending, want false and the one", got.applying, len(got.pending))
	}

	assertGolden(t, frame)
}

func TestApply_TheHintsOfTheScreenReplaceThoseOfTheCommandLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		lang  i18n.Lang
		err   error
		want  []string
		avoid string
	}{
		{"edited", i18n.English, &phpini.EditedError{Files: []phpini.EditedFile{{Version: "8.5"}}}, []string{"PHP 8.5 by hand", "phpv ini import", "phpv config --force"}, "run the command again"},
		{"not_renamed", i18n.English, &phpini.RenameError{Versions: []string{"8.4"}, Err: errors.New("busy")}, []string{"PHP 8.4 could not be replaced", "press ctrl+s again"}, "run the same command again"},
		{"locked", i18n.English, &home.LockedError{Path: `C:\phpv\.lock`, Err: errors.New("late")}, []string{`C:\phpv\.lock`, "press ctrl+s again"}, "run the command again"},
		{"edited_es", i18n.Lang("es"), &phpini.EditedError{Files: []phpini.EditedFile{{Version: "8.5"}}}, []string{"phpv ini import", "phpv config --force"}, "vuelve a ejecutar"},
		{"not_renamed_es", i18n.Lang("es"), &phpini.RenameError{Versions: []string{"8.4"}, Err: errors.New("busy")}, []string{"8.4", "ctrl+s"}, "vuelve a ejecutar"},
		{"locked_es", i18n.Lang("es"), &home.LockedError{Path: `C:\phpv\.lock`, Err: errors.New("late")}, []string{"ctrl+s"}, "vuelve a ejecutar"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			frame := strings.Join(strings.Fields(afterResult(t, test.lang, applyMsg{err: test.err}).View().Content), " ")
			for _, want := range test.want {
				if !strings.Contains(frame, want) {
					t.Errorf("the footer of the error lacks %q:\n%s", want, frame)
				}
			}

			if strings.Contains(frame, test.avoid) {
				t.Errorf("the footer of the error has %q, the hint of the command line:\n%s", test.avoid, frame)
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

			opts := Options{Translator: translator(t, i18n.English), Errors: phpini.ErrorTable()}
			m := screenOf(t, opts, twoVersions(), 80, 14)
			key, change := gdOnGlobally()
			m.pending[key] = change
			m.applying = true

			next, cmd := m.Update(applyMsg{err: test.err})
			got := asModel(t, next)

			if len(got.pending) != 1 || (cmd != nil) != test.wantReads || got.applying != test.wantReads {
				t.Errorf("after %v: %d changes pending, a read asked = %v, applying = %v; want 1, %v and %v: the changes clear once the read ends",
					test.err, len(got.pending), cmd != nil, got.applying, test.wantReads, test.wantReads)
			}

			next, _ = got.Update(loadedMsg{extensions: twoVersions(), settings: phpini.SettingMatrix{Versions: twoVersions().Versions}})
			if done := asModel(t, next); test.wantReads && (len(done.pending) != 0 || done.applying) {
				t.Errorf("after the read %d changes are pending and applying = %v, want none and false", len(done.pending), done.applying)
			}
		})
	}
}

func TestApply_AnErrorThatNoTableMapsReadsAsTheUnexpectedOne(t *testing.T) {
	t.Parallel()

	got := afterResult(t, i18n.English, applyMsg{err: errors.New("boom")})
	if frame := got.View().Content; !strings.Contains(frame, got.text("console.unexpected")) {
		t.Errorf("the footer of an error that no table maps lacks the unexpected text:\n%s", frame)
	}
}

func TestApply_NamesWhatItRegeneratedOrThatItRegeneratedNothing(t *testing.T) {
	t.Parallel()

	both := phpini.ApplyResult{Versions: []phpini.VersionResult{{Version: "8.4", Written: true}, {Version: "8.5", Written: true}}}

	tests := []struct {
		name   string
		result phpini.ApplyResult
		want   string
	}{
		{"two_versions", both, "Applied. php.ini regenerated: 8.4, 8.5"},
		{"none", phpini.ApplyResult{}, "Nothing to apply: every php.ini already matches the layers"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			opts := Options{Translator: translator(t, i18n.English), Errors: phpini.ErrorTable()}
			m := screenOf(t, opts, twoVersions(), 100, 14)
			key, change := gdOnGlobally()
			m.pending[key] = change
			m.applying = true

			next, cmd := m.Update(applyMsg{result: test.result})
			got := asModel(t, next)

			if frame := got.View().Content; !strings.Contains(frame, test.want) {
				t.Errorf("the footer of the result lacks %q:\n%s", test.want, frame)
			}

			if cmd == nil || !got.applying {
				t.Errorf("after a success a read was asked = %v and applying = %v, want both: the screen reads the layers again", cmd != nil, got.applying)
			}
		})
	}
}

func TestApply_AFailedReadAfterTheApplyShowsItAndEndsNothing(t *testing.T) {
	t.Parallel()

	opts := Options{Translator: translator(t, i18n.English), Errors: phpini.ErrorTable()}
	m := screenOf(t, opts, twoVersions(), 100, 14)
	key, change := gdOnGlobally()
	m.pending[key] = change
	m.applying = true

	next, cmd := m.Update(loadedMsg{err: errors.New("read the extensions: boom")})
	got := asModel(t, next)

	if quits(cmd) || got.err != nil || got.applying || len(got.pending) != 0 {
		t.Errorf("a failed read after an apply: quit = %v, err = %v, applying = %v, pending = %d; want it shown, nothing ended and the written changes gone",
			quits(cmd), got.err, got.applying, len(got.pending))
	}

	if !strings.Contains(got.View().Content, got.text("console.unexpected")) {
		t.Errorf("the footer after a failed read lacks the error:\n%s", got.View().Content)
	}
}

func TestApply_AFooterTallerThanTheTerminalKeepsItsLastLines(t *testing.T) {
	t.Parallel()

	long := strings.Repeat("an error that goes on ", 20)
	opts := Options{Translator: translator(t, i18n.English), Errors: phpini.ErrorTable()}
	m := screenOf(t, opts, twoVersions(), 40, 6)

	next, _ := m.Update(applyMsg{err: &phpini.CheckError{Version: "8.5", Err: &phpexec.StartupError{Lines: []string{long}}}})
	frame := asModel(t, next).View().Content

	if rows := strings.Count(frame, "\n") + 1; rows != 6 {
		t.Errorf("the frame has %d lines in a terminal of 6, want 6", rows)
	}

	if !strings.Contains(frame, "again.") {
		t.Errorf("the frame lost the last line of the footer:\n%s", frame)
	}
}

func TestApply_PaintsAnErrorRedAndASuccessGreenWithColor(t *testing.T) {
	t.Parallel()

	opts := withColor(t)
	opts.Errors = phpini.ErrorTable()

	for _, test := range []struct {
		name, painted string
		msg           applyMsg
	}{
		{"error", "\x1b[31msomething went wrong", applyMsg{err: errors.New("boom")}},
		{"success", "\x1b[32mApplied.", applyMsg{result: phpini.ApplyResult{Versions: []phpini.VersionResult{{Version: "8.5", Written: true}}}}},
	} {
		m := screenOf(t, opts, twoVersions(), 100, 14)
		next, _ := m.Update(test.msg)

		if frame := asModel(t, next).View().Content; !strings.Contains(frame, test.painted) {
			t.Errorf("the footer of the %s lacks %q:\n%q", test.name, test.painted, frame)
		}
	}
}

func TestApply_AFailedCheckWritesNothingAndKeepsEveryPendingChange(t *testing.T) {
	t.Parallel()

	h, m := applyFixture(t)
	before := readTree(t, h.Root())

	gdKey, gd := gdOnGlobally()
	brokenKey := cellKey{tab: tabSettings, layer: "8.5", name: "phpv_test.startup_error"}
	m.pending[gdKey], m.pending[brokenKey] = gd, pendingCell{value: new("broken on purpose")}

	m = playAndSettle(t, m, "ctrl+s")
	frame := m.View().Content

	if !strings.Contains(frame, "PHP 8.5 does not start with its new php.ini") || !strings.Contains(frame, "PHP Startup: broken on purpose") {
		t.Errorf("the footer of a failed check lacks the version or the PHP Startup line:\n%s", frame)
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
func handEdited(t *testing.T) (home.Home, model) {
	t.Helper()

	h, m := applyFixture(t)
	m = playAndSettle(t, m, "ctrl+s")

	ini := filepath.Join(versionFolder(t, h, "8.5"), "php.ini")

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

func TestApply_AHandEditedPHPIniStopsTheChangeUnlessForced(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		force       bool
		wantEdit    bool
		wantPending int
	}{
		{"without_force", false, true, 1},
		{"with_force", true, false, 0},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			h, m := handEdited(t)
			m.opts.Force = test.force

			got := playAndSettle(t, m, "ctrl+s")

			ini, err := os.ReadFile(filepath.Join(versionFolder(t, h, "8.5"), "php.ini"))
			if err != nil {
				t.Fatalf("read the php.ini of 8.5: %v", err)
			}

			frame := got.View().Content
			if edited := strings.Contains(string(ini), "; mine"); edited != test.wantEdit || len(got.pending) != test.wantPending {
				t.Errorf("force = %v: the hand edit stays = %v and %d changes are pending, want %v and %d; footer:\n%s",
					test.force, edited, len(got.pending), test.wantEdit, test.wantPending, frame)
			}

			if hinted := strings.Contains(frame, "phpv config --force"); hinted == test.force {
				t.Errorf("force = %v: the footer names phpv config --force = %v:\n%s", test.force, hinted, frame)
			}
		})
	}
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
	m.opts.Errors = append(phpini.ErrorTable(), lockedRow())

	key, change := gdOnGlobally()
	m.pending[key] = change

	got := playAndSettle(t, m, "ctrl+s")
	if frame := got.View().Content; !strings.Contains(frame, "another phpv holds the lock") || !strings.Contains(frame, "press ctrl+s again") || len(got.pending) != 1 {
		t.Errorf("with the lock held: %d changes pending and the footer:\n%s", len(got.pending), frame)
	}
}
