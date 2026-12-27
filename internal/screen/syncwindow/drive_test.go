package syncwindow

import (
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
)

// driveWait is how long a test waits for a change that runs in the background
// to get where it expects it.
const driveWait = 15 * time.Second

// driver runs a window as the program does: each command runs on its own
// goroutine, and what it returns reaches the model one message at a time. A
// change keeps the commands that listen to it going, which drain cannot.
type driver struct {
	t    *testing.T
	m    Model
	msgs chan tea.Msg

	// quit tells that the window asked the program to end.
	quit bool
}

// driven returns a driver for m.
func driven(t *testing.T, m Model) *driver {
	t.Helper()

	return &driver{t: t, m: m, msgs: make(chan tea.Msg, 256)}
}

// run starts cmd and the commands of the batch that it returns.
func (d *driver) run(cmd tea.Cmd) {
	if cmd == nil {
		return
	}

	go func() {
		msg := cmd()

		if batch, ok := msg.(tea.BatchMsg); ok {
			for _, inner := range batch {
				d.run(inner)
			}

			return
		}

		d.msgs <- msg
	}()
}

// take gives the window msg.
func (d *driver) take(msg tea.Msg) {
	next, cmd := d.m.Update(msg)
	d.m, _ = next.(Model)

	d.run(cmd)
}

// press gives the window the keys, one after the other, with what each starts.
func (d *driver) press(names ...string) *driver {
	d.t.Helper()

	for _, name := range names {
		d.take(keyOf(name))
	}

	return d
}

// until gives the window what the commands return until done says yes, and
// fails when the window does not get there.
func (d *driver) until(done func() bool) Model {
	d.t.Helper()

	deadline := time.After(driveWait)

	for !done() {
		select {
		case msg := <-d.msgs:
			switch msg.(type) {
			case nil, spinner.TickMsg:
			case tea.QuitMsg:
				d.quit = true
			default:
				d.take(msg)
			}
		case <-deadline:
			d.t.Fatalf("the window did not get where the test waits for it:\n%s", shown(d.m))
		}
	}

	return d.m
}
