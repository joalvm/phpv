package picker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

// lockedBuffer takes the output of a box, which one goroutine writes and
// another reads.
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

// bytes returns what was written.
func (b *lockedBuffer) bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()

	return bytes.Clone(b.data.Bytes())
}

// chooser is ChooseOne or ChooseSeveral.
type chooser func(context.Context, Options) (Result, error)

// ended is how a box ended.
type ended struct {
	result Result
	err    error
}

// box is a box that runs through the public functions, with keys that a
// test writes as the bytes a terminal sends.
type box struct {
	t      *testing.T
	keys   *io.PipeWriter
	out    *lockedBuffer
	cancel context.CancelFunc
	got    ended
	done   chan struct{}
}

// open runs a box of opts and returns it once it has drawn.
func open(t *testing.T, choose chooser, opts Options) *box {
	t.Helper()

	keys, input := io.Pipe()
	ctx, cancel := context.WithCancel(t.Context())

	b := &box{t: t, keys: input, out: &lockedBuffer{}, cancel: cancel, done: make(chan struct{})}
	opts.Stdin, opts.Stdout = keys, b.out

	go func() {
		defer close(b.done)

		result, err := choose(ctx, opts)
		b.got = ended{result: result, err: err}
	}()

	t.Cleanup(func() {
		cancel()
		_ = input.Close()
		<-b.done
	})

	b.waitForOutput(opts.Question)

	return b
}

// waitForOutput waits until the box has written text.
func (b *box) waitForOutput(text string) {
	b.t.Helper()

	deadline := time.After(testWait)
	tick := time.NewTicker(5 * time.Millisecond)

	defer tick.Stop()

	for !bytes.Contains(b.out.bytes(), []byte(text)) {
		select {
		case <-tick.C:
		case <-deadline:
			b.t.Fatalf("the box did not write %q, only %q", text, b.out.bytes())
		}
	}
}

// send writes what the terminal sends for the keys, one write for each.
func (b *box) send(keys ...string) {
	b.t.Helper()

	for _, key := range keys {
		if _, err := b.keys.Write([]byte(key)); err != nil {
			b.t.Fatalf("write %q to the box: %v", key, err)
		}
	}
}

// end waits until the box ends and returns how.
func (b *box) end() ended {
	b.t.Helper()

	select {
	case <-b.done:
		return b.got
	case <-time.After(testWait):
		b.t.Fatalf("the box did not end, and wrote %q", b.out.bytes())

		return ended{}
	}
}

// screen returns what the terminal shows once the box ended, and the
// emulator of it.
func (b *box) screen() *emulator {
	b.t.Helper()

	b.end()

	term := newBoxEmulator(80)
	term.write(b.out.bytes())

	return term
}

const (
	keyUp    = "\x1b[A"
	keyDown  = "\x1b[B"
	keyEnter = "\r"
	keyEsc   = "\x1b"
	keyCtrlC = "\x03"
)

func TestChooseOne_TakesTheRowOfTheCursorWithEnter(t *testing.T) {
	t.Parallel()

	b := open(t, ChooseOne, phpBox(t))
	b.send(keyUp, keyEnter)

	got := b.end()
	if got.err != nil {
		t.Fatalf("ChooseOne ended with %v, want no error", got.err)
	}

	want := Result{Answer: Chosen, Rows: []int{2}, Cursor: 2}
	if diff := cmp.Diff(want, got.result); diff != "" {
		t.Errorf("ChooseOne after up and enter (-want +got):\n%s", diff)
	}

	term := b.screen()

	lines := term.screen()
	if !strings.Contains(strings.Join(lines, "\n"), "PHP 8.4") || strings.Contains(strings.Join(lines, "\n"), "PHP 8.6") {
		t.Errorf("the last drawing is %q, want only the row that was chosen", lines)
	}

	if term.row != len(lines) || term.col != 0 || term.hidden {
		t.Errorf("the cursor is at %d,%d, hidden %v, want the start of the line after the %d of the drawing, shown", term.row, term.col, term.hidden, len(lines))
	}
}

