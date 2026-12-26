package screen

import (
	"context"
	"errors"
	"io"
	"slices"
	"sync"
	"sync/atomic"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/config"
)

// Feed carries the progress of the downloads that the services report to the
// change that the screen runs, so its row shows the bar. The services are built
// before the screen, with Report as their progress, and the screen attaches
// each change to the feed while it runs.
type Feed struct {
	mu  sync.Mutex
	job *job
}

// Report tells the change that runs how far a download is. Nobody listens while
// no change runs, and a nil Feed hears nothing.
func (f *Feed) Report(progress download.Progress) {
	if f == nil {
		return
	}

	f.mu.Lock()
	running := f.job
	f.mu.Unlock()

	if running != nil {
		running.report(progress)
	}
}

// attach makes j the change that hears the progress. A nil Feed has none.
func (f *Feed) attach(j *job) {
	if f == nil {
		return
	}

	f.mu.Lock()
	f.job = j
	f.mu.Unlock()
}

// detach makes the feed hear no change, if j is the one that it hears.
func (f *Feed) detach(j *job) {
	if f == nil {
		return
	}

	f.mu.Lock()
	if f.job == j {
		f.job = nil
	}
	f.mu.Unlock()
}

// job is one change that runs in the background: the use cases of the features
// block, so the screen starts one as a command and hears from it through
// messages, which carry the job so a message of a change that ended is not taken
// for the one that runs.
type job struct {
	ctx    context.Context
	cancel context.CancelFunc

	// done closes when the change returns.
	done chan struct{}

	// progress holds the last report of a download, and asks the questions
	// that the change puts to the user, which wait for their answer.
	progress chan download.Progress
	asks     chan askMsg

	// columns is the width of the terminal, which the console of the change
	// reads each time it prints, as the screen learns it from the terminal.
	columns atomic.Int64

	// mu guards started and stopped: stop waits for the change only when the
	// change began.
	mu      sync.Mutex
	started bool
	stopped bool
}

// progressMsg is the last report of a download of a change.
type progressMsg struct {
	job      *job
	progress download.Progress
}

// askMsg is a question that a change puts to the user, with where its answer
// goes.
type askMsg struct {
	job   *job
	text  console.Text
	reply chan<- bool
}

// finishedMsg is what a change returns: the error that ended it, if any, what
// it printed after its steps, and whether that tells a result or a warning.
type finishedMsg struct {
	job     *job
	err     error
	closing []string
	outcome bool
}

// stoppedMsg tells the screen that the change that the user stopped by quitting
// has ended, and left nothing half done. Its finishedMsg comes too, before or
// after this one.
type stoppedMsg struct{}

// newJob returns a job under ctx, in a terminal of columns columns.
func newJob(ctx context.Context, columns int) *job {
	ctx, cancel := context.WithCancel(ctx)
	j := &job{
		ctx:      ctx,
		cancel:   cancel,
		done:     make(chan struct{}),
		progress: make(chan download.Progress, 1),
		asks:     make(chan askMsg),
	}

	j.columns.Store(int64(columns))

	return j
}

// report keeps progress as the last report of a download: the one that was not
// heard yet is dropped, since the bar only shows how far the download is now.
func (j *job) report(progress download.Progress) {
	for {
		select {
		case j.progress <- progress:
			return
		default:
		}

		select {
		case <-j.progress:
		default:
		}
	}
}

// ask puts the question of text to the user and waits for the answer, which
// is no when the change is stopped first.
func (j *job) ask(text console.Text) (bool, error) {
	reply := make(chan bool, 1)

	select {
	case j.asks <- askMsg{job: j, text: text, reply: reply}:
	case <-j.ctx.Done():
		return false, j.ctx.Err()
	}

	select {
	case yes := <-reply:
		return yes, nil
	case <-j.ctx.Done():
		return false, j.ctx.Err()
	}
}

// listen waits for the next thing that the change tells the screen: how far a
// download is, or a question. The screen asks for it again after each one, as
// long as the change runs. It returns nothing when the change ends.
func (j *job) listen() tea.Cmd {
	return func() tea.Msg {
		select {
		case progress := <-j.progress:
			return progressMsg{job: j, progress: progress}
		case asked := <-j.asks:
			return asked
		case <-j.done:
			return nil
		case <-j.ctx.Done():
			return nil
		}
	}
}

// run runs change in the background and returns what it printed on out after
// its steps when it ends. A change that was stopped before it began does not
// run.
func (j *job) run(change func(ctx context.Context) error, out *console.Console) tea.Cmd {
	return func() tea.Msg {
		defer close(j.done)

		j.mu.Lock()
		stopped := j.stopped
		j.started = !stopped
		j.mu.Unlock()

		if stopped {
			return finishedMsg{job: j, err: context.Canceled}
		}

		err := change(j.ctx)

		return finishedMsg{job: j, err: err, closing: out.Closing(), outcome: out.HasOutcome()}
	}
}

// stop ends the change and waits until it has returned, so what it was writing
// is undone or finished when stop does. It may be called more than once.
func (j *job) stop() {
	j.mu.Lock()
	j.stopped = true
	started := j.started
	j.mu.Unlock()

	j.cancel()

	if started {
		<-j.done
	}
}

// stopping returns the command that stops the change and tells the screen when
// it has.
func (j *job) stopping() tea.Cmd {
	return func() tea.Msg {
		j.stop()

		return stoppedMsg{}
	}
}

