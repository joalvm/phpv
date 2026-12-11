package console

import (
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// askRun is what one Ask printed, read and answered.
type askRun struct {
	answer bool
	stdout string
	stderr string
	// unread is what Ask left in stdin.
	unread int
}

// ask asks question once through a console set up by opts, with input on
// stdin, and stops the test when Ask fails.
func ask(t *testing.T, opts Options, input, question string) askRun {
	t.Helper()

	var stdout, stderr bytes.Buffer

	stdin := strings.NewReader(input)
	opts.Stdout, opts.Stderr, opts.Stdin = &stdout, &stderr, stdin

	answer, err := New(opts).Ask(question)
	if err != nil {
		t.Fatalf("Ask(%q) with %q on stdin error = %v", question, input, err)
	}

	return askRun{answer: answer, stdout: stdout.String(), stderr: stderr.String(), unread: stdin.Len()}
}

func TestAsk_ReadsTheAnswerFromOneLine(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		texts fakeTranslator
		input string
		want  bool
	}{
		{name: "y", texts: english(), input: "y\n", want: true},
		{name: "yes", texts: english(), input: "yes\n", want: true},
		{name: "yes_in_capitals", texts: english(), input: "YES\n", want: true},
		{name: "yes_between_spaces", texts: english(), input: "  yes \t\n", want: true},
		{name: "yes_from_a_windows_console", texts: english(), input: "y\r\n", want: true},
		{name: "enter", texts: english(), input: "\n", want: true},
		{name: "enter_on_windows", texts: english(), input: "\r\n", want: true},
		{name: "spaces_and_enter", texts: english(), input: "   \n", want: true},
		{name: "n", texts: english(), input: "n\n", want: false},
		{name: "no", texts: english(), input: "no\n", want: false},
		{name: "unknown_answer", texts: english(), input: "maybe\n", want: false},
		{name: "yes_and_more", texts: english(), input: "yes please\n", want: false},
		{name: "a_yes_word_in_another_language", texts: english(), input: "sí\n", want: false},
		{name: "spanish_s", texts: spanish(), input: "s\n", want: true},
		{name: "spanish_si", texts: spanish(), input: "si\n", want: true},
		{name: "spanish_si_with_its_accent", texts: spanish(), input: "sí\n", want: true},
		{name: "spanish_si_in_capitals", texts: spanish(), input: "SÍ\r\n", want: true},
		{name: "spanish_enter", texts: spanish(), input: "\n", want: true},
		{name: "spanish_no", texts: spanish(), input: "no\n", want: false},
		{name: "english_yes_in_spanish", texts: spanish(), input: "yes\n", want: false},
		{name: "end_of_input", texts: english(), input: "", want: false},
		{name: "end_of_input_before_the_line_ends", texts: english(), input: "y", want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := ask(t, Options{Translator: tc.texts, StdinIsTerminal: true}, tc.input, "Install it now?")

			if got.answer != tc.want {
				t.Errorf("Ask() with %q on stdin = %v, want %v", tc.input, got.answer, tc.want)
			}

			if want := "Install it now? " + tc.texts["console.question_choices"] + " "; got.stderr != want {
				t.Errorf("Ask() wrote %q on stderr, want %q", got.stderr, want)
			}

			if got.stdout != "" {
				t.Errorf("Ask() wrote %q on stdout, want nothing", got.stdout)
			}
		})
	}
}

func TestAsk_AnswersWithoutAskingWhenItMayNotAsk(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts Options
		want bool
	}{
		{name: "yes", opts: Options{Yes: true, StdinIsTerminal: true}, want: true},
		{name: "json", opts: Options{JSON: true, StdinIsTerminal: true}, want: false},
		{name: "json_and_yes", opts: Options{JSON: true, Yes: true, StdinIsTerminal: true}, want: true},
		{name: "stdin_not_a_terminal", opts: Options{}, want: false},
		{name: "stdin_not_a_terminal_and_yes", opts: Options{Yes: true}, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.opts.Translator = english()
			input := "n\n"
			got := ask(t, tc.opts, input, "Install it now?")

			if got.answer != tc.want {
				t.Errorf("Ask() = %v, want %v", got.answer, tc.want)
			}

			if got.stdout != "" || got.stderr != "" || got.unread != len(input) {
				t.Errorf("Ask() wrote %q and %q and left %d bytes of stdin, want no question and stdin unread",
					got.stdout, got.stderr, got.unread)
			}
		})
	}
}

func TestInteractive_IsTrueOnlyWhereAQuestionReachesTheUser(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts Options
		want bool
	}{
		{name: "terminal", opts: Options{StdinIsTerminal: true}, want: true},
		{name: "yes", opts: Options{StdinIsTerminal: true, Yes: true}, want: false},
		{name: "json", opts: Options{StdinIsTerminal: true, JSON: true}, want: false},
		{name: "stdin_not_a_terminal", opts: Options{}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := New(tc.opts).Interactive(); got != tc.want {
				t.Errorf("New(%+v).Interactive() = %v, want %v", tc.opts, got, tc.want)
			}
		})
	}
}

func TestAsk_ReadsOneLinePerQuestion(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer

	c := New(Options{
		Stdout:          &bytes.Buffer{},
		Stderr:          &stderr,
		Stdin:           strings.NewReader("n\n\nmaybe\n"),
		StdinIsTerminal: true,
		Translator:      english(),
	})

	var answers []bool

	for _, question := range []string{"First?", "Second?", "Third?", "Fourth?"} {
		answer, err := c.Ask(question)
		if err != nil {
			t.Fatalf("Ask(%q) error = %v", question, err)
		}

		answers = append(answers, answer)
	}

	if diff := cmp.Diff([]bool{false, true, false, false}, answers); diff != "" {
		t.Errorf("four questions on n, Enter, maybe and the end of input (-want +got):\n%s", diff)
	}

	if want := "First? [Y/n] Second? [Y/n] Third? [Y/n] Fourth? [Y/n] "; stderr.String() != want {
		t.Errorf("four questions wrote %q on stderr, want %q", stderr.String(), want)
	}
}

func TestAsk_ReturnsAFailedWriteOrRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts Options
	}{
		{name: "stderr", opts: Options{Stderr: failingWriter{}, Stdin: strings.NewReader("y\n")}},
		{name: "stdin", opts: Options{Stderr: &bytes.Buffer{}, Stdin: failingReader{}}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.opts.Translator, tc.opts.StdinIsTerminal = english(), true

			if answer, err := New(tc.opts).Ask("Install it now?"); err == nil || answer {
				t.Errorf("Ask() with a failing %s = %v, %v, want false and an error", tc.name, answer, err)
			}
		})
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, os.ErrClosed
}
