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

	row := Sentinel(errNotInstalled, UserError{Code: "not_installed", MessageKey: "versions.not_installed"})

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
		return UserError{Code: "version_active", MessageKey: "versions.active", MessageArgs: []any{e.Version}}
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
