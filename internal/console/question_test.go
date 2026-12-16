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

// onTerminals returns the options of a console whose stdin and stderr are
// terminals, with the texts of one language.
func onTerminals(texts fakeTranslator) Options {
	return Options{Translator: texts, StdinIsTerminal: true, StderrIsTerminal: true}
}

// ask asks the question of key once through a console set up by opts, with
// input on stdin, and stops the test when Ask fails.
func ask(t *testing.T, opts Options, input, key string) askRun {
	t.Helper()

	var stdout, stderr bytes.Buffer

	stdin := strings.NewReader(input)
	opts.Stdout, opts.Stderr, opts.Stdin = &stdout, &stderr, stdin

	answer, err := New(opts).Ask(key)
	if err != nil {
		t.Fatalf("Ask(%q) with %q on stdin error = %v", key, input, err)
	}

	return askRun{answer: answer, stdout: stdout.String(), stderr: stderr.String(), unread: stdin.Len()}
}

// The question of fake.install_it as it prints, and the line that waits for
// an answer.
const (
	englishQuestion = "\n  Install it now? [yes/no]\n"
	spanishQuestion = "\n  ¿Instalarlo ahora? [sí/no]\n"
	waiting         = "  › "
)

// lineEnd is what Ask prints when the input ends: the line that ended is left,
// so the cursor is on a line of its own.
const lineEnd = "\n"

// questionOf returns the question of fake.install_it in the language of texts.
func questionOf(texts fakeTranslator) string {
	if texts["console.yes"] == "sí" {
		return spanishQuestion
	}

	return englishQuestion
}

// printed returns what Ask prints on stderr for question when the answer comes
// after prompts lines of the arrow.
func printed(question string, prompts int) string {
	return question + strings.Repeat(waiting, prompts)
}

