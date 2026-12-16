package phpini

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// dialogueRun is a consoleDialogue with the user's answers typed in, and
// what it printed.
type dialogueRun struct {
	dialogue consoleDialogue
	stderr   *bytes.Buffer
}

// newDialogue returns the dialogue of a command in lang whose user types
// typed, with options.
func newDialogue(t *testing.T, lang i18n.Lang, typed string, options console.Options) dialogueRun {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatal(err)
	}

	stderr := &bytes.Buffer{}

	options.Stdout = &bytes.Buffer{}
	options.Stderr = stderr
	options.Stdin = strings.NewReader(typed)
	options.Translator = translator

	c := commands{texts: translator, out: console.New(options)}

	return dialogueRun{dialogue: consoleDialogue{c}, stderr: stderr}
}

// terminals returns the options of a console whose stdin and stderr are
// terminals, where a question reaches the user.
func terminals() console.Options {
	return console.Options{StdinIsTerminal: true, StderrIsTerminal: true}
}

func TestConsoleDialogue_AsksOnlyWhereAQuestionReachesTheUser(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		options console.Options
		want    bool
	}{
		{name: "terminals", options: terminals(), want: true},
		{name: "no_terminal", options: console.Options{}, want: false},
		{name: "stderr_a_file", options: console.Options{StdinIsTerminal: true}, want: false},
		{name: "json", options: console.Options{StdinIsTerminal: true, StderrIsTerminal: true, JSON: true}, want: false},
		{name: "yes", options: console.Options{StdinIsTerminal: true, StderrIsTerminal: true, Yes: true}, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := newDialogue(t, "en", "", tc.options).dialogue.Interactive(); got != tc.want {
				t.Errorf("Interactive() = %t, want %t", got, tc.want)
			}
		})
	}
}

func TestConsoleDialogue_SavedAsksWhetherTheCopyIsSavedInTheLanguageOfTheUser(t *testing.T) {
	t.Parallel()

	tests := []struct {
		lang   i18n.Lang
		typed  string
		answer bool
		asked  string
	}{
		{lang: "en", typed: "\n", answer: true, asked: consoletest.Question("Save the copy in the editor, then apply it?", "[yes/no]")},
		{lang: "en", typed: "n\n", answer: false, asked: consoletest.Question("Save the copy in the editor, then apply it?", "[yes/no]")},
		{lang: "es", typed: "s\n", answer: true, asked: consoletest.Question("¿Guardaste la copia en el editor? ¿La aplico?", "[sí/no]")},
	}

	for _, tc := range tests {
		t.Run(string(tc.lang)+"_"+strings.TrimSpace(tc.typed), func(t *testing.T) {
			t.Parallel()

			run := newDialogue(t, tc.lang, tc.typed, terminals())

			got, err := run.dialogue.Saved()
			if err != nil || got != tc.answer || run.stderr.String() != tc.asked {
				t.Errorf("Saved() = %t, %v after %q, want %t after %q", got, err, run.stderr.String(), tc.answer, tc.asked)
			}
		})
	}
}

func TestConsoleDialogue_AgainShowsTheProblemThenAsksToOpenTheCopyAgain(t *testing.T) {
	t.Parallel()

	problem := &LayerError{Path: "global.toml", Key: "memory_limit", Err: ErrArray}
	options := terminals()

	run := newDialogue(t, "en", "y\n", options)

	got, err := run.dialogue.Again(problem)

	want := consoletest.Explained(`The layer global.toml cannot be used at "memory_limit": it is an array`) + consoletest.Question("Open the copy again to fix it?", "[yes/no]")
	if err != nil || !got || run.stderr.String() != want {
		t.Errorf("Again() = %t, %v after %q, want true after %q", got, err, run.stderr.String(), want)
	}

	run = newDialogue(t, "en", "n\n", options)

	if got, err := run.dialogue.Again(problem); err != nil || got {
		t.Errorf("Again() answered no = %t, %v, want false", got, err)
	}
}

