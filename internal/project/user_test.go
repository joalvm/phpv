package project

import (
	"bytes"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
)

// testWait bounds every wait of these tests. A wait runs out only when the
// command does not do what it should, never because the machine is slow.
const testWait = 10 * time.Second

// The keys of a terminal, as the bytes that it sends.
const (
	keyDown  = "\x1b[B"
	keyUp    = "\x1b[A"
	keySpace = " "
	keyEnter = "\r"
	keyEsc   = "\x1b"
	keyCtrlC = "\x03"
)

// lockedBuffer takes what a command writes on both of its streams, which one
// goroutine writes and another one reads. Their order is the one that a
// terminal shows.
type lockedBuffer struct {
	mu   sync.Mutex
	data bytes.Buffer
}

// Write adds p to the buffer.
func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.data.Write(p)
}

// String returns what was written.
func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.data.String()
}

// keyboard is the stdin of a user. It gives each key to the newest read, and
// ends the older ones. A box that ended leaves the read of its input waiting,
// as every box does when its input is no terminal file, and a pipe would give
// the next key to that read and not to the box that follows.
type keyboard struct {
	mu      sync.Mutex
	turn    *sync.Cond
	waiting chan string
	closed  bool
}

// newKeyboard returns a keyboard that no read waits at.
func newKeyboard() *keyboard {
	k := &keyboard{}
	k.turn = sync.NewCond(&k.mu)

	return k
}

// Read waits for the next key, and gives it in p. It fails with io.EOF when a
// newer read has taken its place, or the keyboard is closed.
func (k *keyboard) Read(p []byte) (int, error) {
	keys := make(chan string, 1)

	k.mu.Lock()

	if k.closed {
		k.mu.Unlock()

		return 0, io.EOF
	}

	if k.waiting != nil {
		close(k.waiting)
	}

	k.waiting = keys
	k.turn.Broadcast()
	k.mu.Unlock()

	key, open := <-keys
	if !open {
		return 0, io.EOF
	}

	return copy(p, key), nil
}

// Write presses the key that p holds, once a read waits for it.
func (k *keyboard) Write(p []byte) (int, error) {
	k.mu.Lock()
	defer k.mu.Unlock()

	for k.waiting == nil && !k.closed {
		k.turn.Wait()
	}

	if k.closed {
		return 0, io.ErrClosedPipe
	}

	k.waiting <- string(p)
	k.waiting = nil

	return len(p), nil
}

// Close ends the read that waits, and every one that follows.
func (k *keyboard) Close() error {
	k.mu.Lock()
	defer k.mu.Unlock()

	k.closed = true
	if k.waiting != nil {
		close(k.waiting)
		k.waiting = nil
	}

	k.turn.Broadcast()

	return nil
}

// user is a person at a terminal who runs phpv: the keys that they press go to
// stdin, and what the command writes on either stream is the screen.
type user struct {
	t    *testing.T
	keys *keyboard
	out  *lockedBuffer
	code chan int
}

// sit runs phpv with args in the working folder dir, on the machine, for a
// user at a terminal, and returns the user. The command waits for their keys.
func (m machine) sit(t *testing.T, l consoletest.Look, dir string, args ...string) *user {
	t.Helper()

	return m.sitOn(t, l, dir, func(opts *console.Options) { opts.StdinIsTerminal, opts.StderrIsTerminal = true, true }, args...)
}

// sitOn is sit for a console that setUp changes, like one whose stdin is no
// terminal.
func (m machine) sitOn(t *testing.T, l consoletest.Look, dir string, setUp func(*console.Options), args ...string) *user {
	t.Helper()

	keys := newKeyboard()
	out := &lockedBuffer{}
	opts := console.Options{Stdout: out, Stderr: out, Stdin: keys}

	setUp(&opts)

	c, translator := newConsole(t, l, opts, args)

	u := &user{t: t, keys: keys, out: out, code: make(chan int, 1)}

	// The command ends by itself, or when the test fails and closes the keys.
	t.Cleanup(func() { _ = keys.Close() })

	go func() { u.code <- m.execute(translator, c, dir, args) }()

	return u
}

// sitAt runs steps for a user at a terminal, for a run whose report is the one
// given: its steps are those of phpv sync that print and ask, and no project
// of a folder gives the report, as it does for sit.
func sitAt(t *testing.T, l consoletest.Look, report Report, steps func(commands, *session) error) *user {
	t.Helper()

	keys := newKeyboard()
	out := &lockedBuffer{}
	opts := console.Options{Stdout: out, Stderr: out, Stdin: keys, StdinIsTerminal: true, StderrIsTerminal: true}

	c, translator := newConsole(t, l, opts, nil)
	u := &user{t: t, keys: keys, out: out, code: make(chan int, 1)}

	t.Cleanup(func() { _ = keys.Close() })

	go func() {
		err := steps(commands{texts: translator, out: c}, &session{report: report})
		u.code <- c.Report(err, errorTable())
	}()

	return u
}

// press presses the keys one after the other, each one when the command read
// the one before.
func (u *user) press(keys ...string) {
	u.t.Helper()

	for _, key := range keys {
		if _, err := io.WriteString(u.keys, key); err != nil {
			u.t.Fatalf("press %q: %v", key, err)
		}
	}
}

// waitFor waits until the screen shows text.
func (u *user) waitFor(text string) {
	u.t.Helper()

	deadline := time.After(testWait)
	tick := time.NewTicker(5 * time.Millisecond)

	defer tick.Stop()

	for !strings.Contains(consoletest.Shown(u.out.String()), text) {
		select {
		case <-tick.C:
		case <-deadline:
			u.t.Fatalf("the screen never showed %q, only:\n%s", text, consoletest.Shown(u.out.String()))
		}
	}
}

// screen returns what the screen shows now, without colors.
func (u *user) screen() string {
	return consoletest.Shown(u.out.String())
}

// finish waits until the command ends and returns its run.
func (u *user) finish() result {
	u.t.Helper()

	select {
	case code := <-u.code:
		return result{stdout: u.out.String(), code: code}
	case <-time.After(testWait):
		u.t.Fatalf("the command did not end, and the screen shows:\n%s", u.screen())

		return result{}
	}
}

// filesUnder returns the text of every layer and every php.ini under root, by
// path.
func filesUnder(t *testing.T, root string) map[string]string {
	t.Helper()

	files := map[string]string{}

	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() || !slices.Contains([]string{".toml", ".ini"}, filepath.Ext(path)) {
			return err
		}

		data, err := os.ReadFile(path)
		files[path] = string(data)

		return err
	})
	if err != nil {
		t.Fatalf("read the files under %s: %v", root, err)
	}

	return files
}