func TestAsk_ReadsTheAnswerFromOneLineAndAsksAgainAfterAnythingElse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		texts fakeTranslator
		input string
		want  bool

		// prompts is how many times the line of the arrow shows, and tail what
		// follows the last one: a line end when the input ended before an answer.
		prompts int
		tail    string
	}{
		{name: "y", texts: english(), input: "y\n", want: true, prompts: 1},
		{name: "yes", texts: english(), input: "yes\n", want: true, prompts: 1},
		{name: "yes_in_capitals", texts: english(), input: "YES\n", want: true, prompts: 1},
		{name: "yes_between_spaces", texts: english(), input: "  yes \t\n", want: true, prompts: 1},
		{name: "yes_from_a_windows_console", texts: english(), input: "y\r\n", want: true, prompts: 1},
		{name: "enter", texts: english(), input: "\n", want: true, prompts: 1},
		{name: "enter_on_windows", texts: english(), input: "\r\n", want: true, prompts: 1},
		{name: "spaces_and_enter", texts: english(), input: "   \n", want: true, prompts: 1},
		{name: "n", texts: english(), input: "n\n", want: false, prompts: 1},
		{name: "no", texts: english(), input: "no\n", want: false, prompts: 1},
		{name: "no_in_capitals", texts: english(), input: "NO\n", want: false, prompts: 1},
		{name: "no_between_spaces", texts: english(), input: " no \r\n", want: false, prompts: 1},
		{name: "x_then_enter", texts: english(), input: "x\n\n", want: true, prompts: 2},
		{name: "x_then_no", texts: english(), input: "x\nno\n", want: false, prompts: 2},
		{name: "yes_and_more_then_yes", texts: english(), input: "yes please\ny\n", want: true, prompts: 2},
		{name: "a_yes_word_of_another_language", texts: english(), input: "sí\ny\n", want: true, prompts: 2},
		{name: "three_mistakes_then_no", texts: english(), input: "a\nb\nc\nn\n", want: false, prompts: 4},
		{name: "the_end_of_the_input", texts: english(), input: "", want: false, prompts: 1, tail: lineEnd},
		{name: "the_end_in_the_middle_of_a_line", texts: english(), input: "y", want: false, prompts: 1, tail: lineEnd},
		{name: "the_end_after_x", texts: english(), input: "x\n", want: false, prompts: 2, tail: lineEnd},
		{name: "the_end_in_the_middle_after_x", texts: english(), input: "x\nx", want: false, prompts: 2, tail: lineEnd},
		{name: "spanish_s", texts: spanish(), input: "s\n", want: true, prompts: 1},
		{name: "spanish_si", texts: spanish(), input: "si\n", want: true, prompts: 1},
		{name: "spanish_si_between_spaces", texts: spanish(), input: " si \n", want: true, prompts: 1},
		{name: "spanish_si_with_its_accent", texts: spanish(), input: "sí\n", want: true, prompts: 1},
		{name: "spanish_si_in_capitals", texts: spanish(), input: "SÍ\r\n", want: true, prompts: 1},
		{name: "spanish_enter", texts: spanish(), input: "\n", want: true, prompts: 1},
		{name: "spanish_n", texts: spanish(), input: "n\n", want: false, prompts: 1},
		{name: "spanish_no", texts: spanish(), input: "no\n", want: false, prompts: 1},
		{name: "english_yes_in_spanish", texts: spanish(), input: "yes\ns\n", want: true, prompts: 2},
		{name: "spanish_the_end_of_the_input", texts: spanish(), input: "", want: false, prompts: 1, tail: lineEnd},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := ask(t, onTerminals(tc.texts), tc.input, "fake.install_it")

			if got.answer != tc.want {
				t.Errorf("Ask() with %q on stdin = %v, want %v", tc.input, got.answer, tc.want)
			}

			if want := printed(questionOf(tc.texts), tc.prompts) + tc.tail; got.stderr != want {
				t.Errorf("Ask() with %q on stdin wrote %q on stderr, want %q", tc.input, got.stderr, want)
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
		{name: "yes", opts: Options{Yes: true, StdinIsTerminal: true, StderrIsTerminal: true}, want: true},
		{name: "json", opts: Options{JSON: true, StdinIsTerminal: true, StderrIsTerminal: true}, want: false},
		{name: "json_and_yes", opts: Options{JSON: true, Yes: true, StdinIsTerminal: true, StderrIsTerminal: true}, want: true},
		{name: "stdin_not_a_terminal", opts: Options{StderrIsTerminal: true}, want: false},
		{name: "stderr_a_file", opts: Options{StdinIsTerminal: true}, want: false},
		{name: "neither_a_terminal", opts: Options{}, want: false},
		{name: "stdin_not_a_terminal_and_yes", opts: Options{Yes: true, StderrIsTerminal: true}, want: true},
		{name: "stderr_a_file_and_yes", opts: Options{Yes: true, StdinIsTerminal: true}, want: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.opts.Translator = english()
			input := "n\n"
			got := ask(t, tc.opts, input, "fake.install_it")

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
		{name: "terminals", opts: Options{StdinIsTerminal: true, StderrIsTerminal: true}, want: true},
		{name: "yes", opts: Options{StdinIsTerminal: true, StderrIsTerminal: true, Yes: true}, want: false},
		{name: "json", opts: Options{StdinIsTerminal: true, StderrIsTerminal: true, JSON: true}, want: false},
		{name: "stdin_not_a_terminal", opts: Options{StderrIsTerminal: true}, want: false},
		{name: "stderr_a_file", opts: Options{StdinIsTerminal: true}, want: false},
		{name: "no_terminal", opts: Options{}, want: false},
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

func TestYes_ReportsTheFlagWhateverTheTerminalsAre(t *testing.T) {
	t.Parallel()

	for _, yes := range []bool{true, false} {
		if got := New(Options{Yes: yes}).Yes(); got != yes {
			t.Errorf("New(Options{Yes: %v}).Yes() = %v, want %v", yes, got, yes)
		}
	}
}

func TestAsk_ReadsOneLinePerQuestion(t *testing.T) {
	t.Parallel()

	var stderr bytes.Buffer

	opts := onTerminals(english())
	opts.Stdout, opts.Stderr, opts.Stdin = &bytes.Buffer{}, &stderr, strings.NewReader("n\n\nmaybe\n")
	c := New(opts)

	var answers []bool

	for range 4 {
		answer, err := c.Ask("fake.install_it")
		if err != nil {
			t.Fatalf("Ask() error = %v", err)
		}

		answers = append(answers, answer)
	}

	if diff := cmp.Diff([]bool{false, true, false, false}, answers); diff != "" {
		t.Errorf("four questions on n, Enter, maybe and the end of input (-want +got):\n%s", diff)
	}

	want := printed(englishQuestion, 1) + printed(englishQuestion, 1) +
		printed(englishQuestion, 2) + "\n" + printed(englishQuestion, 1) + "\n"
	if stderr.String() != want {
		t.Errorf("four questions wrote %q on stderr, want %q", stderr.String(), want)
	}
}

func TestAsk_StartsWhatFollowsAfterAnEmptyLineOnBothStreams(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	opts := onTerminals(english())
	opts.Stdout, opts.Stderr, opts.Stdin, opts.Verbose = &stdout, &stderr, strings.NewReader("y\n"), true
	c := New(opts)

	// Two detail lines in a row are one block, and so are two traces.
	for _, step := range []func() error{
		func() error { return c.Detail("fake.active_hint") },
		func() error { c.Trace("before"); return nil },
		func() error { _, err := c.Ask("fake.install_it"); return err },
		func() error { return c.Detail("fake.active_hint") },
		func() error { c.Trace("after"); return nil },
	} {
		if err := step(); err != nil {
			t.Fatalf("a step error = %v", err)
		}
	}

	wantStdout := "\n  Switch to another version first\n" + "\n  Switch to another version first\n"
	wantStderr := "\n  before\n" + englishQuestion + waiting + "\n  after\n"

	if stdout.String() != wantStdout || stderr.String() != wantStderr {
		t.Errorf("a block, a trace, a question, a block and a trace wrote stdout %q, stderr %q, want %q and %q",
			stdout.String(), stderr.String(), wantStdout, wantStderr)
	}
}

func TestAsk_PaintsTheDefaultInTheWarningToneOnlyWithColor(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		texts fakeTranslator
		color bool
		want  string
	}{
		{name: "english", texts: english(), color: true, want: "\n  Install it now? \x1b[32m[\x1b[0m\x1b[33myes\x1b[0m\x1b[32m/no]\x1b[0m\n  \x1b[36m›\x1b[0m "},
		{name: "spanish", texts: spanish(), color: true, want: "\n  ¿Instalarlo ahora? \x1b[32m[\x1b[0m\x1b[33msí\x1b[0m\x1b[32m/no]\x1b[0m\n  \x1b[36m›\x1b[0m "},
		{name: "no_color", texts: english(), want: englishQuestion + waiting},
		{name: "only_stdout_colored", texts: english(), want: englishQuestion + waiting},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			opts := onTerminals(tc.texts)
			opts.StderrColor = tc.color
			opts.Color = tc.name == "only_stdout_colored"

			got := ask(t, opts, "n\n", "fake.install_it")

			if got.stderr != tc.want {
				t.Errorf("Ask() wrote %q on stderr, want %q", got.stderr, tc.want)
			}
		})
	}
}