// work is the change that the screen runs, if it runs one, and what the rows
// that it changes show.
type work struct {
	job *job

	// rows are the rows that show that they change, by the name that their tab
	// gives them.
	rows []string

	// asked is the question that the change put to the user and that the screen
	// has not shown yet, or nil.
	asked *askMsg

	// after returns what Extensions and Settings get when a save ends, with an
	// error or with none. It is nil for any other change, whose end the screen
	// tells.
	after func(err error) tea.Msg

	// again is how a save or an update runs again over the php.ini files that
	// someone edited by hand, when a yes asks for it, or nil for a change that
	// writes none.
	again againMsg

	// progress is how far the download of the change is: with one row that
	// changes the row shows the bar, and with more it shows the spinner.
	progress download.Progress

	spinner spinner.Model

	// composer is what the tab Composer shows of a change of its own, or nil.
	composer *composerWork
}

// changes reports whether a change that runs is on the row called name.
func (m Model) changes(name string) bool {
	return m.working() && slices.Contains(m.work.rows, name)
}

// working reports whether a change runs, which a save does until the layers
// are read again.
func (m Model) working() bool {
	return m.work.job != nil || m.config.Busy()
}

// start runs change in the background, and shows rows as changing. The console
// that change prints on is as wide as the terminal, and a question that it asks
// reaches the user through the screen.
func (m Model) start(rows []string, change func(ctx context.Context, out *console.Console) error) (Model, tea.Cmd) {
	j := newJob(m.ctx, m.width)

	width := func() int { return int(j.columns.Load()) }
	out := console.New(console.Options{
		Stdout:      io.Discard,
		Stderr:      io.Discard,
		Translator:  m.opts.Translator,
		Color:       m.opts.Color,
		StderrColor: m.opts.Color,
		Width:       width,
		StderrWidth: width,
		Asker:       j.ask,
	})

	m.opts.Feed.attach(j)
	m.work = work{job: j, rows: rows, spinner: spinner.New()}

	run := j.run(func(ctx context.Context) error { return change(ctx, out) }, out)

	return m, tea.Batch(run, j.listen(), m.work.spinner.Tick)
}

// saveChanges saves the changes of Extensions and Settings as the change that
// runs.
func (m Model) saveChanges(msg config.SaveMsg) (Model, tea.Cmd) {
	var saved config.SavedMsg

	m, cmd := m.start(nil, func(ctx context.Context, _ *console.Console) error {
		saved = msg.Run(ctx)

		return saved.Err
	})

	m.work.after = func(err error) tea.Msg {
		saved.Err = err

		return saved
	}
	m.work.again = func(m Model) (Model, tea.Cmd) {
		var cmd tea.Cmd

		m.config, cmd = m.config.Overwrite()

		return m, cmd
	}

	return m, cmd
}

// heard takes what the running change tells the screen, and listens for the
// next thing.
func (m Model) heard(msg tea.Msg) (Model, tea.Cmd) {
	switch msg := msg.(type) {
	case progressMsg:
		if msg.job != m.work.job {
			return m, nil
		}

		m.work.progress = msg.progress

		return m, m.work.job.listen()
	case askMsg:
		if msg.job != m.work.job {
			return m, nil
		}

		m.work.asked = &msg

		return m, m.work.job.listen()
	}

	return m, nil
}

// finished takes the end of the change: its last block is the message, or its
// error when it failed, and every tab that shows what the change touches has to
// read again. A change that was stopped says nothing, a save tells its own
// end, and a save or an update that stopped at a php.ini edited by hand asks
// about it.
func (m Model) finished(msg finishedMsg) (Model, tea.Cmd) {
	if msg.job != m.work.job {
		return m, nil
	}

	after, again, composed := m.work.after, m.work.again, m.work.composer

	msg.job.cancel()
	m.opts.Feed.detach(msg.job)
	m.work = work{}

	if edited, ok := errors.AsType[*phpini.EditedError](msg.err); ok && again != nil {
		return m.askOverwrite(edited.Files, after, again)
	}

	if after != nil {
		return m.forward(after(msg.err))
	}

	if result := m.resultOf(msg); result != nil {
		m = m.tell(result)
	}

	m.diagnosis.abandon()
	m.versions.abandon()
	m.composer.abandon()
	m = m.addEnded(composed, msg.err)

	return m, tea.Batch(m.readHeader(), m.config.Reload())
}

// resultOf returns the notice for the end of a change: what the change printed
// after its steps and the error that ended it, with the message and the hint
// of its command. A change that failed with no result and no warning to tell
// shows its error alone.
func (m Model) resultOf(msg finishedMsg) *notice {
	failed := msg.err != nil && !errors.Is(msg.err, console.ErrIncomplete)

	switch {
	case errors.Is(msg.err, context.Canceled):
		return nil
	case failed && msg.outcome:
		return &notice{printed: msg.closing, say: config.NoticeMsg{Err: msg.err}}
	case failed:
		return &notice{say: config.NoticeMsg{Err: msg.err}}
	case len(msg.closing) > 0:
		return &notice{printed: msg.closing}
	}

	return nil
}

// tickWork turns the spinner of the change that runs.
func (m Model) tickWork(msg spinner.TickMsg) (Model, tea.Cmd) {
	if m.work.job == nil {
		return m, nil
	}

	var cmd tea.Cmd

	m.work.spinner, cmd = m.work.spinner.Update(msg)

	return m, cmd
}

// stopWork stops the change that runs, if one does, and waits until it has.
func (m Model) stopWork() {
	if m.work.job != nil {
		m.work.job.stop()
	}
}

// answering returns the command that gives answer to the change that waits for
// it.
func answering(reply chan<- bool, answer bool) tea.Cmd {
	return func() tea.Msg {
		reply <- answer

		return nil
	}
}

// resize tells the console of the change that runs how wide the terminal is.
func (w work) resize(columns int) {
	if w.job != nil {
		w.job.columns.Store(int64(columns))
	}
}
