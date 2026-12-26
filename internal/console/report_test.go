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
			want:  reportRun{stderr: errorBlock("PHP 8.4 is not installed", "Run phpv install 8.4"), code: ExitError},
		},
		{
			name:  "typed_fields_in_the_message",
			texts: english(),
			err:   fmt.Errorf("uninstall: %w", &activeError{Version: "8.5"}),
			want:  reportRun{stderr: errorBlock("PHP 8.5 is the active version", "Switch to another version first"), code: ExitError},
		},
		{
			name:  "spanish",
			texts: spanish(),
			err:   &activeError{Version: "8.5"},
			want:  reportRun{stderr: errorBlock("PHP 8.5 es la versión activa", "Cambia antes a otra versión"), code: ExitError},
		},
		{
			name:  "unmapped_is_unexpected",
			texts: english(),
			err:   errors.New("disk on fire"),
			want: reportRun{
				stderr: errorBlock(english()["console.unexpected"], english()["console.unexpected_hint"]),
				code:   ExitError,
			},
		},
		{
			name:  "unmapped_in_spanish",
			texts: spanish(),
			err:   errors.New("disk on fire"),
			want: reportRun{
				stderr: errorBlock(spanish()["console.unexpected"], spanish()["console.unexpected_hint"]),
				code:   ExitError,
			},
		},
		{
			name:  "usage_error_in_the_chain",
			texts: english(),
			err:   fmt.Errorf("parse: %w", usageError()),
			want:  reportRun{stderr: errorBlock("unknown flag --bogus", "Run phpv --help"), code: ExitUsage},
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
	chain := "\n  error chain: install 8.4: not installed\n"

	text := runReport(t, Options{Translator: spanish(), Verbose: true}, err)
	wantText := errorBlock("PHP 8.4 no está instalado", "Ejecuta phpv install 8.4") + chain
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
			texts: fakeTranslator{"console.badge_error": "ERROR", "fake.layer_invalid": "%s breaks a rule: %s", "fake.rule": "an array, %s", "fake.where": "in the settings", "fake.layer_invalid_hint": "Fix it %s"},
			want:  errorBlock("global.toml breaks a rule: an array, in the settings", "Fix it in the settings"),
		},
		{
			name:  "spanish",
			texts: fakeTranslator{"console.badge_error": "ERROR", "fake.layer_invalid": "%s rompe una regla: %s", "fake.rule": "un arreglo, %s", "fake.where": "en los ajustes", "fake.layer_invalid_hint": "Corrígelo %s"},
			want:  errorBlock("global.toml rompe una regla: un arreglo, en los ajustes", "Corrígelo en los ajustes"),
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
		{name: "english", texts: english(), want: "\n  ERROR  PHP 8.4 is not installed.\n"},
		{name: "spanish", texts: spanish(), want: "\n  ERROR  PHP 8.4 no está instalado.\n"},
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

func TestProblemOf_PrintsTheErrorBlockOnStdoutAndEndsNothing(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		texts fakeTranslator
		want  string
	}{
		{name: "english", texts: english(), want: errorBlock("PHP 8.4 is not installed", "Run phpv install 8.4")},
		{name: "spanish", texts: spanish(), want: errorBlock("PHP 8.4 no está instalado", "Ejecuta phpv install 8.4")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer

			c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: tc.texts})

			if err := c.ProblemOf(errNotInstalled, testTable()); err != nil {
				t.Fatalf("ProblemOf() error = %v", err)
			}

			if stdout.String() != tc.want || stderr.Len() != 0 {
				t.Errorf("ProblemOf() wrote %q on stdout and %q on stderr, want %q and nothing", stdout.String(), stderr.String(), tc.want)
			}
		})
	}
}

func TestProblemOf_WritesNothingInJSONMode(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: english(), JSON: true})

	if err := c.ProblemOf(errNotInstalled, testTable()); err != nil || stdout.Len() != 0 || stderr.Len() != 0 {
		t.Errorf("ProblemOf() in JSON mode = %v, wrote %q and %q, want nothing", err, stdout.String(), stderr.String())
	}
}