func TestConsoleDialogue_AgainSaysNothingWhereNoQuestionReachesTheUser(t *testing.T) {
	t.Parallel()

	problem := &LayerError{Path: "global.toml", Err: ErrSyntax}

	for name, options := range map[string]console.Options{
		"no_terminal": {},
		"stderr_file": {StdinIsTerminal: true},
		"json":        {StdinIsTerminal: true, StderrIsTerminal: true, JSON: true},
		"yes":         {StdinIsTerminal: true, StderrIsTerminal: true, Yes: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			run := newDialogue(t, "en", "y\n", options)

			got, err := run.dialogue.Again(problem)
			if err != nil || got || run.stderr.Len() != 0 {
				t.Errorf("Again() = %t, %v after %q, want false and nothing printed: the error that stops the command says it", got, err, run.stderr.String())
			}
		})
	}
}

func TestCommandIniEdit_ChangesTheLayerAndPrintsTheWritingDocument(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	fake := platformtest.NewFakeEditor(t, "[settings]\nmemory_limit = \"512M\"\n\n[extensions]\ngd = true\n")

	got := runCommand(t, "en", s.WithEditor(waitingEditor(fake)), "ini", "edit", "--json")

	if got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ini edit --json = exit %d, stderr %q, want exit 0 and no stderr", got.code, got.stderr)
	}

	var document Writing
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
		t.Fatalf("phpv ini edit --json printed %q, want a JSON document: %v", got.stdout, err)
	}

	if diff := cmp.Diff([]ChangedName{changedSetting("memory_limit", new("512M"))}, document.Changed); diff != "" {
		t.Errorf("phpv ini edit --json changed (-want +got):\n%s", diff)
	}

	if document.Layer != "global" || len(document.Versions) != 2 {
		t.Errorf("phpv ini edit --json = layer %q with %d versions, want global with 2", document.Layer, len(document.Versions))
	}
}

func TestCommandIniEdit_RefusesWhatItCannotDo(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)
	fake := platformtest.NewFakeEditor(t, platformtest.Keep)
	editor := waitingEditor(fake)

	tests := []struct {
		name string
		args []string
		code int
		want string
	}{
		{name: "an_argument", args: []string{"ini", "edit", "memory_limit"}, code: 2, want: "phpv ini edit"},
		{name: "a_version_that_is_not_installed", args: []string{"ini", "edit", "--php", "8.3"}, code: 1, want: "PHP 8.3 is not installed"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := runCommand(t, "en", s.WithEditor(editor), tc.args...)
			if got.code != tc.code || !strings.Contains(got.stderr, tc.want) {
				t.Errorf("phpv %s = exit %d, stderr %q, want exit %d naming %q", strings.Join(tc.args, " "), got.code, got.stderr, tc.code, tc.want)
			}
		})
	}

	if fake.Runs() != 0 {
		t.Errorf("the editor ran %d times, want 0", fake.Runs())
	}
}

func TestCommandIniEdit_ReportsAnEditorThatCannotRun(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	got := runCommand(t, "en", s.WithEditor(missingEditor()), "ini", "edit")

	want := consoletest.ErrorBlock("The text editor phpv-no-such-editor did not start or ended with an error", "Check the EDITOR environment variable, or unset it to use Notepad")
	if got.code != 1 || got.stderr != want {
		t.Errorf("phpv ini edit with a missing editor = exit %d, stderr %q, want exit 1 and %q", got.code, got.stderr, want)
	}
}

func TestCommandIniEdit_WithoutAWaitingEditorAndNobodyToAskIsNoEditor(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)
	fake := platformtest.NewFakeEditor(t, platformtest.Keep)

	got := runCommand(t, "en", s.WithEditor(notepadEditor(fake)), "ini", "edit")

	if got.code != 1 || !strings.Contains(got.stderr, "There is no text editor to open the layer in.") || fake.Runs() != 0 {
		t.Errorf("phpv ini edit = exit %d, stderr %q after %d runs, want exit 1, no_editor, and no run", got.code, got.stderr, fake.Runs())
	}
}

func TestCommandIniEdit_PrintsAnUnchangedCopyAsTheResult(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	fake := platformtest.NewFakeEditor(t, platformtest.Keep)

	for lang, want := range map[i18n.Lang]string{
		"en": "The copy did not change, so nothing was written\n",
		"es": "La copia no cambió, así que no se escribió nada\n",
	} {
		got := runCommand(t, lang, s.WithEditor(waitingEditor(fake)), "ini", "edit")
		if got.code != 0 || got.stdout != want || got.stderr != "" {
			t.Errorf("phpv ini edit (unchanged) in %s = %+v, want exit 0 and %q on stdout", lang, got, want)
		}
	}
}

