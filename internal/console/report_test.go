package console

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func testTable() Table {
	return Table{
		Sentinel(errNotInstalled, UserError{
			Code:        "not_installed",
			MessageKey:  "fake.not_installed",
			MessageArgs: []any{"8.4"},
			HintKey:     "fake.not_installed_hint",
			HintArgs:    []any{"8.4"},
		}),
		Typed(func(e *activeError) UserError {
			return UserError{
				Code:        "version_active",
				MessageKey:  "fake.active",
				MessageArgs: []any{e.Version},
				HintKey:     "fake.active_hint",
			}
		}),
		// Never reached for an *activeError: the row above wins.
		Typed(func(*activeError) UserError {
			return UserError{Code: "shadowed"}
		}),
	}
}

func usageError() *UserError {
	return &UserError{
		Code:        "usage",
		MessageKey:  "fake.unknown_flag",
		MessageArgs: []any{"--bogus"},
		HintKey:     "fake.usage_hint",
		HintArgs:    []any{"phpv"},
		BadUsage:    true,
		Cause:       errors.New("unknown flag: --bogus"),
	}
}

type reportRun struct {
	stdout string
	stderr string
	code   int
}

func runReport(t *testing.T, opts Options, err error) reportRun {
	t.Helper()

	var stdout, stderr bytes.Buffer
	opts.Stdout, opts.Stderr = &stdout, &stderr

	code := New(opts).Report(err, testTable())

	return reportRun{stdout: stdout.String(), stderr: stderr.String(), code: code}
}

func TestReport_TextLines(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		texts fakeTranslator
		err   error
		want  reportRun
	}{
		{
			name:  "nil_prints_nothing",
			texts: english(),
			want:  reportRun{code: ExitOK},
		},
		{
			name:  "sentinel_through_wrapping",
			texts: english(),
			err:   fmt.Errorf("use 8.4: %w", errNotInstalled),
			want:  reportRun{stderr: "phpv: PHP 8.4 is not installed. Run phpv install 8.4.\n", code: ExitError},
		},
		{
			name:  "typed_fields_in_the_message",
			texts: english(),
			err:   fmt.Errorf("uninstall: %w", &activeError{Version: "8.5"}),
			want:  reportRun{stderr: "phpv: PHP 8.5 is the active version. Switch to another version first.\n", code: ExitError},
		},
		{
			name:  "spanish",
			texts: spanish(),
			err:   &activeError{Version: "8.5"},
			want:  reportRun{stderr: "phpv: PHP 8.5 es la versión activa. Cambia antes a otra versión.\n", code: ExitError},
		},
		{
			name:  "unmapped_is_unexpected",
			texts: english(),
			err:   errors.New("disk on fire"),
			want: reportRun{
				stderr: "phpv: " + english()["console.unexpected"] + ". " + english()["console.unexpected_hint"] + ".\n",
				code:   ExitError,
			},
		},
		{
			name:  "unmapped_in_spanish",
			texts: spanish(),
			err:   errors.New("disk on fire"),
			want: reportRun{
				stderr: "phpv: " + spanish()["console.unexpected"] + ". " + spanish()["console.unexpected_hint"] + ".\n",
				code:   ExitError,
			},
		},
		{
			name:  "usage_error_in_the_chain",
			texts: english(),
			err:   fmt.Errorf("parse: %w", usageError()),
			want:  reportRun{stderr: "phpv: unknown flag --bogus. Run phpv --help.\n", code: ExitUsage},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runReport(t, Options{Translator: tc.texts}, tc.err)
			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(reportRun{})); diff != "" {
				t.Errorf("Report(%v) (-want +got):\n%s", tc.err, diff)
			}
		})
	}
}

func TestReport_JSONDocument(t *testing.T) {
	t.Parallel()

	got := runReport(t, Options{Translator: english(), JSON: true}, usageError())

	if got.code != ExitUsage {
		t.Errorf("Report(usage error) code = %d, want %d", got.code, ExitUsage)
	}

	if got.stderr != "" {
		t.Errorf("Report(usage error) in JSON mode wrote %q on stderr, want nothing", got.stderr)
	}

	assertGolden(t, []byte(got.stdout))

	var document map[string]map[string]string
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("decode %q: %v", got.stdout, err)
	}

	want := map[string]map[string]string{"error": {
		"code":    "usage",
		"message": "unknown flag --bogus",
		"hint":    "Run phpv --help",
	}}
	if diff := cmp.Diff(want, document); diff != "" {
		t.Errorf("Report(usage error) JSON document (-want +got):\n%s", diff)
	}
}

