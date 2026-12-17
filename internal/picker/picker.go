// Package picker draws a box in the terminal where the user chooses one row
// or several with the arrows, below what the command printed, and leaves
// the terminal as it found it. It draws on the writer that the caller gives
// and reads keys from the reader that the caller gives: it never opens the
// terminal of the process.
package picker

import (
	"context"
	"errors"
	"fmt"
	"io"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/colorprofile"

	"github.com/joalvm/phpv/internal/console"
)

// defaultWidth and defaultHeight are the size of a writer that is no terminal. A
// terminal says its own size, and the writer of a test does not.
const (
	defaultWidth  = 80
	defaultHeight = 24
)

// ErrInterrupted is the error of a box that the user left with ctrl+c, or
// that the end of its context or of its input closed. The box is gone and
// nothing was chosen.
var ErrInterrupted = errors.New("the box was interrupted")

// errNoRows is the error of a box that has nothing to choose from.
var errNoRows = errors.New("the box has no rows")

// translator gives the text of a key in the user's language. The picker
// takes the one of i18n, and its tests take texts of their own.
type translator interface {
	Text(key string, args ...any) string
}

// Mark says whether the user can mark a row, and what the row shows
// instead when the user cannot.
type Mark int

const (
	// MarkFree is a row that the user can mark: it shows ○ when the user
	// chooses one, and ■ or □ when the user chooses several.
	MarkFree Mark = iota
	// MarkThere is a row that is already there, shown as ●. Space does
	// nothing on it.
	MarkThere
	// MarkWarning is a row that needs a look, shown as !. Space does
	// nothing on it.
	MarkWarning
)

// Row is one row of the box.
type Row struct {
	// Cells are the columns of the row, each with its tone.
	Cells []console.Cell

	// Detail returns the faint line below the box while the cursor is on the
	// row, for a line of as many columns. A longer one is cut. Nil is no
	// line.
	Detail func(columns int) string

	// Mark says whether the row can be marked.
	Mark Mark

	// Marked makes a free row start marked. A row that is not free never
	// starts marked.
	Marked bool

	// Unmarked is the last cell of the row while the user has not marked
	// it, like "stays as it is" in place of "turns on". Without a text,
	// the row keeps its last cell.
	Unmarked console.Cell
}

// State is what the texts that follow the box ask for: the row of the
// cursor, and how many rows are marked.
type State struct {
	Cursor int
	Marked int
}

// Options is what a box shows and how it talks to the terminal.
type Options struct {
	// Question is the text of the top line.
	Question string

	// Header is an optional row of titles above the rows. It never
	// takes the cursor.
	Header []console.Cell

	// Rows are the options. A box needs at least one.
	Rows []Row

	// Widths are the least width of each column, in columns of the terminal.
	// A column grows to its widest cell, and every column shrinks from the
	// widest one when the box is narrower than they are together.
	Widths []int

	// Start is the row where the cursor starts.
	Start int

	// Bottom gives the text of the bottom line, like "2 marked".
	Bottom func(State) string

	// Enter gives the hint of the enter key, like "enter turn on 2".
	Enter func(State) string

	// ExtraKey is a key, like "v", that ends the box with the answer Key.
	// It is empty when there is none.
	ExtraKey string

	// ExtraHint is the hint of ExtraKey, like "v change PHP".
	ExtraHint string

	// Leave is the hint of esc, like "esc back". Without one, it is the
	// hint of leaving, "esc leave".
	Leave string

	// Stdin gives the keys and Stdout takes the box. A reader that is a
	// terminal file is read as it is, and any other one is read until it
	// ends.
	Stdin  io.Reader
	Stdout io.Writer

	// Color paints the box in the tones of console. Without it the box
	// holds no escape sequence.
	Color bool

	// Translator gives the words of the keys line.
	Translator translator
}

// Answer is how the user ended a box that was not interrupted.
type Answer int

const (
	// Chosen is a box that ended with Enter on one row or on the marked
	// ones.
	Chosen Answer = iota
	// Left is a box that ended with esc, or with Enter and no row marked.
	Left
	// Key is a box that ended with the extra key.
	Key
)

// Result is what the user did with a box.
type Result struct {
	Answer Answer

	// Rows are the indexes in Options.Rows of the row chosen, or of the
	// rows marked when the answer is Chosen or Key. They are in order.
	Rows []int

	// Cursor is the row where the cursor was.
	Cursor int
}

// ChooseOne draws a box where the user takes the row of the cursor with
// Enter, and returns what the user did. The error is ErrInterrupted when
// the user pressed ctrl+c, or when the context or the input ended.
func ChooseOne(ctx context.Context, opts Options) (Result, error) {
	return run(ctx, newModel(opts, choiceOne))
}

// ChooseSeveral draws a box where space marks the row of the cursor, a
// marks every row or none, and Enter takes the marked ones. The error is
// ErrInterrupted as in ChooseOne.
func ChooseSeveral(ctx context.Context, opts Options) (Result, error) {
	return run(ctx, newModel(opts, choiceSeveral))
}

// run draws m until it ends and returns the answer. It ends m when the
// context or the input does, so the box is removed as it is after esc.
func run(ctx context.Context, m *model) (Result, error) {
	if len(m.opts.Rows) == 0 {
		return Result{}, errNoRows
	}

	if err := ctx.Err(); err != nil {
		return Result{}, fmt.Errorf("%w: %w", ErrInterrupted, err)
	}

	var program *tea.Program

	interrupt := func() { go program.Send(interruptMsg{}) }
	program = tea.NewProgram(m,
		tea.WithInput(untilItEnds(m.opts.Stdin, interrupt)),
		tea.WithOutput(m.trail.writer()),
		tea.WithColorProfile(m.opts.profile()),
		tea.WithWindowSize(defaultWidth, defaultHeight),
		tea.WithFilter(m.reflow),
	)

	defer context.AfterFunc(ctx, interrupt)()

	final, err := program.Run()
	if err != nil {
		return Result{}, fmt.Errorf("run the box: %w", err)
	}

	last, ok := final.(*model)
	if !ok {
		return Result{}, fmt.Errorf("run the box: the last model is a %T", final)
	}

	if last.outcome == interrupted {
		return Result{}, interruption(ctx)
	}

	return last.result(), nil
}

// interruption returns ErrInterrupted, with the end of the context as its
// cause when that is what ended the box.
func interruption(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%w: %w", ErrInterrupted, err)
	}

	return ErrInterrupted
}

// profile returns the colors that the box may use: the 16 of the terminal
// with color, and none without it.
func (o Options) profile() colorprofile.Profile {
	if o.Color {
		return colorprofile.ANSI
	}

	return colorprofile.Ascii
}

// fileReader is a reader that is a file of the system, like the terminal.
type fileReader interface {
	Fd() uintptr
}

// untilItEnds returns in with a call to end when in stops giving keys. The
// program has no end of its own for that: it waits for keys forever. A
// terminal file goes through as it is, because the program needs the file
// to set the terminal raw, and a terminal does not end.
func untilItEnds(in io.Reader, end func()) io.Reader {
	if _, isFile := in.(fileReader); isFile {
		return in
	}

	return &endReader{in: in, end: end}
}

// endReader reads from in and calls end the first time that in fails.
type endReader struct {
	in   io.Reader
	end  func()
	done bool
}

// Read reads from the reader that endReader wraps.
func (r *endReader) Read(p []byte) (int, error) {
	n, err := r.in.Read(p)
	if err != nil && !r.done {
		r.done = true
		r.end()
	}

	return n, err
}