func TestChooseOne_EscLeavesWithNothingChosen(t *testing.T) {
	t.Parallel()

	b := open(t, ChooseOne, phpBox(t))
	b.send(keyEsc)

	got := b.end()
	if got.err != nil {
		t.Fatalf("ChooseOne ended with %v, want no error", got.err)
	}

	want := Result{Answer: Left, Cursor: 3}
	if diff := cmp.Diff(want, got.result); diff != "" {
		t.Errorf("ChooseOne after esc (-want +got):\n%s", diff)
	}

	term := b.screen()
	if lines := term.screen(); len(lines) != 0 {
		t.Errorf("the terminal shows %q after esc, want nothing: the box goes away", lines)
	}

	if term.row != 0 || term.col != 0 || term.hidden {
		t.Errorf("the cursor is at %d,%d, hidden %v, want the start of the first line, shown", term.row, term.col, term.hidden)
	}
}

func TestChooseSeveral_TakesTheMarkedRowsWithEnter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		keys []string
		want Result
	}{
		{name: "the rows that start marked", keys: []string{keyEnter}, want: Result{Answer: Chosen, Rows: []int{0, 1}}},
		{name: "space unmarks the row of the cursor", keys: []string{keyDown, " ", keyEnter}, want: Result{Answer: Chosen, Rows: []int{0}, Cursor: 1}},
		{name: "space on a row that is already there does nothing", keys: []string{keyDown, keyDown, " ", keyEnter}, want: Result{Answer: Chosen, Rows: []int{0, 1}, Cursor: 2}},
		{name: "a unmarks every row when all are marked", keys: []string{"a", keyEnter}, want: Result{Answer: Left}},
		{name: "a marks every free row when one is not", keys: []string{keyDown, " ", "a", keyEnter}, want: Result{Answer: Chosen, Rows: []int{0, 1}, Cursor: 1}},
		{name: "the extra key ends with the rows marked", keys: []string{keyDown, " ", "v"}, want: Result{Answer: Key, Rows: []int{0}, Cursor: 1}},
		{name: "esc leaves", keys: []string{keyEsc}, want: Result{Answer: Left}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			b := open(t, ChooseSeveral, extensionsBox(t))
			b.send(tc.keys...)

			got := b.end()
			if got.err != nil {
				t.Fatalf("ChooseSeveral ended with %v, want no error", got.err)
			}

			if diff := cmp.Diff(tc.want, got.result); diff != "" {
				t.Errorf("ChooseSeveral after %q (-want +got):\n%s", tc.keys, diff)
			}
		})
	}
}

func TestChoose_CtrlCInterruptsAndTheBoxGoesAway(t *testing.T) {
	t.Parallel()

	b := open(t, ChooseSeveral, extensionsBox(t))
	b.send(keyDown, keyCtrlC)

	got := b.end()
	if !errors.Is(got.err, ErrInterrupted) {
		t.Errorf("ChooseSeveral after ctrl+c ended with %v, want ErrInterrupted", got.err)
	}

	if errors.Is(got.err, context.Canceled) {
		t.Errorf("ChooseSeveral after ctrl+c ended with %v, want no end of the context as its cause", got.err)
	}

	if lines := b.screen().screen(); len(lines) != 0 {
		t.Errorf("the terminal shows %q after ctrl+c, want nothing", lines)
	}
}

func TestChoose_TheEndOfTheInputInterrupts(t *testing.T) {
	t.Parallel()

	b := open(t, ChooseOne, phpBox(t))
	if err := b.keys.Close(); err != nil {
		t.Fatalf("close the input of the box: %v", err)
	}

	got := b.end()
	if !errors.Is(got.err, ErrInterrupted) {
		t.Errorf("ChooseOne after the end of its input ended with %v, want ErrInterrupted", got.err)
	}

	if lines := b.screen().screen(); len(lines) != 0 {
		t.Errorf("the terminal shows %q after the end of the input, want nothing", lines)
	}
}

