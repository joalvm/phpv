package console

import (
	"bytes"
	"errors"
	"testing"
)

func TestTrace_WritesALineOnStderrOnlyWithVerbose(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		verbose    bool
		json       bool
		wantStderr string
	}{
		{name: "verbose", verbose: true, wantStderr: "phpv: could not refresh the launcher: access denied\n"},
		{name: "verbose_json", verbose: true, json: true, wantStderr: "phpv: could not refresh the launcher: access denied\n"},
		{name: "quiet", wantStderr: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			var stdout, stderr bytes.Buffer

			c := New(Options{Stdout: &stdout, Stderr: &stderr, Translator: english(), Verbose: tc.verbose, JSON: tc.json})
			c.Trace("could not refresh the launcher: %v", errors.New("access denied"))

			if stderr.String() != tc.wantStderr || stdout.Len() != 0 {
				t.Errorf("Trace() wrote stdout %q and stderr %q, want nothing on stdout and %q on stderr", stdout.String(), stderr.String(), tc.wantStderr)
			}
		})
	}
}
