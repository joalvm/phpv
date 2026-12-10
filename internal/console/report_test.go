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
