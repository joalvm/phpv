package screen

import (
	"context"
	"errors"
	"strings"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// asModel returns next as the model of the screen, and stops the test when
// it is another.
func asModel(t *testing.T, next tea.Model) model {
	t.Helper()

	got, ok := next.(model)
	if !ok {
		t.Fatalf("Update returned a %T, want the model of the screen", next)
	}

	return got
}

// loadedModel returns the model of a screen in lang that has read versions
// and found active as the active one, or none when it is empty, without
// running a program.
func loadedModel(t *testing.T, lang i18n.Lang, versions []string, active string) model {
	t.Helper()

	var effective *string
	if active != "" {
		effective = &active
	}

	next, _ := newModel(context.Background(), Options{Translator: translator(t, lang)}).Update(loadedMsg{
		extensions: phpini.ExtensionMatrix{Versions: versions},
		settings:   phpini.SettingMatrix{Versions: versions, EffectiveVersion: effective},
	})

	return asModel(t, next)
}

// withPending returns m with n pending changes, in n cells of the global
// layer.
func withPending(m model, n int) model {
	for _, name := range []string{"gd", "xdebug", "opcache"}[:n] {
		m.pending[cellKey{tab: tabExtensions, layer: "global", name: name}] = pendingCell{state: phpini.ExtensionOn}
	}

	return m
}

// play presses keys one after another on m, and returns the model and
// whether the last press asked to quit.
func play(t *testing.T, m model, keys ...string) (model, bool) {
	t.Helper()

	var cmd tea.Cmd

	for _, name := range keys {
		var next tea.Model

		next, cmd = m.Update(press(name))
		m = asModel(t, next)
	}

	return m, quits(cmd)
}

// quits reports whether running cmd asks the program to quit.
func quits(cmd tea.Cmd) bool {
	if cmd == nil {
		return false
	}

	_, ok := cmd().(tea.QuitMsg)

	return ok
}

func TestUpdate_QuittingAsksFirstWhenChangesArePending(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		pending     int
		keys        []string
		wantQuit    bool
		wantPending int
		wantFooter  string
	}{
		{"q_with_nothing_pending_quits", 0, []string{"q"}, true, 0, ""},
		{"q_with_changes_asks_first", 2, []string{"q"}, false, 2, "pending changes: 2. Press q again to drop them and quit"},
		{"the_question_counts_the_changes", 3, []string{"q"}, false, 3, "pending changes: 3."},
		{"a_second_q_quits", 2, []string{"q", "q"}, true, 2, ""},
		{"another_key_cancels_the_question", 2, []string{"q", "tab"}, false, 2, "enter: edit"},
		{"a_cancelled_question_asks_again", 2, []string{"q", "tab", "q"}, false, 2, "pending changes: 2."},
		{"esc_drops_the_changes", 2, []string{"esc"}, false, 0, "space: on / off / inherit"},
		{"esc_after_the_question_quits_without_asking", 2, []string{"q", "esc", "q"}, true, 0, ""},
		{"ctrl_c_quits_at_once", 2, []string{"ctrl+c"}, true, 2, ""},
		{"esc_closes_the_help_before_it_drops_changes", 2, []string{"?", "esc"}, false, 2, "space: on / off / inherit"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			start := withPending(loadedModel(t, i18n.English, []string{"8.5"}, "8.5"), test.pending)

			got, quit := play(t, start, test.keys...)
			if quit != test.wantQuit {
				t.Errorf("after %v the screen asks to quit = %v, want %v", test.keys, quit, test.wantQuit)
			}

			if len(got.pending) != test.wantPending {
				t.Errorf("after %v there are %d pending changes, want %d", test.keys, len(got.pending), test.wantPending)
			}

			if frame := got.View().Content; !strings.Contains(frame, test.wantFooter) {
				t.Errorf("the footer after %v lacks %q:\n%s", test.keys, test.wantFooter, frame)
			}
		})
	}
}

func TestUpdate_HelpOpensAndClosesWithItsKey(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		keys     []string
		wantHelp bool
	}{
		{"closed_at_first", nil, false},
		{"opens", []string{"?"}, true},
		{"closes_with_the_same_key", []string{"?", "?"}, false},
		{"closes_with_esc", []string{"?", "esc"}, false},
		{"stays_open_on_a_tab_change", []string{"?", "tab"}, true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got, _ := play(t, loadedModel(t, i18n.English, []string{"8.5"}, "8.5"), test.keys...)
			if got.showHelp != test.wantHelp {
				t.Errorf("the help after %v is open = %v, want %v", test.keys, got.showHelp, test.wantHelp)
			}
		})
	}
}

func TestUpdate_AFailedReadEndsTheScreenWithItsError(t *testing.T) {
	t.Parallel()

	boom := errors.New("the layers cannot be read")
	m := newModel(context.Background(), Options{Translator: translator(t, i18n.English)})

	next, cmd := m.Update(loadedMsg{err: boom})

	if got := asModel(t, next).err; !errors.Is(got, boom) {
		t.Errorf("the error of the screen = %v, want %v", got, boom)
	}

	if !quits(cmd) {
		t.Error("a failed read asks to quit = false, want true")
	}
}

func TestUpdate_AnInterruptEndsTheScreen(t *testing.T) {
	t.Parallel()

	_, cmd := loadedModel(t, i18n.English, []string{"8.5"}, "8.5").Update(tea.InterruptMsg{})
	if !quits(cmd) {
		t.Error("an interrupt asks to quit = false, want true")
	}
}

func TestUpdate_AResizeKeepsTheNewSize(t *testing.T) {
	t.Parallel()

	next, _ := loadedModel(t, i18n.English, []string{"8.5"}, "8.5").Update(tea.WindowSizeMsg{Width: 100, Height: 30})

	got := asModel(t, next)
	if got.width != 100 || got.height != 30 {
		t.Errorf("the size after a resize = %dx%d, want 100x30", got.width, got.height)
	}
}

func TestUpdate_TheSpinnerTurnsOnlyWhileItReads(t *testing.T) {
	t.Parallel()

	reading := newModel(context.Background(), Options{Translator: translator(t, i18n.English)})
	loaded := loadedModel(t, i18n.English, nil, "")

	tests := []struct {
		name     string
		model    model
		wantTick bool
	}{
		{"while_it_reads", reading, true},
		{"once_it_has_read", loaded, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			_, cmd := test.model.Update(spinner.TickMsg{ID: test.model.spinner.ID()})
			if got := cmd != nil; got != test.wantTick {
				t.Errorf("a tick returns another tick = %v, want %v", got, test.wantTick)
			}
		})
	}
}

func TestUpdate_NoKeyChangesTheGridWhileTheListOfKeysIsOpen(t *testing.T) {
	t.Parallel()

	got, _ := play(t, screenOf(t, english(t), twoVersions(), 80, 12), "?", "space", "down", "right", "tab", "/", "x")

	pos := got.position()
	if !got.showHelp || got.tab != tabExtensions || len(got.pending) != 0 || pos.row != 0 || pos.col != 0 || pos.search.typing {
		t.Errorf("after keys on the open list: help = %v, tab = %v, pending = %d, row = %d, column = %d, typing = %v; want the list open and nothing else changed",
			got.showHelp, got.tab, len(got.pending), pos.row, pos.col, pos.search.typing)
	}

	got, _ = play(t, got, "esc", "space")
	if got.showHelp || len(got.pending) != 1 {
		t.Errorf("after esc and space: help = %v, pending = %d, want the list closed and one change", got.showHelp, len(got.pending))
	}
}
