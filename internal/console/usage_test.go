package console

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

func TestArguments_AcceptTheirCount(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
	}{
		{name: "exactly_zero", err: ExactArguments("phpv list", 0, 0)},
		{name: "exactly_two", err: ExactArguments("phpv use", 2, 2)},
		{name: "least_one_with_one", err: LeastArguments("phpv ext enable", 1, 1)},
		{name: "least_one_with_three", err: LeastArguments("phpv ext enable", 1, 3)},
		{name: "most_one_with_none", err: MostArguments("phpv ini list", 1, 0)},
		{name: "most_one_with_one", err: MostArguments("phpv ini list", 1, 1)},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if tc.err != nil {
				t.Errorf("%s error = %v, want nil", tc.name, tc.err)
			}
		})
	}
}

func TestArguments_RejectOtherCounts(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		err  error
		key  string
		n    int
	}{
		{name: "exactly_one_with_none", err: ExactArguments("phpv use", 1, 0), key: "console.wrong_arguments", n: 1},
		{name: "exactly_one_with_two", err: ExactArguments("phpv use", 1, 2), key: "console.wrong_arguments", n: 1},
		{name: "exactly_none_with_one", err: ExactArguments("phpv use", 0, 1), key: "console.wrong_arguments", n: 0},
		{name: "least_one_with_none", err: LeastArguments("phpv use", 1, 0), key: "console.few_arguments", n: 1},
		{name: "least_two_with_one", err: LeastArguments("phpv use", 2, 1), key: "console.few_arguments", n: 2},
		{name: "most_one_with_two", err: MostArguments("phpv use", 1, 2), key: "console.many_arguments", n: 1},
		{name: "most_none_with_one", err: MostArguments("phpv use", 0, 1), key: "console.many_arguments", n: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			user, ok := errors.AsType[*UserError](tc.err)
			if !ok {
				t.Fatalf("%s error = %v, want a *UserError", tc.name, tc.err)
			}

			want := UserError{
				Code:        "usage",
				MessageKey:  tc.key,
				MessageArgs: []any{"phpv use", tc.n},
				HintKey:     "console.usage_hint",
				HintArgs:    []any{"phpv use --help"},
				BadUsage:    true,
				Cause:       user.Cause,
			}

			if diff := cmp.Diff(want, *user, cmpopts.EquateErrors()); diff != "" {
				t.Errorf("%s (-want +got):\n%s", tc.name, diff)
			}

			if user.Cause == nil || !strings.Contains(user.Cause.Error(), "phpv use") {
				t.Errorf("%s cause = %v, want an English error naming the command", tc.name, user.Cause)
			}
		})
	}
}

func TestGroupArguments_AcceptsNoWordAndRefusesTheFirstOne(t *testing.T) {
	t.Parallel()

	if err := GroupArguments("phpv ext", nil, noneClose); err != nil {
		t.Errorf("GroupArguments(phpv ext, no words) = %v, want nil", err)
	}

	want := UserError{
		Code:        "usage",
		MessageKey:  "console.unknown_command",
		MessageArgs: []any{"phpv ext", "enabel"},
		HintKey:     "console.usage_hint",
		HintArgs:    []any{"phpv ext --help"},
		BadUsage:    true,
	}

	for _, words := range [][]string{{"enabel"}, {"enabel", "gd"}} {
		user, ok := errors.AsType[*UserError](GroupArguments("phpv ext", words, noneClose))
		if !ok {
			t.Fatalf("GroupArguments(phpv ext, %v) = nil, want a *UserError", words)
		}

		if user.Cause == nil || user.Cause.Error() != `"phpv ext" has no command "enabel"` {
			t.Errorf("GroupArguments(phpv ext, %v) cause = %v, want an English error naming the group and the word", words, user.Cause)
		}

		want.Cause = user.Cause

		if diff := cmp.Diff(want, *user, cmpopts.EquateErrors()); diff != "" {
			t.Errorf("GroupArguments(phpv ext, %v) (-want +got):\n%s", words, diff)
		}
	}
}

// noneClose is the commands close to a word when none is.
func noneClose(string) []string { return nil }

func TestDidYouMean_NamesTheFirstCloseCommandAndNothingForAnEmptyWord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		word    string
		closest []string
		want    UserError
	}{
		{
			name: "a_close_command", word: "enabel", closest: []string{"enable", "disable"},
			want: UserError{HintKey: "console.did_you_mean", HintArgs: []any{"phpv ext enable"}},
		},
		{
			name: "the_nearest_of_two", word: "sett", closest: []string{"get", "set"},
			want: UserError{HintKey: "console.did_you_mean", HintArgs: []any{"phpv ext set"}},
		},
		{
			name: "no_close_command", word: "xyz", closest: nil,
			want: UserError{HintKey: "console.usage_hint", HintArgs: []any{"phpv ext --help"}},
		},
		{
			name: "an_empty_word", word: "", closest: []string{"enable", "disable"},
			want: UserError{HintKey: "console.usage_hint", HintArgs: []any{"phpv ext --help"}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			user := DidYouMean(UsageError("phpv ext", nil, "console.unknown_command", "phpv ext", tc.word), "phpv ext", tc.word, tc.closest)

			got := UserError{HintKey: user.HintKey, HintArgs: user.HintArgs}
			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("DidYouMean(%q, %v) hint (-want +got):\n%s", tc.word, tc.closest, diff)
			}
		})
	}
}

