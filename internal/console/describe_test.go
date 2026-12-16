package console

import (
	"errors"
	"fmt"
	"testing"
)

func TestDescribe_GivesTheMessageAndTheHintReportPrints(t *testing.T) {
	t.Parallel()

	nested := &UserError{
		Code:        "layer_invalid",
		MessageKey:  "fake.layer_invalid",
		MessageArgs: []any{"global.toml", Text{Key: "fake.where"}},
		HintKey:     "fake.layer_invalid_hint",
	}

	tests := []struct {
		name        string
		texts       fakeTranslator
		err         error
		wantMessage string
		wantHint    string
	}{
		{
			name:        "sentinel_through_wrapping",
			texts:       english(),
			err:         fmt.Errorf("use 8.4: %w", errNotInstalled),
			wantMessage: "PHP 8.4 is not installed",
			wantHint:    "Run phpv install 8.4",
		},
		{
			name:        "typed_fields_in_spanish",
			texts:       spanish(),
			err:         &activeError{Version: "8.5"},
			wantMessage: "PHP 8.5 es la versión activa",
			wantHint:    "Cambia antes a otra versión",
		},
		{
			name:        "unmapped_is_unexpected",
			texts:       english(),
			err:         errors.New("disk on fire"),
			wantMessage: "something unexpected happened",
			wantHint:    "Report it",
		},
		{
			name:        "a_text_argument_reads_in_the_users_language",
			texts:       fakeTranslator{"fake.layer_invalid": "%s breaks a rule %s", "fake.where": "in the settings", "fake.layer_invalid_hint": "Fix it"},
			err:         nested,
			wantMessage: "global.toml breaks a rule in the settings",
			wantHint:    "Fix it",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			message, hint := New(Options{Translator: tc.texts}).Describe(tc.err, testTable())
			if message != tc.wantMessage || hint != tc.wantHint {
				t.Errorf("Describe(%v) = %q, %q, want %q, %q", tc.err, message, hint, tc.wantMessage, tc.wantHint)
			}
		})
	}
}

func TestDescribe_SaysWhatReportPrintsForTheSameError(t *testing.T) {
	t.Parallel()

	err := fmt.Errorf("use 8.4: %w", errNotInstalled)
	message, hint := New(Options{Translator: english()}).Describe(err, testTable())

	got := runReport(t, Options{Translator: english()}, err)
	if want := errorBlock(message, hint); got.stderr != want {
		t.Errorf("Report(%v) printed %q, want the line of Describe, %q", err, got.stderr, want)
	}
}

func TestDiagnose_GivesTheCodeTheMessageAndTheHint(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name        string
		texts       fakeTranslator
		err         error
		wantCode    string
		wantMessage string
		wantHint    string
	}{
		{
			name:        "sentinel_through_wrapping",
			texts:       english(),
			err:         fmt.Errorf("use 8.4: %w", errNotInstalled),
			wantCode:    "not_installed",
			wantMessage: "PHP 8.4 is not installed",
			wantHint:    "Run phpv install 8.4",
		},
		{
			name:        "typed_fields_in_spanish",
			texts:       spanish(),
			err:         &activeError{Version: "8.5"},
			wantCode:    "version_active",
			wantMessage: "PHP 8.5 es la versión activa",
			wantHint:    "Cambia antes a otra versión",
		},
		{
			name:        "a_user_error_in_the_chain_wins_over_the_table",
			texts:       english(),
			err:         fmt.Errorf("check: %w", usageError()),
			wantCode:    "usage",
			wantMessage: "unknown flag --bogus",
			wantHint:    "Run phpv --help",
		},
		{
			name:        "unmapped_is_unexpected",
			texts:       english(),
			err:         errors.New("disk on fire"),
			wantCode:    CodeUnexpected,
			wantMessage: "something unexpected happened",
			wantHint:    "Report it",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			code, message, hint := New(Options{Translator: tc.texts}).Diagnose(tc.err, testTable())
			if code != tc.wantCode || message != tc.wantMessage || hint != tc.wantHint {
				t.Errorf("Diagnose(%v) = %q, %q, %q, want %q, %q, %q", tc.err, code, message, hint, tc.wantCode, tc.wantMessage, tc.wantHint)
			}
		})
	}
}

func TestDiagnose_SaysWhatReportPrintsInJSONForTheSameError(t *testing.T) {
	t.Parallel()

	err := fmt.Errorf("use 8.4: %w", errNotInstalled)
	code, message, hint := New(Options{Translator: english()}).Diagnose(err, testTable())

	got := runReport(t, Options{Translator: english(), JSON: true}, err)
	want := fmt.Sprintf("{\n  \"error\": {\n    \"code\": %q,\n    \"message\": %q,\n    \"hint\": %q\n  }\n}\n", code, message, hint)

	if got.stdout != want {
		t.Errorf("Report(%v) in JSON printed %q, want the document of Diagnose, %q", err, got.stdout, want)
	}
}
