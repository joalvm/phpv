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

// afterResult returns the model of a screen in lang, with one pending
// change, once the apply ends with msg.
func afterResult(t *testing.T, lang i18n.Lang, msg applyMsg) model {
	t.Helper()

	opts := Options{Translator: translator(t, lang), Errors: errorTable()}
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

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		t.Run(string(lang), func(t *testing.T) {
			t.Parallel()

			got := afterResult(t, lang, applyMsg{err: err})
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
		name    string
		pending bool
		result  phpini.ApplyResult
		want    string
	}{
		{"two_versions", true, both, "Applied. php.ini regenerated: 8.4, 8.5"},
		{"changes_and_no_php_ini", true, phpini.ApplyResult{}, "Applied to the layers. No php.ini was regenerated"},
		{"nothing_pending_and_nothing_stale", false, phpini.ApplyResult{}, "Nothing regenerated: no php.ini is missing or behind the layers"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			opts := Options{Translator: translator(t, i18n.English), Errors: phpini.ErrorTable()}
			m := screenOf(t, opts, twoVersions(), 100, 14)
			if test.pending {
				key, change := gdOnGlobally()
				m.pending[key] = change
			}

			m.applying = true

			next, cmd := m.Update(applyMsg{result: test.result})
			got := asModel(t, next)

			if frame := strings.Join(strings.Fields(got.View().Content), " "); !strings.Contains(frame, test.want) || strings.Contains(frame, "already matches") {
				t.Errorf("the footer of the result lacks %q, or claims that every php.ini matches:\n%s", test.want, frame)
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
		{"error", "\x1b[31mSomething went wrong", applyMsg{err: errors.New("boom")}},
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

	m.opts.Service = phpini.New(home.New(h.Root(), home.Options{LockWait: 10 * time.Millisecond, BusyWait: testBusyWait}))
	m.opts.Errors = errorTable()

	key, change := gdOnGlobally()
	m.pending[key] = change

	got := playAndSettle(t, m, "ctrl+s")
	if frame := got.View().Content; !strings.Contains(frame, "Another phpv holds the lock") || !strings.Contains(frame, "press ctrl+s again") || len(got.pending) != 1 {
		t.Errorf("with the lock held: %d changes pending and the footer:\n%s", len(got.pending), frame)
	}
}
