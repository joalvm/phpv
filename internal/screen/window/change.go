package window

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
)

// Change is one change that runs in the background: the use cases of the
// features block, so a window starts one as a command and hears from it through
// messages, which carry the change so a message of one that ended is not taken
// for the one that runs.
type Change struct {
	ctx    context.Context
	cancel context.CancelFunc

	// done closes when the change returns.
	done chan struct{}

	// progress holds the last report of a download, said the last line that
	// the change said, and asks the questions that the change puts to the
	// user, which wait for their answer.
	progress chan download.Progress
	said     chan string
	asks     chan AskMsg

	// columns is the width of the terminal, which the console of the change
	// reads each time it prints, as the window learns it from the terminal.
	columns atomic.Int64

	cancelable bool

	// mu guards started and stopped: stop waits for the change only when the
	// change began.
	mu      sync.Mutex
	started bool
	stopped bool
}

// ProgressMsg is the last report of a download of a change.
type ProgressMsg struct {
	Change   *Change
	Progress download.Progress
}

// AskMsg is a question that a change puts to the user, with where its answer
// goes.
type AskMsg struct {
	Change *Change
	Text   console.Text
	Reply  chan<- bool
}

// SaidMsg is a line that a change said.
type SaidMsg struct {
	Change *Change
	Line   string
}

// FinishedMsg is what a change returns: the error that ended it, if any, what
// it printed after its steps, and whether that tells a result or a warning.
type FinishedMsg struct {
	Change  *Change
	Err     error
	Closing []string
	Outcome bool
}

// StoppedMsg tells the window that the change that the user stopped by quitting
// has ended, and left nothing half done. Its FinishedMsg comes too, before or
// after this one.
type StoppedMsg struct{}

// newChange returns a change under ctx, in the terminal of setup.
func newChange(ctx context.Context, setup Setup) *Change {
	ctx, cancel := context.WithCancel(ctx)
	c := &Change{
		ctx:        ctx,
		cancel:     cancel,
		done:       make(chan struct{}),
		progress:   make(chan download.Progress, 1),
		said:       make(chan string, 1),
		asks:       make(chan AskMsg),
		cancelable: setup.Cancelable,
	}

	c.columns.Store(int64(setup.Columns))

	return c
}

// Done closes when the change returns.
func (c *Change) Done() <-chan struct{} {
	return c.done
}

// Err returns why the context of the change is done, or nil while it is alive:
// the window closes it once the change ended.
func (c *Change) Err() error {
	return c.ctx.Err()
}

// latest keeps value as the last one on values, which holds one: the one that
// was not heard yet is dropped, since a window only shows how the change is
// now.
func latest[T any](values chan T, value T) {
	for {
		select {
		case values <- value:
			return
		default:
		}

		select {
		case <-values:
		default:
		}
	}
}

// report keeps progress as the last report of a download.
func (c *Change) report(progress download.Progress) {
	latest(c.progress, progress)
}

// say keeps line as the last one that the change said.
func (c *Change) say(line string) {
	latest(c.said, line)
}

// ask puts the question of text to the user and waits for the answer, which
// is no when the change is stopped first.
func (c *Change) ask(text console.Text) (bool, error) {
	reply := make(chan bool, 1)

	select {
	case c.asks <- AskMsg{Change: c, Text: text, Reply: reply}:
	case <-c.ctx.Done():
		return false, c.ctx.Err()
	}

	select {
	case yes := <-reply:
		return yes, nil
	case <-c.ctx.Done():
		return false, c.ctx.Err()
	}
}

// Listen waits for the next thing that the change tells the window: how far a
// download is, a line, or a question. The window asks for it again after each
// one, as long as the change runs. It returns nothing when the change ends.
func (c *Change) Listen() tea.Cmd {
	return func() tea.Msg {
		select {
		case progress := <-c.progress:
			return ProgressMsg{Change: c, Progress: progress}
		case line := <-c.said:
			return SaidMsg{Change: c, Line: line}
		case asked := <-c.asks:
			return asked
		case <-c.done:
			return nil
		case <-c.ctx.Done():
			return nil
		}
	}
}

// run runs run in the background and returns what it printed on out after its
// steps when it ends. A change that was stopped before it began does not run.
func (c *Change) run(run Run, out *console.Console) tea.Cmd {
	return func() tea.Msg {
		defer close(c.done)

		c.mu.Lock()
		stopped := c.stopped
		c.started = !stopped
		c.mu.Unlock()

		if stopped {
			return FinishedMsg{Change: c, Err: context.Canceled}
		}

		err := run(c.ctx, out, c.say)

		return FinishedMsg{Change: c, Err: err, Closing: out.Closing(), Outcome: out.HasOutcome()}
	}
}

// stop ends the change and waits until it has returned, so what it was writing
// is undone or finished when stop does. It may be called more than once.
func (c *Change) stop() {
	c.mu.Lock()
	c.stopped = true
	started := c.started
	c.mu.Unlock()

	c.cancel()

	if started {
		<-c.done
	}
}

// ResultOf returns the notice for the end of a change: what the change printed
// after its steps and the error that ended it, with the message and the hint
// of its command. A change that failed with no result and no warning to tell
// shows its error alone, and one that was stopped says nothing.
func ResultOf(msg FinishedMsg) *Notice {
	failed := msg.Err != nil && !errors.Is(msg.Err, console.ErrIncomplete)

	switch {
	case errors.Is(msg.Err, context.Canceled):
		return nil
	case failed && msg.Outcome:
		return &Notice{Printed: msg.Closing, Say: NoticeMsg{Err: msg.Err}}
	case failed:
		return &Notice{Say: NoticeMsg{Err: msg.Err}}
	case len(msg.Closing) > 0:
		return &Notice{Printed: msg.Closing}
	}

	return nil
}

// Answer returns the command that gives yes to the change that waits for it on
// reply.
func Answer(reply chan<- bool, yes bool) tea.Cmd {
	return func() tea.Msg {
		reply <- yes

		return nil
	}
}