func TestChoose_TheEndOfTheContextInterruptsAndNamesIt(t *testing.T) {
	t.Parallel()

	b := open(t, ChooseOne, phpBox(t))
	b.cancel()

	got := b.end()
	if !errors.Is(got.err, ErrInterrupted) || !errors.Is(got.err, context.Canceled) {
		t.Errorf("ChooseOne after its context ended ended with %v, want ErrInterrupted caused by context.Canceled", got.err)
	}

	if lines := b.screen().screen(); len(lines) != 0 {
		t.Errorf("the terminal shows %q after the end of the context, want nothing", lines)
	}
}

func TestChoose_AContextThatEndedBeforeDrawsNothing(t *testing.T) {
	t.Parallel()

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	out := &lockedBuffer{}
	opts := phpBox(t)
	opts.Stdin, opts.Stdout = strings.NewReader(""), out

	_, err := ChooseOne(ctx, opts)
	if !errors.Is(err, ErrInterrupted) || !errors.Is(err, context.Canceled) {
		t.Errorf("ChooseOne with an ended context returned %v, want ErrInterrupted caused by context.Canceled", err)
	}

	if got := out.bytes(); len(got) != 0 {
		t.Errorf("ChooseOne with an ended context wrote %q, want nothing", got)
	}
}

func TestChoose_ABoxWithNoRowsIsAnError(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name   string
		choose chooser
	}{{name: "one", choose: ChooseOne}, {name: "several", choose: ChooseSeveral}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			out := &lockedBuffer{}
			opts := phpBox(t)
			opts.Rows = nil
			opts.Stdin, opts.Stdout = strings.NewReader(""), out

			if _, err := tc.choose(t.Context(), opts); !errors.Is(err, errNoRows) {
				t.Errorf("a box with no rows returned %v, want errNoRows", err)
			}

			if got := out.bytes(); len(got) != 0 {
				t.Errorf("a box with no rows wrote %q, want nothing", got)
			}
		})
	}
}

func TestChoose_ColorIsInTheOutputOnlyWhenAsked(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name  string
		color bool
	}{{name: "off"}, {name: "on", color: true}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts := extensionsBox(t)
			opts.Color = tc.color

			b := open(t, ChooseSeveral, opts)
			b.send(keyEnter)
			b.end()

			out := string(b.out.bytes())
			if has := sgr.MatchString(out); has != tc.color {
				t.Errorf("with color %v the output has a sequence of color: %v, in %q", tc.color, has, out)
			}

			if has := strings.Contains(out, "\x1b[36m"); has != tc.color {
				t.Errorf("with color %v the output has the accent color: %v, in %q", tc.color, has, out)
			}
		})
	}
}

func TestUntilItEnds_LeavesATerminalFileAsItIs(t *testing.T) {
	t.Parallel()

	file, err := os.CreateTemp(t.TempDir(), "keys")
	if err != nil {
		t.Fatalf("create a file: %v", err)
	}

	t.Cleanup(func() { _ = file.Close() })

	if got := untilItEnds(file, func() { t.Error("end ran for a file that was not read") }); got != io.Reader(file) {
		t.Errorf("untilItEnds(file) = %T, want the file itself: Bubble Tea sets a terminal raw through the file", got)
	}
}

func TestUntilItEnds_CallsEndOnceWhenTheReaderFails(t *testing.T) {
	t.Parallel()

	calls := 0
	reader := untilItEnds(strings.NewReader("ab"), func() { calls++ })
	buf := make([]byte, 1)

	for i, want := range []struct {
		text  string
		err   error
		calls int
	}{
		{text: "a", calls: 0},
		{text: "b", calls: 0},
		{err: io.EOF, calls: 1},
		{err: io.EOF, calls: 1},
	} {
		n, err := reader.Read(buf)
		if got := string(buf[:n]); got != want.text || !errors.Is(err, want.err) || calls != want.calls {
			t.Errorf("read %d gave %q and %v with %d calls of end, want %q and %v with %d", i, got, err, calls, want.text, want.err, want.calls)
		}
	}
}