func TestReport_AnUnknownCommandOfAGroup(t *testing.T) {
	t.Parallel()

	err := GroupArguments("phpv ext", []string{"enabel", "gd"}, noneClose)

	tests := []struct {
		name    string
		texts   fakeTranslator
		message string
		hint    string
	}{
		{name: "english", texts: english(), message: `phpv ext has no command "enabel"`, hint: "Run phpv ext --help"},
		{name: "spanish", texts: spanish(), message: `phpv ext no tiene el comando "enabel"`, hint: "Ejecuta phpv ext --help"},
	}

	for _, tc := range tests {
		t.Run(tc.name+"_as_text", func(t *testing.T) {
			t.Parallel()

			got := runReport(t, Options{Translator: tc.texts}, err)

			want := reportRun{stderr: errorBlock(tc.message, tc.hint), code: ExitUsage}
			if diff := cmp.Diff(want, got, cmp.AllowUnexported(reportRun{})); diff != "" {
				t.Errorf("Report(unknown command) (-want +got):\n%s", diff)
			}
		})

		t.Run(tc.name+"_as_json", func(t *testing.T) {
			t.Parallel()

			got := runReport(t, Options{Translator: tc.texts, JSON: true}, err)

			var document map[string]map[string]string
			if jsonErr := json.Unmarshal([]byte(got.stdout), &document); jsonErr != nil || got.code != ExitUsage || got.stderr != "" {
				t.Fatalf("Report(unknown command) = exit %d, stdout %q, stderr %q: %v", got.code, got.stdout, got.stderr, jsonErr)
			}

			want := map[string]map[string]string{"error": {"code": "usage", "message": tc.message, "hint": tc.hint}}
			if diff := cmp.Diff(want, document); diff != "" {
				t.Errorf("Report(unknown command) JSON document (-want +got):\n%s", diff)
			}
		})
	}
}

func TestUsageError_KeepsTheCauseAndTheHint(t *testing.T) {
	t.Parallel()

	cause := errors.New("unknown flag: --bogus")
	user := UsageError("phpv ext list", cause, "fake.unknown_flag", "--bogus")

	want := UserError{
		Code:        "usage",
		MessageKey:  "fake.unknown_flag",
		MessageArgs: []any{"--bogus"},
		HintKey:     "console.usage_hint",
		HintArgs:    []any{"phpv ext list --help"},
		BadUsage:    true,
		Cause:       cause,
	}

	if diff := cmp.Diff(want, *user, cmpopts.EquateErrors()); diff != "" {
		t.Errorf("UsageError() (-want +got):\n%s", diff)
	}
}

func TestReport_AWrongNumberOfArguments(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		texts   fakeTranslator
		err     error
		message string
		hint    string
	}{
		{
			name: "exact_in_english", texts: english(), err: ExactArguments("phpv ext enable", 1, 2),
			message: `the number of arguments of "phpv ext enable" must be 1`, hint: "Run phpv ext enable --help",
		},
		{
			name: "exact_in_spanish", texts: spanish(), err: ExactArguments("phpv ext enable", 1, 0),
			message: `el número de argumentos de "phpv ext enable" debe ser 1`, hint: "Ejecuta phpv ext enable --help",
		},
		{
			name: "least_in_english", texts: english(), err: LeastArguments("phpv ext enable", 1, 0),
			message: `the number of arguments of "phpv ext enable" must be at least 1`, hint: "Run phpv ext enable --help",
		},
		{
			name: "least_in_spanish", texts: spanish(), err: LeastArguments("phpv ext enable", 1, 0),
			message: `el número de argumentos de "phpv ext enable" debe ser al menos 1`, hint: "Ejecuta phpv ext enable --help",
		},
		{
			name: "most_in_english", texts: english(), err: MostArguments("phpv ini list", 1, 2),
			message: `the number of arguments of "phpv ini list" must be at most 1`, hint: "Run phpv ini list --help",
		},
		{
			name: "most_in_spanish", texts: spanish(), err: MostArguments("phpv ini list", 1, 2),
			message: `el número de argumentos de "phpv ini list" debe ser como máximo 1`, hint: "Ejecuta phpv ini list --help",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name+"_as_text", func(t *testing.T) {
			t.Parallel()

			got := runReport(t, Options{Translator: tc.texts}, tc.err)

			want := reportRun{stderr: errorBlock(tc.message, tc.hint), code: ExitUsage}
			if diff := cmp.Diff(want, got, cmp.AllowUnexported(reportRun{})); diff != "" {
				t.Errorf("Report(%s) (-want +got):\n%s", tc.name, diff)
			}
		})

		t.Run(tc.name+"_as_json", func(t *testing.T) {
			t.Parallel()

			got := runReport(t, Options{Translator: tc.texts, JSON: true}, tc.err)

			if got.code != ExitUsage || got.stderr != "" {
				t.Errorf("Report(%s) = exit %d, stderr %q, want exit %d and nothing on stderr", tc.name, got.code, got.stderr, ExitUsage)
			}

			var document map[string]map[string]string
			if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
				t.Fatalf("decode %q: %v", got.stdout, err)
			}

			want := map[string]map[string]string{"error": {"code": "usage", "message": tc.message, "hint": tc.hint}}
			if diff := cmp.Diff(want, document); diff != "" {
				t.Errorf("Report(%s) JSON document (-want +got):\n%s", tc.name, diff)
			}
		})
	}
}
