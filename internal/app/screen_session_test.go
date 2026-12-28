package app_test

import (
	"bytes"
	"io"
	"maps"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/app"
)

// syncBuffer is a writer that the program of a screen fills while the test
// reads what it holds.
type syncBuffer struct {
	mu   sync.Mutex
	data bytes.Buffer
}

// Write adds p to the buffer.
func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.data.Write(p)
}

// String returns everything that was written so far.
func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.data.String()
}

// withoutEscapes returns text with its escape sequences taken out, so what
// a terminal would show stays.
func withoutEscapes(text string) string {
	sequences := regexp.MustCompile("\x1b\\[[0-9;:?<=>]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)|\x1b[()][0-9A-B]|\x1b[=>]")

	return sequences.ReplaceAllString(text, "")
}

// setsColor reports whether the parameter of an SGR sequence sets a color:
// a foreground or a background of the 16 colors, or the start of one of
// the 256 or of true color.
func setsColor(param string) bool {
	n, err := strconv.Atoi(param)

	return err == nil && (n >= 30 && n <= 38 || n >= 40 && n <= 48 || n >= 90 && n <= 97 || n >= 100 && n <= 107)
}

// painted reports whether text sets a color, which bold and reverse video
// do not.
func painted(text string) bool {
	for _, match := range regexp.MustCompile("\x1b\\[([0-9;:]*)m").FindAllStringSubmatch(text, -1) {
		for _, param := range strings.FieldsFunc(match[1], func(r rune) bool { return r == ';' || r == ':' }) {
			if setsColor(param) {
				return true
			}
		}
	}

	return false
}

// session is the full screen of phpv that a test types into, as its input
// and its output are two terminals.
type session struct {
	t      *testing.T
	typed  *io.PipeWriter
	stdout *syncBuffer
	stderr *syncBuffer
	code   chan int
}

// sessionWait bounds every wait of a session. A wait runs out only when the
// screen never shows what the test waits for.
const sessionWait = 30 * time.Second

// lockWait is how long a screen of a session waits for the lock of the
// phpv folder, which only a test that holds it makes it wait for.
const lockWait = 50 * time.Millisecond

// terminalSize is what a terminal reports to a program that asks for its
// size: 200 columns by 30 rows, wide enough that no line of the footer
// wraps.
const terminalSize = "\x1b[8;30;200t"

// resizeEvery is how often a wait types the size of the terminal again. A
// program whose output is no terminal starts with a size of 0 by 0, which
// it sends itself as a message that may come after the report, and then
// the screen is blank until the next report.
const resizeEvery = 250 * time.Millisecond

// openScreen starts phpv with args on the machine, on the two terminals of a
// session, whose output shows color when color is true.
func (m machine) openScreen(t *testing.T, color bool, args ...string) *session {
	t.Helper()

	env := map[string]string{"PHPV_HOME": m.root, "PATH": m.path, "PHPV_LANG": m.lang}
	maps.Copy(env, m.env)

	return openSession(t, app.Deps{
		Args:           args,
		StdoutColor:    color,
		Getenv:         func(name string) string { return env[name] },
		ProductVersion: readPatch,
		Getwd:          func() (string, error) { return m.project, nil },
		LockWait:       lockWait,
	})
}

// openSession starts phpv with deps on two terminals whose input is the keys
// that the test presses. A screen that writes to no terminal learns its size
// from the report of the terminal, which the session types first, and again in
// each wait. Its program ends with the test.
func openSession(t *testing.T, deps app.Deps) *session {
	t.Helper()

	input, typed := io.Pipe()
	s := &session{t: t, typed: typed, stdout: &syncBuffer{}, stderr: &syncBuffer{}, code: make(chan int, 1)}

	t.Cleanup(func() { _ = typed.Close() })

	deps.Stdin, deps.Stdout, deps.Stderr = input, s.stdout, s.stderr
	deps.StdinIsTerminal, deps.StdoutIsTerminal = true, true

	go func() {
		defer func() { _ = input.Close() }()

		s.code <- app.Run(deps)
	}()

	s.press(terminalSize)

	return s
}

// keyBytes are the bytes that a terminal sends for the keys that a session
// presses.
func keyBytes(name string) string {
	switch name {
	case "ctrl+s":
		return "\x13"
	case "ctrl+c":
		return "\x03"
	case "space":
		return " "
	}

	return name
}

// openExtensions goes to the Extensions tab, once the bar of the tabs shows.
func (s *session) openExtensions() {
	s.t.Helper()

	s.waitFor("Extensions")
	s.press("2")
}

// press types keys, one after the other.
func (s *session) press(keys ...string) {
	s.t.Helper()

	for _, name := range keys {
		if _, err := io.WriteString(s.typed, keyBytes(name)); err != nil {
			s.t.Fatalf("press %s: %v", name, err)
		}
	}
}

// withoutSpace returns text without any white space. A screen wraps its
// footer where its width falls, which depends on the length of a path in
// it, so a phrase that the footer holds can break inside it, at a line
// break or at none that a terminal would show.
func withoutSpace(text string) string {
	return strings.Join(strings.Fields(text), "")
}

// waitFor returns once the screen has shown text, without its escape
// sequences, wherever its lines wrap, and stops the test when it never
// does. While it waits, it types the size of the terminal again, as the
// program may have missed it.
func (s *session) waitFor(text string) {
	s.t.Helper()

	deadline := time.Now().Add(sessionWait)
	resize := time.Now().Add(resizeEvery)

	want := withoutSpace(text)

	for !strings.Contains(withoutSpace(withoutEscapes(s.stdout.String())), want) {
		if time.Now().After(deadline) {
			s.t.Fatalf("the screen never showed %q; it showed:\n%s\nstderr: %q", text, withoutEscapes(s.stdout.String()), s.stderr.String())
		}

		if time.Now().After(resize) {
			// The program may have ended, which closes its input and
			// fails this write: the wait then runs out with the output.
			_, _ = io.WriteString(s.typed, terminalSize)
			resize = time.Now().Add(resizeEvery)
		}

		time.Sleep(5 * time.Millisecond)
	}
}

// quit types ctrl+c, which ends the screen at once, and returns the result
// of the run.
func (s *session) quit() run {
	s.t.Helper()

	s.press("ctrl+c")

	select {
	case code := <-s.code:
		return run{stdout: s.stdout.String(), stderr: s.stderr.String(), code: code}
	case <-time.After(sessionWait):
		s.t.Fatalf("the screen never ended after ctrl+c; stdout:\n%s", withoutEscapes(s.stdout.String()))

		return run{}
	}
}