func TestReport_VerboseAddsTheChainOnStderr(t *testing.T) {
	t.Parallel()

	err := fmt.Errorf("install 8.4: %w", errNotInstalled)
	chain := "phpv: error chain: install 8.4: not installed\n"

	text := runReport(t, Options{Translator: spanish(), Verbose: true}, err)
	wantText := "phpv: PHP 8.4 no está instalado. Ejecuta phpv install 8.4.\n" + chain
	if text.stderr != wantText {
		t.Errorf("Report() verbose text stderr = %q, want %q", text.stderr, wantText)
	}

	quiet := runReport(t, Options{Translator: english(), JSON: true}, err)
	loud := runReport(t, Options{Translator: english(), JSON: true, Verbose: true}, err)

	if loud.stderr != chain {
		t.Errorf("Report() verbose JSON stderr = %q, want %q", loud.stderr, chain)
	}

	if loud.stdout != quiet.stdout {
		t.Errorf("Report() verbose JSON stdout = %q, want the same document as without it, %q", loud.stdout, quiet.stdout)
	}
}

func TestReport_IncompleteLeavesTheResultAloneAndExitsWithOne(t *testing.T) {
	t.Parallel()

	err := fmt.Errorf("update: %w", ErrIncomplete)

	for _, opts := range []Options{
		{Translator: english()},
		{Translator: english(), JSON: true},
		{Translator: english(), Verbose: true},
	} {
		if got := runReport(t, opts, err); got != (reportRun{code: ExitError}) {
			t.Errorf("Report(%v) with %+v = %+v, want exit %d and nothing printed", err, opts, got, ExitError)
		}
	}
}

func TestReport_ATextArgumentReadsInTheUsersLanguage(t *testing.T) {
	t.Parallel()

	rule := Text{Key: "fake.rule", Args: []any{Text{Key: "fake.where"}}}
	err := &UserError{
		Code:        "layer_invalid",
		MessageKey:  "fake.layer_invalid",
		MessageArgs: []any{"global.toml", rule},
		HintKey:     "fake.layer_invalid_hint",
		HintArgs:    []any{Text{Key: "fake.where"}},
	}

	tests := []struct {
		name  string
		texts fakeTranslator
		want  string
	}{
		{
			name:  "english",
			texts: fakeTranslator{"fake.layer_invalid": "%s breaks a rule: %s", "fake.rule": "an array, %s", "fake.where": "in the settings", "fake.layer_invalid_hint": "Fix it %s"},
			want:  "phpv: global.toml breaks a rule: an array, in the settings. Fix it in the settings.\n",
		},
		{
			name:  "spanish",
			texts: fakeTranslator{"fake.layer_invalid": "%s rompe una regla: %s", "fake.rule": "un arreglo, %s", "fake.where": "en los ajustes", "fake.layer_invalid_hint": "Corrígelo %s"},
			want:  "phpv: global.toml rompe una regla: un arreglo, en los ajustes. Corrígelo en los ajustes.\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runReport(t, Options{Translator: tc.texts}, err)

			want := reportRun{stderr: tc.want, code: ExitError}
			if diff := cmp.Diff(want, got, cmp.AllowUnexported(reportRun{})); diff != "" {
				t.Errorf("Report(text arguments) (-want +got):\n%s", diff)
			}
		})
	}
}

func TestExplain_PrintsTheMessageAloneOnStderr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		texts fakeTranslator
		want  string
	}{
		{name: "english", texts: english(), want: "phpv: PHP 8.4 is not installed.\n"},
		{name: "spanish", texts: spanish(), want: "phpv: PHP 8.4 no está instalado.\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer

			c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: tc.texts})

			if err := c.Explain(errNotInstalled, testTable()); err != nil {
				t.Fatalf("Explain() error = %v", err)
			}

			if stderr.String() != tc.want || stdout.Len() != 0 {
				t.Errorf("Explain() wrote %q on stderr and %q on stdout, want %q and nothing", stderr.String(), stdout.String(), tc.want)
			}
		})
	}
}

func TestExplain_WritesNothingInJSONMode(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: english(), JSON: true})

	if err := c.Explain(errNotInstalled, testTable()); err != nil || stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("Explain() in JSON mode = %v, wrote %q and %q, want nothing", err, stdout.String(), stderr.String())
	}
}

func TestExplain_ReturnsAFailedWrite(t *testing.T) {
	t.Parallel()

	c := New(Options{Stdout: failingWriter{}, Stderr: failingWriter{}, Translator: english()})

	if err := c.Explain(errNotInstalled, testTable()); err == nil {
		t.Errorf("Explain() on a failing stderr error = nil, want an error")
	}
}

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
	if want := "phpv: " + message + ". " + hint + ".\n"; got.stderr != want {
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
