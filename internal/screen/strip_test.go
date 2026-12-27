package screen

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/window"
)

func TestQuit_QWithPendingChangesAsksFirstAndEveryTabCountsItsOwn(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	m := pressed(t, f.on(t, Extensions), turnsOnGD("3", "q")...)
	if got := text(m); !strings.Contains(got, "Quit and drop 1 change that is not saved?   y yes   n no") {
		t.Errorf("q on another tab with a change pending shows:\n%s", got)
	}
}

func TestAnswer_ATableOfKeys(t *testing.T) {
	t.Parallel()

	tests := []struct {
		lang     i18n.Lang
		key      string
		quits    bool
		asking   bool
		pending  int
		location Tab
	}{
		{i18n.English, "y", true, false, 1, Extensions},
		{i18n.English, "Y", true, false, 1, Extensions},
		{i18n.English, "n", false, false, 1, Extensions},
		{i18n.English, "esc", false, false, 1, Extensions},
		{i18n.English, "x", false, true, 1, Extensions},
		{i18n.English, "tab", false, true, 1, Extensions},
		{i18n.English, "4", false, true, 1, Extensions},
		{i18n.English, "q", false, true, 1, Extensions},
		{i18n.English, "s", false, true, 1, Extensions},
		{"es", "s", true, false, 1, Extensions},
		{"es", "n", false, false, 1, Extensions},
		{"es", "y", false, true, 1, Extensions},
	}

	for _, test := range tests {
		t.Run(fmt.Sprintf("%s_%s", test.lang, test.key), func(t *testing.T) {
			t.Parallel()

			m := pressed(t, newFixture(t, test.lang).on(t, Extensions), turnsOnGD("q")...)

			next, cmd := m.step(press(test.key))
			got := next

			if quits(cmd) != test.quits {
				t.Errorf("%s answers with quit = %v, want %v", test.key, quits(cmd), test.quits)
			}

			if asking := got.asking(); asking != test.asking {
				t.Errorf("%s leaves the question open = %v, want %v", test.key, asking, test.asking)
			}

			if got.pending() != test.pending || got.tab != test.location {
				t.Errorf("%s leaves %d changes pending on tab %d, want %d on tab %d", test.key, got.pending(), got.tab, test.pending, test.location)
			}
		})
	}
}

func TestNotice_AMessageGoesAwayWithTheNextKeyThatDoesItsWork(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	m := updated(f.on(t, Extensions), window.NoticeMsg{Kind: window.Done, Text: console.Text{Key: "screen.nothing_changed"}})
	if got := text(m); !strings.Contains(got, "DONE") {
		t.Fatalf("the screen does not show the message:\n%s", got)
	}

	m = pressed(t, m, "1")
	if got := text(m); strings.Contains(got, "DONE") || m.tab != Versions {
		t.Errorf("after 1 the message is still there or the tab did not change (tab %d):\n%s", m.tab, got)
	}
}

func TestNotice_AQuestionOfANarrowTerminalGoesOnUnderItsFirstWord(t *testing.T) {
	t.Parallel()

	m := pressed(t, newFixture(t, i18n.English).opened(t, 40, 10), turnsOnGD("q")...)

	var asked []string

	for _, line := range shown(m) {
		if strings.Contains(line, "Quit") || strings.Contains(line, "saved?") {
			asked = append(asked, line)
		}
	}

	want := []string{"  Quit and drop 1 change that is not", "  saved?   y yes   n no"}
	if diff := cmp.Diff(want, asked); diff != "" {
		t.Errorf("the question in 40 columns (-want +got):\n%s", diff)
	}
}

func TestNotice_AMessageWaitsForTheAnswerOfTheQuestionThatIsOpen(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	asked := updated(pressed(t, f.on(t, Extensions), turnsOnGD("q")...), window.NoticeMsg{Kind: window.Done, Text: console.Text{Key: "screen.nothing_changed"}})
	if got := text(asked); !strings.Contains(got, "Quit and drop 1 change") || strings.Contains(got, "DONE") {
		t.Fatalf("a message took the place of the question:\n%s", got)
	}

	if got := text(pressed(t, asked, "n")); !strings.Contains(got, "DONE") {
		t.Errorf("the message is not on the screen after the answer:\n%s", got)
	}
}

func TestNotice_TheQuestionOfAChangeComesBeforeAMessage(t *testing.T) {
	t.Parallel()

	m := newFixture(t, i18n.English).on(t, Extensions)
	m, _ = m.start(nil, func(context.Context, *console.Console) error { return nil })

	reply := make(chan bool, 1)
	said := updated(m, window.NoticeMsg{Kind: window.Done, Text: console.Text{Key: "screen.nothing_changed"}})
	asked := updated(said, window.AskMsg{Change: m.work.Change, Text: console.Text{Key: "screen.quit_working"}, Reply: reply})

	if !asked.asking() {
		t.Fatalf("the question of the change is not on the screen:\n%s", text(asked))
	}

	answered := pressed(t, asked, "y")
	if got := text(answered); !<-reply || !strings.Contains(got, "DONE") {
		t.Errorf("after a yes the message is not back:\n%s", got)
	}
}

func TestResult_AChangeThatFailsShowsWhatItDidBeforeItsError(t *testing.T) {
	t.Parallel()

	failed := errors.New("boom")
	closing := []string{"  DONE  gd is on."}

	tests := []struct {
		name string
		msg  window.FinishedMsg
		want *window.Notice
	}{
		{"stopped", window.FinishedMsg{Err: context.Canceled, Closing: closing, Outcome: true}, nil},
		{"failed_before_writing", window.FinishedMsg{Err: failed, Closing: closing}, &window.Notice{Say: window.NoticeMsg{Err: failed}}},
		{
			"failed_after_writing",
			window.FinishedMsg{Err: failed, Closing: closing, Outcome: true},
			&window.Notice{Printed: closing, Say: window.NoticeMsg{Err: failed}},
		},
		{"ended", window.FinishedMsg{Closing: closing}, &window.Notice{Printed: closing}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := resultOf(test.msg)
			if diff := cmp.Diff(test.want, got, cmpopts.EquateErrors()); diff != "" {
				t.Errorf("resultOf() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}

func TestView_ANoticeThatDoesNotFitKeepsItsErrorAndItsHint(t *testing.T) {
	t.Parallel()

	m := newFixture(t, i18n.English).on(t, Extensions)
	m.opts.Errors = errorsOfScreen()

	var printed []string
	for line := range 40 {
		printed = append(printed, fmt.Sprintf("  warning %d", line))
	}

	m = m.tell(&window.Notice{Printed: printed, Say: window.NoticeMsg{Err: &phpini.RenameError{Versions: []string{"8.4"}, Err: errors.New("busy")}}})

	got := strings.Join(strings.Fields(text(m)), " ")
	for _, want := range []string{"warning 39", "ERROR", "could not be replaced", "run the same command again"} {
		if !strings.Contains(got, want) {
			t.Errorf("an 80x24 screen lacks %q of its notice:\n%s", want, text(m))
		}
	}

	if strings.Contains(got, "warning 0 ") {
		t.Errorf("an 80x24 screen kept the first block and cut the error:\n%s", text(m))
	}
}
