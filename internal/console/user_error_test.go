package console

import (
	"errors"
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
)

var errNotInstalled = errors.New("not installed")

type activeError struct {
	Version string
}

func (e *activeError) Error() string {
	return "version " + e.Version + " is active"
}

func TestSentinel_MatchesThroughWrapping(t *testing.T) {
	t.Parallel()

	row := Sentinel(errNotInstalled, UserError{Code: "not_installed", MessageKey: "fake.not_installed"})

	got, ok := row(fmt.Errorf("use 8.4: %w", errNotInstalled))
	if !ok {
		t.Fatalf("Sentinel row on a wrapped sentinel matched = false, want true")
	}

	if got.Code != "not_installed" {
		t.Errorf("Sentinel row code = %q, want %q", got.Code, "not_installed")
	}

	if _, ok := row(errors.New("other")); ok {
		t.Errorf("Sentinel row on another error matched = true, want false")
	}
}

func TestSentinel_ReturnsACopyEachTime(t *testing.T) {
	t.Parallel()

	row := Sentinel(errNotInstalled, UserError{Code: "not_installed"})

	first, _ := row(errNotInstalled)
	first.Code = "changed"

	second, _ := row(errNotInstalled)
	if second.Code != "not_installed" {
		t.Errorf("second match code = %q after the first was changed, want %q", second.Code, "not_installed")
	}
}

func TestTyped_TakesTheFieldsOfTheError(t *testing.T) {
	t.Parallel()

	row := Typed(func(e *activeError) UserError {
		return UserError{Code: "version_active", MessageKey: "fake.active", MessageArgs: []any{e.Version}}
	})

	got, ok := row(fmt.Errorf("uninstall: %w", &activeError{Version: "8.4"}))
	if !ok {
		t.Fatalf("Typed row on a wrapped *activeError matched = false, want true")
	}

	if diff := cmp.Diff([]any{"8.4"}, got.MessageArgs); diff != "" {
		t.Errorf("Typed row message arguments (-want +got):\n%s", diff)
	}

	if _, ok := row(errNotInstalled); ok {
		t.Errorf("Typed row on another error matched = true, want false")
	}
}

func TestUserError_KeepsItsCauseInTheChain(t *testing.T) {
	t.Parallel()

	user := &UserError{Code: "usage", Cause: errNotInstalled}

	if !errors.Is(user, errNotInstalled) {
		t.Errorf("errors.Is(UserError with cause, cause) = false, want true")
	}

	if got, want := user.Error(), "usage: not installed"; got != want {
		t.Errorf("Error() = %q, want %q", got, want)
	}

	if got, want := (&UserError{Code: "usage"}).Error(), "usage"; got != want {
		t.Errorf("Error() without a cause = %q, want %q", got, want)
	}
}

func TestNotedError_ReportsItsNoteAfterTheHintOfTheErrorItIsAbout(t *testing.T) {
	t.Parallel()

	texts := english()
	texts["console.noted"] = "%s. %s"
	texts["fake.kept"] = "Your text is in %s"

	note := Text{Key: "fake.kept", Args: []any{"global.toml"}}

	tests := []struct {
		name string
		err  error
		want reportRun
	}{
		{
			name: "an_error_of_the_table_through_wrapping",
			err:  fmt.Errorf("edit: %w", &NotedError{Err: errNotInstalled, Note: note}),
			want: reportRun{stderr: errorBlock("PHP 8.4 is not installed", "Run phpv install 8.4. Your text is in global.toml"), code: ExitError},
		},
		{
			name: "an_unexpected_error",
			err:  &NotedError{Err: errors.New("disk on fire"), Note: note},
			want: reportRun{stderr: errorBlock("something unexpected happened", "Report it. Your text is in global.toml"), code: ExitError},
		},
		{
			name: "bad_usage_keeps_its_exit_code",
			err:  &NotedError{Err: usageError(), Note: note},
			want: reportRun{stderr: errorBlock("unknown flag --bogus", "Run phpv --help. Your text is in global.toml"), code: ExitUsage},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := runReport(t, Options{Translator: texts}, tc.err); got != tc.want {
				t.Errorf("Report(%v) = %+v, want %+v", tc.err, got, tc.want)
			}
		})
	}
}

func TestHintedError_ReportsItsHintInPlaceOfTheOneOfTheError(t *testing.T) {
	t.Parallel()

	texts := english()
	texts["fake.press"] = "Press %s again"

	hint := Text{Key: "fake.press", Args: []any{"ctrl+s"}}

	tests := []struct {
		name string
		err  error
		want reportRun
	}{
		{
			name: "an_error_of_the_table_through_wrapping",
			err:  fmt.Errorf("apply: %w", &HintedError{Err: errNotInstalled, Hint: hint}),
			want: reportRun{stderr: errorBlock("PHP 8.4 is not installed", "Press ctrl+s again"), code: ExitError},
		},
		{
			name: "an_unexpected_error",
			err:  &HintedError{Err: errors.New("disk on fire"), Hint: hint},
			want: reportRun{stderr: errorBlock("something unexpected happened", "Press ctrl+s again"), code: ExitError},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := runReport(t, Options{Translator: texts}, tc.err); got != tc.want {
				t.Errorf("Report(%v) = %+v, want %+v", tc.err, got, tc.want)
			}
		})
	}
}
