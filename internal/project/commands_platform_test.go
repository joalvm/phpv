package project

import (
	"strings"
	"testing"
	"time"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

func TestSync_SaysAfterTurningAnExtensionOnThatItsVersionDoesNotMeet(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"openssl"}}})
	composerSees(t, m, "php 8.5.13", "ext-openssl 8.5.13")
	lock := `{"packages": [{"name": "acme/a", "require": {"ext-openssl": "^7.4"}},` +
		`{"name": "acme/b", "require": {"ext-openssl": "^7.0"}}]}`
	dir := projectIn(t, "shop", `{"name": "acme/shop-api"}`, lock)

	got := consoletest.Collapsed(m.run(t, english(), dir, "sync").shown())

	want := "WARNING acme/a asks for openssl ^7.4, and PHP 8.5 has 8.5.13. 1 more package does not admit it" +
		" either. No setting of phpv changes that version. DONE 1 extension turned on. The project lacks" +
		" openssl ^7.4 and openssl ^7.0."
	if !strings.HasSuffix(strings.TrimSpace(got), want) || strings.Count(got, "WARNING") != 1 {
		t.Errorf("phpv sync printed %q, want one warning, after it turned openssl on: %q", got, want)
	}
}

func TestSync_SaysWhatItCouldNotCheckWithoutAnAnswerOfComposer(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		script string
		says   string
	}{
		"no_composer": {
			says: "WARNING Without Composer, phpv could not check lib-openssl ^1.1. → Run phpv install composer" +
				" and try again INFO The project has everything that phpv could check.",
		},
		"a_composer_that_never_ends": {
			script: "wait never",
			says: "WARNING Composer did not say what platform PHP 8.5 has, so phpv could not check lib-openssl" +
				" ^1.1. → Run composer show --platform and try again",
		},
		"a_composer_that_prints_no_document": {
			script: "stdout not a document",
			says:   "WARNING Composer did not say what platform PHP 8.5 has, so phpv could not check lib-openssl ^1.1.",
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})
			if tc.script != "" {
				composerRuns(t, m, tc.script)
			}

			m.service = New(m.home, m.ini, composerOf(m.home).WithPHPWait(2*time.Second))
			dir := projectIn(t, "shop", simulating("require", "lib-openssl", "^1.1", ""), "")

			got := consoletest.Collapsed(m.run(t, english(), dir, "sync").shown())
			if !strings.Contains(got, tc.says) {
				t.Errorf("phpv sync printed %q, want it to say %q", got, tc.says)
			}
		})
	}
}
