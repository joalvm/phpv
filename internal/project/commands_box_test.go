package project

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpini"
)

// What the English box says, and the end of its first drawing, which a test
// waits for before it presses a key.
const (
	boxQuestion = "Which extensions do I turn on?"
	boxKeys     = "esc leave"
)

// boxMachine returns a machine whose 8.5 has the DLLs of names, with the
// extensions of on turned on in the global layer.
func boxMachine(t *testing.T, names, on []string) machine {
	t.Helper()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: names}})
	if len(on) > 0 {
		m.turnOn(t, on...)
	}

	return m
}

// pressing runs phpv with args in dir for a user who presses keys once the
// box is open, and returns what it did.
func (m machine) pressing(t *testing.T, dir string, args []string, keys ...string) result {
	t.Helper()

	user := m.sit(t, english(), dir, args...)

	user.waitFor(boxKeys)
	user.press(keys...)

	return user.finish()
}

// globalOn returns the extensions that the global layer turns on, sorted.
func globalOn(t *testing.T, m machine) []string {
	t.Helper()

	matrix, err := m.ini.ExtensionMatrix("")
	if err != nil {
		t.Fatalf("read the matrix of extensions: %v", err)
	}

	var on []string

	for _, row := range matrix.Extensions {
		if row.Global == phpini.ExtensionOn {
			on = append(on, row.Name)
		}
	}

	return on
}

// layerOn returns the extensions that the layer of minor turns on, sorted.
func layerOn(t *testing.T, m machine, minor string) []string {
	t.Helper()

	path, err := m.home.LayerPath(minor)
	if err != nil {
		t.Fatal(err)
	}

	layer, err := phpini.ReadLayer(path)
	if err != nil {
		t.Fatalf("read the layer of %s: %v", minor, err)
	}

	var on []string

	for name, state := range layer.Extensions {
		if state {
			on = append(on, name)
		}
	}

	slices.Sort(on)

	return on
}

func TestSync_TheBoxShowsEveryStateOfTheTableInOrder(t *testing.T) {
	t.Parallel()

	m := boxMachine(t, []string{"gd", "intl", "curl", "fileinfo"}, []string{"curl", "fileinfo"})

	off := phpini.ExtensionRequest{Version: "8.5", Names: []string{"curl"}, State: phpini.ExtensionOff}
	if _, err := m.ini.SetExtensions(t.Context(), off); err != nil {
		t.Fatalf("turn curl off in the layer of 8.5: %v", err)
	}

	lock := `{"packages": [
		{"name": "phpoffice/phpspreadsheet", "require": {"ext-gd": "*", "ext-fileinfo": "*"}},
		{"name": "intervention/image", "require": {"ext-gd": "*"}},
		{"name": "league/flysystem-local", "require": {"ext-fileinfo": "*"}}]}`
	dir := projectIn(t, "app", composerWith("acme/shop-api", "^8.3", "gd", "intl", "curl", "fileinfo", "redis", "json", "ctype"), lock)

	user := m.sit(t, english(), dir, "sync")

	user.waitFor(boxKeys)
	consoletest.Golden(t, user.screen())

	user.press(keyEsc)
	user.finish()
}

func TestSync_TheBoxNamesTheCommandThatTurnsOnWhatTheVersionTurnsOff(t *testing.T) {
	t.Parallel()

	m := boxMachine(t, []string{"gd", "intl", "curl", "fileinfo"}, []string{"curl", "fileinfo"})

	off := phpini.ExtensionRequest{Version: "8.5", Names: []string{"curl"}, State: phpini.ExtensionOff}
	if _, err := m.ini.SetExtensions(t.Context(), off); err != nil {
		t.Fatalf("turn curl off in the layer of 8.5: %v", err)
	}

	dir := projectIn(t, "app", composerWith("acme/shop-api", "^8.3", "gd", "intl", "curl", "fileinfo"), "")

	user := m.sit(t, english(), dir, "sync")
	user.waitFor(boxKeys)

	for range 3 {
		user.press(keyDown)
	}

	user.waitFor("› ! curl")

	if screen, want := user.screen(), "curl: run phpv ext enable curl --php 8.5 to turn it on"; !strings.Contains(screen, want) {
		t.Errorf("the box with the cursor on curl shows:\n%s\nwant the line %q", screen, want)
	}

	user.press(keyEsc)
	user.finish()
}

