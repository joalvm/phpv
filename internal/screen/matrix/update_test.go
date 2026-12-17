package matrix

import (
	"context"
	"errors"
	"testing"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

// loadedModel returns the model of a screen in lang that has read versions
// and found active as the active one, or none when it is empty, without
// running a program.
func loadedModel(t *testing.T, lang i18n.Lang, versions []string, active string) Model {
	t.Helper()

	var effective *string
	if active != "" {
		effective = &active
	}

	next, _ := New(context.Background(), Options{Translator: translator(t, lang)}).Update(loadedMsg{
		extensions: phpini.ExtensionMatrix{Versions: versions},
		settings:   phpini.SettingMatrix{Versions: versions, EffectiveVersion: effective},
	})

	return next
}

// withPending returns m with n pending changes, in n cells of the global
// layer.
func withPending(m Model, n int) Model {
	for _, name := range []string{"gd", "xdebug", "opcache"}[:n] {
		m.pending[cellKey{face: Extensions, layer: "global", name: name}] = pendingCell{state: phpini.ExtensionOn}
	}

	return m
}

// play presses keys one after another on m, and returns the model.
func play(t *testing.T, m Model, keys ...string) Model {
	t.Helper()

	for _, name := range keys {
		m, _ = m.Update(press(name))
	}

	return m
}

// playNotes presses keys one after another on m, and returns the model and
// the notices that the presses made it send.
func playNotes(t *testing.T, m Model, keys ...string) (Model, []NoticeMsg) {
	t.Helper()

	var notes []NoticeMsg

	for _, name := range keys {
		m, _ = m.update(press(name))
		if m.notice != nil {
			notes = append(notes, *m.notice)
			m.notice = nil
		}
	}

	return m, notes
}

// noticesOf runs cmd, and the commands of the batches that it returns, and
// gives the notices that the matrix sent.
func noticesOf(cmd tea.Cmd) []NoticeMsg {
	var notices []NoticeMsg

	for _, msg := range messagesOf(cmd) {
		if notice, ok := msg.(NoticeMsg); ok {
			notices = append(notices, notice)
		}
	}

	return notices
}

// messagesOf runs cmd without waiting for the spinner, and gives what it and
// the commands of its batches return.
func messagesOf(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	switch msg := cmd().(type) {
	case tea.BatchMsg:
		var msgs []tea.Msg
		for _, inner := range msg {
			msgs = append(msgs, messagesOf(inner)...)
		}

		return msgs
	case spinner.TickMsg:
		return nil
	default:
		return []tea.Msg{msg}
	}
}

func TestUpdate_AFailedFirstReadTellsTheScreen(t *testing.T) {
	t.Parallel()

	boom := errors.New("the layers cannot be read")
	m := New(context.Background(), Options{Translator: translator(t, i18n.English)})

	_, cmd := m.Update(loadedMsg{err: boom})

	var failed []FailedMsg

	for _, msg := range messagesOf(cmd) {
		if f, ok := msg.(FailedMsg); ok {
			failed = append(failed, f)
		}
	}

	if len(failed) != 1 || !errors.Is(failed[0].Err, boom) {
		t.Errorf("a failed first read sent %+v, want one FailedMsg with %v", failed, boom)
	}
}

func TestResize_KeepsTheRoomItIsGiven(t *testing.T) {
	t.Parallel()

	got := loadedModel(t, i18n.English, []string{"8.5"}, "8.5").Resize(100, 30)
	if got.width != 100 || got.height != 30 {
		t.Errorf("the size after Resize(100, 30) = %dx%d, want 100x30", got.width, got.height)
	}
}

func TestUpdate_TheSpinnerTurnsOnlyWhileItReads(t *testing.T) {
	t.Parallel()

	reading := New(context.Background(), Options{Translator: translator(t, i18n.English)})
	loaded := loadedModel(t, i18n.English, nil, "")

	tests := []struct {
		name     string
		model    Model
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

func TestUpdate_EscClosesTheFilterBeforeItDropsTheChanges(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		keys        []string
		wantPending int
		wantFilter  bool
	}{
		{"esc_drops_the_changes", []string{"esc"}, 0, false},
		{"esc_closes_the_open_filter_first", []string{"/", "x", "esc"}, 2, false},
		{"a_second_esc_drops_the_changes", []string{"/", "x", "esc", "esc"}, 0, false},
		{"a_kept_filter_closes_too", []string{"/", "x", "enter", "esc"}, 2, false},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			start := withPending(loadedModel(t, i18n.English, []string{"8.5"}, "8.5"), 2)

			got := play(t, start, test.keys...)
			if len(got.pending) != test.wantPending || got.position().search.active() != test.wantFilter {
				t.Errorf("after %v: %d pending changes and a filter = %v, want %d and %v",
					test.keys, len(got.pending), got.position().search.active(), test.wantPending, test.wantFilter)
			}
		})
	}
}
