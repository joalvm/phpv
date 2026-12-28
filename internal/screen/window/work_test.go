package window

import (
	"context"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
)

// idle is a change that does nothing.
func idle(context.Context, *console.Console, func(string)) error { return nil }

func TestWork_TakesWhatItsChangeTellsAndNothingOfAnother(t *testing.T) {
	t.Parallel()

	look := lookOf(t, "en")
	feed := &Feed{}
	setup := Setup{Feed: feed, Columns: 80, Translator: look.Translator, Cancelable: true}
	ended, _ := Start(t.Context(), setup, idle)
	running, _ := Start(t.Context(), setup, idle)

	late := []tea.Msg{
		ProgressMsg{Change: ended.Change, Progress: download.Progress{Received: 1, Total: 2}},
		SaidMsg{Change: ended.Change, Line: "late"},
		AskMsg{Change: ended.Change},
	}
	for _, msg := range late {
		got, cmd := running.Update(msg)
		if got.Progress.Received != 0 || got.Said != "" || got.Asked != nil || cmd != nil {
			t.Errorf("%T of a change that ended changes the work", msg)
		}
	}

	said, cmd := running.Update(SaidMsg{Change: running.Change, Line: "  one line  "})
	if said.Said != "one line" || cmd == nil {
		t.Errorf("a line of the change: said = %q and listens again = %t", said.Said, cmd != nil)
	}

}

func TestWork_EndsWithItsChangeAndGivesUpTheFeed(t *testing.T) {
	t.Parallel()

	feed := &Feed{}
	setup := Setup{Feed: feed, Columns: 80, Translator: lookOf(t, "en").Translator, Cancelable: true}
	ended, _ := Start(t.Context(), setup, idle)
	running, _ := Start(t.Context(), setup, idle)

	if !running.Ends(FinishedMsg{Change: running.Change}) || running.Ends(FinishedMsg{Change: ended.Change}) {
		t.Error("the work does not tell its end from the one of another change")
	}

	if !feed.Attached() {
		t.Fatal("the feed hears no change while one runs")
	}

	running.Close(feed)

	if feed.Attached() || running.Change.ctx.Err() == nil {
		t.Error("the change that ended is still heard or its context is alive")
	}
}

func TestWork_WithoutAChangeDoesNothing(t *testing.T) {
	t.Parallel()

	var none Work

	none.Stop()
	none.Close(nil)
	none.Resize(20)

	if none.Running() || !none.Cancelable() || none.Stopping() != nil {
		t.Errorf("running = %t and cancelable = %t without a change", none.Running(), none.Cancelable())
	}
}

func TestWork_AChangeThatCannotBeCancelledSaysSo(t *testing.T) {
	t.Parallel()

	look := lookOf(t, "en")
	setup := Setup{Columns: 80, Translator: look.Translator}

	work, _ := Start(t.Context(), setup, idle)
	if work.Cancelable() {
		t.Error("a change that starts as one that is never stopped says it can be")
	}

	if got := within(t, work.Stopping()); got != (StoppedMsg{}) {
		t.Errorf("Stopping() = %v, want StoppedMsg", got)
	}
}