func TestSync_TheBoxOpensForAnyNumberOfPendingExtensionsAndForNoneItDoesNot(t *testing.T) {
	t.Parallel()

	many := make([]string, 30)
	for i := range many {
		many[i] = fmt.Sprintf("ext%02d", i+1)
	}

	tests := []struct {
		name    string
		pending []string
		want    string
	}{
		{name: "one_pending", pending: []string{"gd"}, want: "1 extension turned on."},
		{name: "thirty_pending", pending: many, want: "30 extensions turned on."},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := boxMachine(t, append([]string{"intl"}, tc.pending...), []string{"intl"})
			dir := projectIn(t, "app", composerWith("acme/shop-api", "^8.3", append([]string{"intl"}, tc.pending...)...), "")

			user := m.sit(t, english(), dir, "sync")

			user.waitFor(boxKeys)

			if screen := user.screen(); !strings.Contains(screen, "› ■ "+tc.pending[0]) || !strings.Contains(screen, fmt.Sprintf("%d marked", len(tc.pending))) {
				t.Errorf("the box of %d pending extensions shows:\n%s\nwant the cursor on %s and every row marked", len(tc.pending), screen, tc.pending[0])
			}

			user.press(keyEnter)

			got := user.finish()
			if shown := consoletest.Collapsed(consoletest.Shown(got.stdout)); !strings.Contains(shown, tc.want) || got.code != 0 {
				t.Errorf("phpv sync exit code = %d and it showed:\n%s\nwant it to say %q", got.code, consoletest.Shown(got.stdout), tc.want)
			}
		})
	}
}

func TestSync_OpensNoBoxWhenNoExtensionIsPending(t *testing.T) {
	t.Parallel()

	m := boxMachine(t, []string{"intl"}, []string{"intl"})
	dir := projectIn(t, "app", composerWith("acme/shop-api", "^8.3", "intl", "redis"), "")

	got := m.sit(t, english(), dir, "sync").finish()

	if shown := consoletest.Collapsed(consoletest.Shown(got.stdout)); strings.Contains(shown, boxQuestion) || !strings.Contains(shown, "INFO Nothing to turn on. The project only lacks redis.") || got.code != 0 {
		t.Errorf("phpv sync with nothing pending exit code = %d and it showed:\n%s\nwant no box, and what the project lacks", got.code, consoletest.Shown(got.stdout))
	}
}

func TestSync_TurnsOnWhatTheUserMarkedAndTheLastBlockNamesTheRest(t *testing.T) {
	t.Parallel()

	m := boxMachine(t, []string{"gd", "intl", "zip"}, []string{"zip"})
	dir := projectIn(t, "app", composerWith("acme/shop-api", "^8.3", "gd", "intl", "zip"), "")

	got := m.pressing(t, dir, []string{"sync"}, keyDown, keySpace, keyEnter)
	shown := consoletest.Collapsed(consoletest.Shown(got.stdout))

	for _, want := range []string{
		"INFO Turning on in PHP 8.5.",
		"gd TURNED ON",
		"DONE 1 extension turned on. The project only lacks intl.",
	} {
		if !strings.Contains(shown, want) {
			t.Errorf("phpv sync with intl unmarked showed:\n%s\nwant it to say %q", consoletest.Shown(got.stdout), want)
		}
	}

	if on, want := layerOn(t, m, "8.5"), []string{"gd"}; !cmp.Equal(on, want) {
		t.Errorf("the layer of 8.5 turns on %v, want %v: gd was marked, intl was not", on, want)
	}

	if on, want := globalOn(t, m), []string{"zip"}; !cmp.Equal(on, want) {
		t.Errorf("the global layer turns on %v, want %v: phpv sync writes it no more", on, want)
	}

	if strings.Contains(got.stdout, `"php"`) || got.code != 0 {
		t.Errorf("phpv sync exit code = %d and it printed the document of --json:\n%s", got.code, got.stdout)
	}
}

func TestSync_WritesNothingWhenTheUserLeavesTheBox(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		keys []string
		code int
		// says is what the run shows after the box, and "" when it shows
		// nothing.
		says string
	}{
		{name: "esc", keys: []string{keyEsc}, says: "INFO No changes: no extension was turned on."},
		{name: "every_row_unmarked_and_enter", keys: []string{"a", keyEnter}, says: "INFO No changes: no extension was turned on."},
		{name: "ctrl_c", keys: []string{keyCtrlC}, code: 1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := boxMachine(t, []string{"gd", "intl"}, nil)
			dir := projectIn(t, "app", composerWith("acme/shop-api", "^8.3", "gd", "intl"), "")

			user := m.sit(t, english(), dir, "sync")
			user.waitFor(boxKeys)

			before := filesUnder(t, m.home.Root())

			user.press(tc.keys...)

			got := user.finish()
			shown := consoletest.Collapsed(consoletest.Shown(got.stdout))

			if got.code != tc.code {
				t.Errorf("phpv sync after %q exit code = %d, want %d", tc.keys, got.code, tc.code)
			}

			if says := strings.Contains(shown, "INFO"); says != (tc.says != "") || !strings.Contains(shown, tc.says) {
				t.Errorf("phpv sync after %q showed:\n%s\nwant it to say %q, and nothing if empty", tc.keys, consoletest.Shown(got.stdout), tc.says)
			}

			if diff := cmp.Diff(before, filesUnder(t, m.home.Root())); diff != "" {
				t.Errorf("the files of the phpv folder after %q (-before +after):\n%s", tc.keys, diff)
			}
		})
	}
}

