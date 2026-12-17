package console

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// asking returns an Asker that answers answer and keeps the questions that it
// got.
func asking(answer bool, err error, got *[]Text) func(Text) (bool, error) {
	return func(question Text) (bool, error) {
		*got = append(*got, question)

		return answer, err
	}
}

func TestAsk_AnAskerAnswersInsteadOfTheTerminalAndNothingIsPrinted(t *testing.T) {
	t.Parallel()

	for _, answer := range []bool{true, false} {
		var got []Text

		opts := Options{Asker: asking(answer, nil, &got)}
		run := ask(t, opts, "y\n", "fake.install_it")

		if run.answer != answer {
			t.Errorf("Ask() with an Asker that answers %v = %v", answer, run.answer)
		}

		if run.stdout != "" || run.stderr != "" || run.unread != len("y\n") {
			t.Errorf("Ask() wrote %q and %q and left %d bytes of stdin, want nothing written and stdin unread", run.stdout, run.stderr, run.unread)
		}

		if diff := cmp.Diff([]Text{{Key: "fake.install_it"}}, got); diff != "" {
			t.Errorf("the questions that the Asker got (-want +got):\n%s", diff)
		}
	}
}

func TestAsk_TheAskerGetsTheArgumentsOfTheQuestion(t *testing.T) {
	t.Parallel()

	var got []Text

	out := New(Options{Translator: english(), Asker: asking(true, nil, &got)})
	if _, err := out.Ask("fake.remove_it", "8.4", 3); err != nil {
		t.Fatalf("Ask() error = %v", err)
	}

	if diff := cmp.Diff([]Text{{Key: "fake.remove_it", Args: []any{"8.4", 3}}}, got); diff != "" {
		t.Errorf("the question that the Asker got (-want +got):\n%s", diff)
	}
}

func TestAsk_TheErrorOfTheAskerIsTheErrorOfTheQuestion(t *testing.T) {
	t.Parallel()

	var got []Text

	why := errors.New("the screen is gone")
	out := New(Options{Translator: english(), Asker: asking(false, why, &got)})

	answer, err := out.Ask("fake.install_it")
	if !errors.Is(err, why) || answer {
		t.Errorf("Ask() = %v, %v, want false and %v", answer, err, why)
	}
}

func TestAsk_YesAndJSONStillAnswerWithoutTheAsker(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		opts Options
		want bool
	}{
		{name: "yes", opts: Options{Yes: true}, want: true},
		{name: "json", opts: Options{JSON: true}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var got []Text

			tc.opts.Translator = english()
			tc.opts.Asker = asking(!tc.want, nil, &got)

			answer, err := New(tc.opts).Ask("fake.install_it")
			if err != nil || answer != tc.want || len(got) != 0 {
				t.Errorf("Ask() = %v, %v and asked the Asker %d times, want %v, no error and none", answer, err, len(got), tc.want)
			}
		})
	}
}

func TestInteractive_IsTrueWhereAnAskerReachesTheUserAndNoTerminalIsNeeded(t *testing.T) {
	t.Parallel()

	ask := func(Text) (bool, error) { return true, nil }

	tests := []struct {
		name string
		opts Options
		want bool
	}{
		{name: "an_asker", opts: Options{Asker: ask}, want: true},
		{name: "an_asker_and_yes", opts: Options{Asker: ask, Yes: true}, want: false},
		{name: "an_asker_and_json", opts: Options{Asker: ask, JSON: true}, want: false},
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
