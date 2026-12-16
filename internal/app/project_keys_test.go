package app_test

import (
	"testing"
	"unicode"
)

// hostileProject returns the files of a Composer project that asks for gd,
// intl and ctype, and holds keys that no extension has as a name: each one
// carries the characters that a terminal reads as commands, written as
// JSON escapes, so a project that is read without care would print them
// raw. cleanProject has the same files without those keys.
func hostileProject() map[string]string {
	return map[string]string{
		"composer.json": `{"name": "acme/app", "require": {"ext-gd": "*", "ext-x\u001b]0;OWNED\u0007\u001b[31mRED": "*"}}`,
		"composer.lock": `{"platform": {"ext-ctype": "*", "ext-a\u001b[2Jb": "*"},
			"packages": [{"name": "a/b", "require": {"ext-intl": "*", "ext-line\nbreak": "*", "ext-zend opcache": "*"}}]}`,
	}
}

// cleanProject returns the files of hostileProject without its keys that
// are no extension name.
func cleanProject() map[string]string {
	return map[string]string{
		"composer.json": `{"name": "acme/app", "require": {"ext-gd": "*"}}`,
		"composer.lock": `{"platform": {"ext-ctype": "*"}, "packages": [{"name": "a/b", "require": {"ext-intl": "*"}}]}`,
	}
}

// assertNoControlCharacter fails the test when what phpv args printed holds
// a control character that is no line end: on a terminal, it would act as a
// command.
func assertNoControlCharacter(t *testing.T, args []string, got run) {
	t.Helper()

	for stream, text := range map[string]string{"stdout": got.stdout, "stderr": got.stderr} {
		for _, r := range text {
			if unicode.IsControl(r) && r != '\n' {
				t.Errorf("phpv %v printed the control character %q on %s: %q, want none from the project", args, r, stream, text)

				break
			}
		}
	}
}

func TestSync_SkipsAProjectKeyThatIsNoExtensionName(t *testing.T) {
	t.Parallel()

	hostile := extMachine(t)
	hostile.writeProject(t, hostileProject())

	clean := extMachine(t)
	clean.writeProject(t, cleanProject())

	text := []string{"sync", "--dry-run"}
	got := hostile.run(text...)

	// The valid names are handled as in a project without the other keys.
	assertShowsWithStderr(t, text, got, run{},
		"SYNC acme/app", "Extensions it asks for 3, and PHP already includes 1",
		"gd composer.json off turns on", "intl a/b on already active", "INFO Nothing changed. phpv sync turns on gd.")
	assertNoControlCharacter(t, text, got)

	document := append(text, "--json")
	gotJSON := hostile.run(document...)

	if want := clean.run(document...); gotJSON != want || gotJSON.code != 0 || gotJSON.stderr != "" {
		t.Errorf("phpv %v with keys that are no extension name = %+v, want what a project without them prints: %+v", document, gotJSON, want)
	}

	assertNoControlCharacter(t, document, gotJSON)
}