func TestCommandIniEdit_PrintsTheVersionsAnUnchangedCopyRegenerated(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		lang   i18n.Lang
		stdout string
	}{
		{
			name: "english", lang: "en",
			stdout: "The copy did not change, so the layer was not written\nphp.ini regenerated: 8.4\n",
		},
		{
			name: "spanish", lang: "es",
			stdout: "La copia no cambió, así que la capa no se escribió\nphp.ini regenerado: 8.4\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := afterAFailedRename(t, "8.4")
			withoutPHP(t, h, "8.5")

			fake := platformtest.NewFakeEditor(t, platformtest.Keep)

			got := runCommand(t, tc.lang, s.WithEditor(waitingEditor(fake)), "ini", "edit")
			if diff := cmp.Diff(ran(tc.stdout, ""), got, cmp.AllowUnexported(commandRun{})); diff != "" {
				t.Errorf("phpv ini edit (unchanged) in %s (-want +got):\n%s", tc.lang, diff)
			}
		})
	}
}

func TestCommandIniEdit_PutsTheVersionsAnUnchangedCopyRegeneratedInItsDocument(t *testing.T) {
	t.Parallel()

	h, s := afterAFailedRename(t, "8.4")
	withoutPHP(t, h, "8.5")

	fake := platformtest.NewFakeEditor(t, platformtest.Keep)

	got := runCommand(t, "en", s.WithEditor(waitingEditor(fake)), "ini", "edit", "--json")

	var document Writing
	if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code != 0 || got.stderr != "" {
		t.Fatalf("phpv ini edit --json (unchanged) = exit %d, stdout %q, stderr %q: %v", got.code, got.stdout, got.stderr, err)
	}

	if diff := cmp.Diff(regenerated("8.4"), document.Versions); diff != "" || len(document.Changed) != 0 {
		t.Errorf("phpv ini edit --json (unchanged) = %+v, want no change and 8.4 regenerated; versions (-want +got):\n%s", document, diff)
	}
}

func TestCommandIniEdit_ABrokenCopyIsALayerInvalidError(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	fake := platformtest.NewFakeEditor(t, brokenCopy)

	got := runCommand(t, "en", s.WithEditor(waitingEditor(fake)), "ini", "edit")

	if got.code != 1 || !strings.Contains(got.stderr, `cannot be used at "memory_limit": it is an array.`) {
		t.Errorf("phpv ini edit with a broken copy = exit %d, stderr %q, want exit 1 naming memory_limit", got.code, got.stderr)
	}

	kept := fake.Opened(t, 1)
	if want := ". What you wrote is in " + kept; !strings.HasSuffix(strings.Join(strings.Fields(got.stderr), " "), want) {
		t.Errorf("phpv ini edit with a broken copy = stderr %q, want it to end in %q", got.stderr, want)
	}

	assertKept(t, kept, brokenCopy)

	if string(readFile(t, h.GlobalLayerPath())) != handLayer {
		t.Errorf("global layer = %q, want it as it was", readFile(t, h.GlobalLayerPath()))
	}
}

func TestCommandIniEdit_ACopyThatTurnsOnAMissingDLLIsAnErrorThatPrintsNoResult(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	before := snapshot(t, h.Root())
	fake := platformtest.NewFakeEditor(t, missingDLLCopy)

	got := runCommand(t, "en", s.WithEditor(waitingEditor(fake)), "ini", "edit", "--php", "8.5")

	wantError := consoletest.ErrorBlock("PHP 8.5 has no php_opcache.dll, so its layer cannot turn that extension on",
		"Choose a version that has php_opcache.dll, or run phpv ext reset opcache --php 8.5 to leave it out of that layer. "+
			"What you wrote is in "+fake.Opened(t, 1))
	if got.code != 1 || got.stdout != "" || got.stderr != wantError {
		t.Errorf("phpv ini edit --php 8.5 = exit %d, stdout %q, stderr %q, want exit 1, no result and stderr %q", got.code, got.stdout, got.stderr, wantError)
	}

	assertNothingWritten(t, h, before)
}
