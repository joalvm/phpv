package window

import (
	"context"
	"errors"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
)

// within returns what cmd returns, and fails the test when it does not return.
func within(t *testing.T, cmd tea.Cmd) tea.Msg {
	t.Helper()

	got := make(chan tea.Msg, 1)

	go func() { got <- cmd() }()

	select {
	case msg := <-got:
		return msg
	case <-time.After(5 * time.Second):
		t.Fatal("the command did not return")

		return nil
	}
}

func TestChange_KeepsOnlyTheLastReportOfADownload(t *testing.T) {
	t.Parallel()

	c := newChange(t.Context(), Setup{Columns: 80})

	for received := int64(1); received <= 5; received++ {
		c.report(download.Progress{Received: received, Total: 10})
	}

	if got := (<-c.progress).Received; got != 5 {
		t.Errorf("the report that waits = %d bytes, want the last, 5", got)
	}
}

func TestChange_OneThatEndsAfterItsWindowClosedLeavesNothingWaiting(t *testing.T) {
	t.Parallel()

	began := make(chan struct{})
	c := newChange(t.Context(), Setup{Columns: 80})
	run := c.run(func(ctx context.Context, _ *console.Console, say func(string)) error {
		close(began)
		<-ctx.Done()

		// Nobody listens any more, and none of this waits for a listener.
		c.report(download.Progress{Received: 1, Total: 2})
		c.report(download.Progress{Received: 2, Total: 2})
		say("one")
		say("two")
		_, err := c.ask(console.Text{Key: "screen.quit_working"})

		return err
	}, console.New(console.Options{}))

	ended := make(chan tea.Msg, 1)

	go func() { ended <- run() }()

	<-began
	c.stop()

	if got, ok := within(t, func() tea.Msg { return <-ended }).(FinishedMsg); !ok || got.Err == nil {
		t.Errorf("a change that was stopped ends with %v, want its error", got.Err)
	}

	within(t, c.Listen())
}

func TestChange_OneThatWasStoppedBeforeItBeganDoesNotRun(t *testing.T) {
	t.Parallel()

	c := newChange(t.Context(), Setup{Columns: 80})
	run := c.run(func(context.Context, *console.Console, func(string)) error {
		t.Error("the change ran")

		return nil
	}, console.New(console.Options{}))

	c.stop()

	if got, ok := within(t, run).(FinishedMsg); !ok || !errors.Is(got.Err, context.Canceled) {
		t.Errorf("a change stopped before it began ends with %v, want context.Canceled", got.Err)
	}
}

func TestResultOf_AChangeThatFailsShowsWhatItDidBeforeItsError(t *testing.T) {
	t.Parallel()

	failed := errors.New("boom")
	closing := []string{"  DONE  gd is on."}

	tests := []struct {
		name string
		msg  FinishedMsg
		want *Notice
	}{
		{"stopped", FinishedMsg{Err: context.Canceled, Closing: closing, Outcome: true}, nil},
		{"failed_before_writing", FinishedMsg{Err: failed, Closing: closing}, &Notice{Say: NoticeMsg{Err: failed}}},
		{
			"failed_after_writing",
			FinishedMsg{Err: failed, Closing: closing, Outcome: true},
			&Notice{Printed: closing, Say: NoticeMsg{Err: failed}},
		},
		{"ended", FinishedMsg{Closing: closing}, &Notice{Printed: closing}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := ResultOf(test.msg)
			if diff := cmp.Diff(test.want, got, cmpopts.EquateErrors()); diff != "" {
				t.Errorf("ResultOf() mismatch (-want +got):\n%s", diff)
			}
		})
	}
}
