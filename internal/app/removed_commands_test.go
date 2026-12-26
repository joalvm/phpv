package app_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// TestRemovedCommands_AnswerAsAnyWordThatPhpvDoesNotKnow runs the second name
// of the screen and the second name of phpv sync, which phpv no longer has.
func TestRemovedCommands_AnswerAsAnyWordThatPhpvDoesNotKnow(t *testing.T) {
	t.Parallel()

	languages := []struct {
		name    string
		env     map[string]string
		message string
		run     string
	}{
		{name: "english", message: ` has no command "`, run: "Run "},
		{name: "spanish", env: spanish(), message: ` no tiene el comando "`, run: "Ejecuta "},
	}

	tests := []struct {
		args  []string
		group string
		word  string
	}{
		{args: []string{"config"}, group: "phpv", word: "config"},
		{args: []string{"config", "--force"}, group: "phpv", word: "config"},
		{args: []string{"ext", "sync"}, group: "phpv ext", word: "sync"},
		{args: []string{"ext", "sync", "--yes"}, group: "phpv ext", word: "sync"},
		{args: []string{"ext", "sync", "--dry-run"}, group: "phpv ext", word: "sync"},
	}

	for _, language := range languages {
		for _, tc := range tests {
			t.Run(language.name+"_"+strings.Join(tc.args, "_"), func(t *testing.T) {
				t.Parallel()

				message := tc.group + language.message + tc.word + `"`
				hint := language.run + tc.group + " --help"
				want := failed(2, consoletest.ErrorBlock(message, hint))
				m := newMachine(t, map[string]string{"8.5": "8.5.13"}).withEnv("PHPV_LANG", language.env["PHPV_LANG"])

				assertOutput(t, tc.args, m.run(tc.args...), want)
				assertJSON(t, m, tc.args, 2, errorJSON("usage", message, hint))
			})
		}
	}
}

func TestRemovedCommands_TheCompletionDoesNotOfferThem(t *testing.T) {
	t.Parallel()

	tests := []struct {
		typed []string
		gone  string
		there string
	}{
		{typed: []string{""}, gone: "config", there: "sync"},
		{typed: []string{"ext", ""}, gone: "sync", there: "enable"},
	}

	for _, tc := range tests {
		args := slices.Concat([]string{"__complete"}, tc.typed)
		got := runPhpv(t, nil, args...)

		var offered []string

		for line := range strings.Lines(got.stdout) {
			name, _, _ := strings.Cut(strings.TrimSpace(line), "\t")
			offered = append(offered, name)
		}

		if got.code != 0 || slices.Contains(offered, tc.gone) || !slices.Contains(offered, tc.there) {
			t.Errorf("phpv %q = exit %d, offers %q, want %q among them and no %q", args, got.code, offered, tc.there, tc.gone)
		}
	}
}