func TestSync_TheLineBelowTheBoxNamesAsManyAskersAsFit(t *testing.T) {
	t.Parallel()

	long := "vendor/" + strings.Repeat("x", 53)
	require := func(extension string) string { return `"require": {"ext-` + extension + `": "*"}` }
	packages := []string{`{"name": "` + long + `", ` + require("gd") + `}`}

	for i := range 12 {
		packages = append(packages, fmt.Sprintf(`{"name": "acme/ask-%02d", %s}`, i+1, require("intl")))
	}

	lock := `{"packages": [` + strings.Join(packages, ",") + `]}`
	m := boxMachine(t, []string{"gd", "intl"}, nil)
	dir := projectIn(t, "app", composerWith("acme/shop-api", "^8.3", "intl"), lock)

	user := m.sit(t, english(), dir, "sync")

	user.waitFor(boxKeys)

	first := user.screen()

	user.press(keyDown)
	user.waitFor("intl: ")

	consoletest.Golden(t, first+"\n----\n"+user.screen())

	user.press(keyEsc)
	user.finish()
}

func TestSync_TheBoxNamesThePHPOfItsColumnAndWritesItsLayerAlone(t *testing.T) {
	t.Parallel()

	builds := map[string]build{
		"8.4": {patch: "8.4.9", dlls: []string{"gd", "intl"}},
		"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl"}},
	}
	m := newMachine(t, "8.4", builds)
	m.turnOn(t, "intl")

	dir := projectIn(t, "app", composerWith("acme/shop-api", "^8.3", "gd", "intl"), "")
	user := m.sit(t, english(), dir, "sync")

	user.waitFor(boxKeys)
	consoletest.Golden(t, user.screen())

	user.press(keyEnter)

	got := user.finish()

	if !strings.Contains(consoletest.Collapsed(consoletest.Shown(got.stdout)), "INFO Turning on in PHP 8.4.") {
		t.Errorf("phpv sync showed:\n%s\nwant the INFO of PHP 8.4", consoletest.Shown(got.stdout))
	}

	if on, want := globalOn(t, m), []string{"intl"}; !cmp.Equal(on, want) {
		t.Errorf("the global layer after phpv sync turns on %v, want %v", on, want)
	}

	// The version already gets intl from the global layer.
	if on, want := layerOn(t, m, "8.4"), []string{"gd"}; !cmp.Equal(on, want) {
		t.Errorf("the layer of 8.4 after phpv sync turns on %v, want %v", on, want)
	}
}

func TestSync_AnExtensionThatAnotherPhpvTurnedOnWhileTheBoxWasOpenIsNotLacking(t *testing.T) {
	t.Parallel()

	m := boxMachine(t, []string{"gd"}, nil)
	user := m.sit(t, english(), projectIn(t, "app", composerWith("acme/shop-api", "^8.3", "gd"), ""), "sync")

	user.waitFor(boxKeys)
	m.turnOn(t, "gd")
	user.press(keyEnter)

	if got, want := consoletest.Collapsed(consoletest.Shown(user.finish().stdout)), "DONE The project has everything it asks for."; !strings.Contains(got, want) {
		t.Errorf("phpv sync showed %q, want %q", got, want)
	}
}

func TestSync_AsksNoOneWhereNoOneCanAnswer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		// on says which of the two streams is a terminal; stdin and stderr
		// both are one in a run that asks.
		stdin, stderr bool
	}{
		{name: "yes", args: []string{"sync", "--yes"}, stdin: true, stderr: true},
		{name: "json", args: []string{"sync", "--json"}, stdin: true, stderr: true},
		{name: "stdin_is_no_terminal", args: []string{"sync"}, stderr: true},
		{name: "stderr_is_no_terminal", args: []string{"sync"}, stdin: true},
		{name: "a_check", args: []string{"sync", "--check"}, stdin: true, stderr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := boxMachine(t, []string{"gd", "intl"}, nil)
			dir := projectIn(t, "app", composerWith("acme/shop-api", "^8.3", "gd", "intl"), "")

			user := m.sitOn(t, english(), dir, func(opts *console.Options) {
				opts.StdinIsTerminal, opts.StderrIsTerminal = tc.stdin, tc.stderr
			}, tc.args...)

			got := user.finish()

			// --check writes nothing, and fails because gd and intl are off.
			code, want := 0, []string{"gd", "intl"}
			if tc.name == "a_check" {
				code, want = 1, nil
			}

			if strings.Contains(got.stdout, boxQuestion) || got.code != code {
				t.Errorf("phpv %v exit code = %d and it showed:\n%s\nwant no box and %d", tc.args, got.code, got.stdout, code)
			}

			if on := layerOn(t, m, "8.5"); !cmp.Equal(on, want) {
				t.Errorf("the layer of 8.5 after phpv %v turns on %v, want %v", tc.args, on, want)
			}
		})
	}
}
