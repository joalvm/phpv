package screen

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/screen/matrix"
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

// finishedMsg is what a change returns: the error that ended it, if any, and
// what it printed.
type finishedMsg struct {
	job    *job
	err    error
	output string
}

// stoppedMsg tells the screen that the change that it stopped has ended, and
// left nothing half done.
type stoppedMsg struct {
	job *job
}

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

// run runs change in the background and returns what it printed in out when it
// ends. A change that was stopped before it began does not run.
func (j *job) run(change func(ctx context.Context) error, out *bytes.Buffer) tea.Cmd {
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

		return finishedMsg{job: j, err: err, output: out.String()}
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

		return stoppedMsg{job: j}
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

	// progress is how far the download of the change is: with one row that
	// changes the row shows the bar, and with more it shows the spinner.
	progress download.Progress

	spinner spinner.Model
}

// working reports whether a change runs.
func (m Model) working() bool {
	return m.work.job != nil
}

// start runs change in the background, and shows rows as changing. The console
// that change prints on is as wide as the terminal, and a question that it asks
// reaches the user through the screen.
func (m Model) start(rows []string, change func(ctx context.Context, out *console.Console) error) (Model, tea.Cmd) {
	j := newJob(m.ctx, m.width)

	var printed bytes.Buffer

	out := console.New(console.Options{
		Stdout:     &printed,
		Stderr:     io.Discard,
		Translator: m.opts.Translator,
		Color:      m.opts.Color,
		Width:      func() int { return int(j.columns.Load()) },
		Asker:      j.ask,
	})

	m.opts.Feed.attach(j)
	m.work = work{job: j, rows: rows, spinner: spinner.New()}

	run := j.run(func(ctx context.Context) error { return change(ctx, out) }, &printed)

	return m, tea.Batch(run, j.listen(), m.work.spinner.Tick)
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

// relay shows the question of the change that runs, once no other question is
// open: an answer never reaches a question that the user did not read.
func (m Model) relay() Model {
	asked := m.work.asked
	if asked == nil || (m.notice != nil && m.notice.question != nil) {
		return m
	}

	m.work.asked = nil

	return m.ask(asked.text, answering(asked.reply, true), answering(asked.reply, false))
}

// finished takes the end of the change: its last block is the message, or its
// error when it failed, and every tab that shows what the change touches has to
// read again. A change that was stopped says nothing.
func (m Model) finished(msg finishedMsg) (Model, tea.Cmd) {
	if msg.job != m.work.job {
		return m, nil
	}

	m, read := m.ended()
	m.notice = m.resultOf(msg)

	return m, read
}

// ended forgets the change that ran, and makes every tab that shows what it
// may have touched read again.
func (m Model) ended() (Model, tea.Cmd) {
	m.opts.Feed.detach(m.work.job)
	m.work = work{}
	m.diagnosis = m.diagnosis.abandon()
	m.versions = m.versions.abandon()
	m.project = m.project.abandon()

	return m, tea.Batch(m.readHeader(), m.matrix.Reload())
}

// resultOf returns the notice for the end of a change: the error that ended it
// with the message and the hint of its command, or what the change printed
// after its steps.
func (m Model) resultOf(msg finishedMsg) *notice {
	switch {
	case errors.Is(msg.err, context.Canceled):
		return nil
	case msg.err != nil && !errors.Is(msg.err, console.ErrIncomplete):
		return &notice{say: matrix.NoticeMsg{Err: msg.err}}
	}

	if lines := afterSteps(msg.output); len(lines) > 0 {
		return &notice{printed: lines}
	}

	return nil
}

// afterSteps returns the lines that a change printed once it had told its
// steps: everything after the last leader line, which is its result, its
// warnings and what it asks. A change that told no steps has all it printed
// there.
func afterSteps(output string) []string {
	lines := strings.Split(strings.Trim(output, "\n"), "\n")

	first := 0
	for i, line := range lines {
		if console.IsLeader(line) {
			first = i + 1
		}
	}

	lines = lines[first:]
	for len(lines) > 0 && strings.TrimSpace(lines[0]) == "" {
		lines = lines[1:]
	}

	return lines
}

// tickWork turns the spinner of the change that runs.
func (m Model) tickWork(msg spinner.TickMsg) (Model, tea.Cmd) {
	if !m.working() {
		return m, nil
	}

	var cmd tea.Cmd

	m.work.spinner, cmd = m.work.spinner.Update(msg)

	return m, cmd
}

// stopWork stops the change that runs, if one does, and waits until it has.
func (m Model) stopWork() {
	if m.working() {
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

// stopped takes the end of a change that the user stopped by quitting, whether
// its end was heard before or not, and quits. That still asks about the changes
// that wait for ctrl+s, and a user who stays sees what the machine has now.
func (m Model) stopped(msg stoppedMsg) (Model, tea.Cmd) {
	var read tea.Cmd
	if msg.job == m.work.job {
		m, read = m.ended()
	}

	next, quit := m.quit()

	return next, tea.Batch(read, quit)
}