func TestAsk_BreaksALongQuestionBetweenWordsAndKeepsTheAnswersAtItsEnd(t *testing.T) {
	t.Parallel()

	texts := english()
	texts["fake.long"] = strings.Repeat("word ", 20) + "end"
	line := strings.TrimSpace(strings.Repeat("word ", 15))

	got := ask(t, onTerminals(texts), "n\n", "fake.long")

	want := "\n  " + line + "\n  word word word word word end [yes/no]\n" + waiting
	if got.stderr != want {
		t.Errorf("Ask() of a question of 103 characters wrote %q, want %q", got.stderr, want)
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
		{name: "stderr_at_the_end_of_the_input", opts: Options{Stderr: failingAfter(2), Stdin: strings.NewReader("")}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			tc.opts.Translator, tc.opts.StdinIsTerminal, tc.opts.StderrIsTerminal = english(), true, true

			if answer, err := New(tc.opts).Ask("fake.install_it"); err == nil || answer {
				t.Errorf("Ask() with a failing %s = %v, %v, want false and an error", tc.name, answer, err)
			}
		})
	}
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) {
	return 0, os.ErrClosed
}

// failingAfter returns a writer that writes its first n calls and then fails.
func failingAfter(n int) *countdownWriter {
	return &countdownWriter{left: n}
}

type countdownWriter struct {
	left int
}

func (w *countdownWriter) Write(p []byte) (int, error) {
	if w.left == 0 {
		return 0, os.ErrClosed
	}

	w.left--

	return len(p), nil
}
