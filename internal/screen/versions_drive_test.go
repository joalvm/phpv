package screen

import (
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

// driveWait is how long a test waits for a change that runs in the background
// to get where it expects it.
const driveWait = 15 * time.Second

// driver runs a screen as the program does: each command runs on its own
// goroutine, and what it returns reaches the model one message at a time. A
// change that waits for an answer, or for the test, keeps the commands that
// listen to it going, which the sequential helpers of the other tests cannot.
type driver struct {
	t    *testing.T
	m    Model
	msgs chan tea.Msg

	// worked tells that a change has run since the driver began, and quit that
	// the screen asked the program to end.
	worked, quit bool
}

// driven returns a driver for m, which starts with the commands cmd.
func driven(t *testing.T, m Model, cmd tea.Cmd) *driver {
	t.Helper()

	d := &driver{t: t, m: m, msgs: make(chan tea.Msg, 256)}
	d.run(cmd)

	return d
}

// run starts cmd and the commands of the batch that it returns, and drops the
// ticks of the spinners, which the test does not wait for.
func (d *driver) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}

	go func() {
		switch msg := cmd().(type) {
		case nil, spinner.TickMsg:
		case tea.BatchMsg:
			for _, inner := range msg {
				d.run(inner)
			}
		default:
			d.msgs <- msg
		}
	}()
}

// press gives the screen the keys, one after the other, with what each starts.
func (d *driver) press(names ...string) {
	d.t.Helper()

	for _, name := range names {
		next, cmd := d.m.step(press(name))
		d.m = next
		d.worked = d.worked || next.working()

		d.run(cmd)
	}
}

// until gives the screen what the commands return until done says yes of it,
// and fails when the screen does not get there.
func (d *driver) until(done func(Model) bool) Model {
	d.t.Helper()

	deadline := time.After(driveWait)

	for !done(d.m) {
		select {
		case msg := <-d.msgs:
			if _, ends := msg.(tea.QuitMsg); ends {
				d.quit = true
			}

			next, cmd := d.m.step(msg)
			d.m = next
			d.worked = d.worked || next.working()

			d.run(cmd)
		case <-deadline:
			d.t.Fatalf("the screen did not get where the test waits for it:\n%s\nerror: %v", d.m.View().Content, d.m.noticeError())
		}
	}

	return d.m
}

// idle reports that no change runs.
func idle(m Model) bool {
	return !m.working()
}

// asking reports that the screen has a question for the user.
func asking(m Model) bool {
	return m.notice != nil && m.notice.question != nil
}

// noticeError returns the error that the notice holds, if it holds one, so a
// test that fails on a message tells what the message was about.
func (m Model) noticeError() error {
	if m.notice == nil {
		return nil
	}

	return m.notice.say.Err
}

// refreshed reports that no change runs and the tab has read again what the
// change touched.
func refreshed(m Model) bool {
	return idle(m) && !m.versions.reading && !m.versions.stale
}

// on returns the screen as the lines that the user reads, so a test looks for
// the words that it shows.
func on(m Model) string {
	return strings.Join(shown(m), "\n")
}

// finish waits until a change has run and ended and the tab has read again
// what it touched.
func (d *driver) finish() Model {
	d.t.Helper()

	return d.until(func(m Model) bool { return d.worked && refreshed(m) })
}