func TestWarningOf_PrintsTheMessageAloneAsAWarningOnStdout(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		texts fakeTranslator
		want  string
	}{
		{name: "english", texts: english(), want: "\n  WARNING  PHP 8.4 is not installed.\n"},
		{name: "spanish", texts: spanish(), want: "\n  AVISO  PHP 8.4 no está instalado.\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer

			c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: tc.texts})

			if err := c.WarningOf(errNotInstalled, testTable()); err != nil {
				t.Fatalf("WarningOf() error = %v", err)
			}

			if stdout.String() != tc.want || stderr.Len() != 0 {
				t.Errorf("WarningOf() wrote %q on stdout and %q on stderr, want %q and nothing", stdout.String(), stderr.String(), tc.want)
			}
		})
	}
}

func TestReport_ThePeriodGoesAfterTheMessageAndNeverAfterTheHint(t *testing.T) {
	t.Parallel()

	texts := fakeTranslator{
		"console.badge_error": "ERROR",
		"fake.command":        "Run `phpv use`",
		"fake.sentence":       "It stopped at line %s.",
		"fake.hint":           "See `phpv doctor`",
	}

	tests := []struct {
		name string
		key  string
		arg  string
		want string
	}{
		{name: "a_message_gets_one", key: "fake.command", want: "\n  ERROR  Run phpv use.\n\n  → See phpv doctor\n"},
		{name: "a_message_that_ends_with_one_keeps_it", key: "fake.sentence", arg: "3", want: "\n  ERROR  It stopped at line 3.\n\n  → See phpv doctor\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			err := &UserError{Code: "x", MessageKey: tc.key, MessageArgs: []any{tc.arg}, HintKey: "fake.hint"}
			if tc.arg == "" {
				err.MessageArgs = nil
			}

			if got := runReport(t, Options{Translator: texts}, err); got.stderr != tc.want {
				t.Errorf("Report() printed %q, want %q", got.stderr, tc.want)
			}
		})
	}
}

func TestReport_PaintsTheBlockOnStderrOnly(t *testing.T) {
	t.Parallel()

	got := runReport(t, Options{Translator: english(), StderrColor: true}, errNotInstalled)

	want := "\n  \x1b[1;97;41m ERROR \x1b[0m  PHP 8.4 is not installed.\n\n  \x1b[36m→\x1b[0m Run \x1b[36mphpv install 8.4\x1b[0m\n"
	if got.stderr != want || got.stdout != "" {
		t.Errorf("Report() with color on stderr printed %q on stderr and %q on stdout, want %q and nothing", got.stderr, got.stdout, want)
	}
}

func TestReport_TheNextBlockAfterAnErrorStartsAfterAnEmptyLine(t *testing.T) {
	t.Parallel()

	var stdout, stderr bytes.Buffer

	c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: english()})
	c.Report(errNotInstalled, testTable())
	c.Report(&activeError{Version: "8.5"}, testTable())

	want := errorBlock("PHP 8.4 is not installed", "Run phpv install 8.4") +
		errorBlock("PHP 8.5 is the active version", "Switch to another version first")
	if stderr.String() != want {
		t.Errorf("two reports printed %q, want %q", stderr.String(), want)
	}
}

func TestIncomplete_PrintsTheDocumentOnlyWithJSON(t *testing.T) {
	t.Parallel()

	failure := errors.New("kept the old file")

	tests := map[string]struct {
		json   bool
		stdout string
		want   error
	}{
		"text": {want: failure},
		"json": {json: true, stdout: "{\n  \"written\": false\n}\n", want: ErrIncomplete},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			var stdout bytes.Buffer
			c := New(Options{Stdout: &stdout, JSON: tc.json})

			err := c.Incomplete(map[string]bool{"written": false}, failure)

			if !errors.Is(err, tc.want) || stdout.String() != tc.stdout {
				t.Errorf("Incomplete() = %v, stdout %q, want %v and %q", err, stdout.String(), tc.want, tc.stdout)
			}
		})
	}
}
