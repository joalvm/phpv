package screen

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/exp/teatest/v2"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/composer/composertest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
	"github.com/joalvm/phpv/internal/versions"
)

// activePatch is the patch version that the fake builds report.
const activePatch = "8.5.13"

// fixture is what a screen under test reads, a phpv folder with two fake
// builds, and the tab that the test opens it on.
type fixture struct {
	home    home.Home
	options Options
	openOn  Tab
}

// newFixture returns the options of a screen in lang with color off, open on
// Extensions, over the phpv folder of phpinitest and a machine where every check
// passes.
func newFixture(t *testing.T, lang i18n.Lang) fixture {
	t.Helper()

	h, service := phpinitest.NewService(t)
	client := download.New(download.Options{Backoff: time.Millisecond})

	// Every php.ini has the layers, so no tab has one to warn of.
	for _, minor := range []string{"8.4", "8.5"} {
		if _, err := service.Generate(t.Context(), minor, phpinitest.VersionFolder(t, h, minor)); err != nil {
			t.Fatalf("write the php.ini of %s: %v", minor, err)
		}
	}

	return fixture{home: h, openOn: Extensions, options: Options{
		Service:    service,
		Versions:   newVersions(t, h),
		Composer:   composer.New(h, client, composertest.NewServer(t).URL),
		Translator: translator(t, lang),
		Doctor:     finding(soundReport()),
	}}
}

// newVersions returns the versions of h, where every build is the one of
// activePatch, over fake servers that publish nothing, so the tab Versions reads
// without the network.
func newVersions(t *testing.T, h home.Home) *versions.Service {
	t.Helper()

	server := phpbuildtest.NewServer(t)
	client := download.New(download.Options{Backoff: time.Millisecond})

	return versions.New(h, versions.Options{
		ProductVersion: func(string) (string, error) { return activePatch, nil },
		Client:         client,
		Sources:        phpbuild.Sources{Downloads: server.URL, Branches: server.BranchesURL()},
		Composer:       composer.New(h, client, composertest.NewServer(t).URL),
	})
}

// translator returns the translator of lang.
func translator(t *testing.T, lang i18n.Lang) *i18n.Translator {
	t.Helper()

	texts, err := i18n.New(lang)
	if err != nil {
		t.Fatalf("i18n.New(%q) error = %v", lang, err)
	}

	return texts
}

// projectFolder returns a folder whose composer.json holds manifest.
func projectFolder(t *testing.T, manifest string) string {
	t.Helper()

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "composer.json"), []byte(manifest), 0o600); err != nil {
		t.Fatalf("write composer.json: %v", err)
	}

	return dir
}

// opened returns the screen of f once it has read what it shows, in a
// terminal of width by height.
func (f fixture) opened(t *testing.T, width, height int) Model {
	t.Helper()

	m := New(t.Context(), f.options).show(f.openOn)
	sized, read := m.step(tea.WindowSizeMsg{Width: width, Height: height})

	return settled(t, sized, tea.Batch(m.Init(), read))
}

// resized returns m in a terminal of width by height.
func resized(m Model, width, height int) Model {
	return updated(m, tea.WindowSizeMsg{Width: width, Height: height})
}

// updated gives msg to m and returns the model, with the command dropped.
func updated(m Model, msg tea.Msg) Model {
	next, _ := m.step(msg)

	return next
}

// settled runs cmd, and the commands that its messages ask, and gives m every
// message that they return, until none is left. A tick of the spinner is the
// one message that it drops, so it never waits for one.
func settled(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()

	for _, msg := range messagesOf(cmd) {
		next, again := m.step(msg)
		m = settled(t, next, again)
	}

	return m
}

// messagesOf runs cmd, and the commands of the batches that it returns, and
// gives what they return, but a tick of the spinner.
func messagesOf(cmd tea.Cmd) []tea.Msg {
	if cmd == nil {
		return nil
	}

	switch msg := cmd().(type) {
	case tea.BatchMsg:
		var msgs []tea.Msg
		for _, inner := range msg {
			msgs = append(msgs, messagesOf(inner)...)
		}

		return msgs
	case spinner.TickMsg:
		return nil
	default:
		return []tea.Msg{msg}
	}
}

// quits reports whether cmd quits the program.
func quits(cmd tea.Cmd) bool {
	for _, msg := range messagesOf(cmd) {
		if _, ok := msg.(tea.QuitMsg); ok {
			return true
		}
	}

	return false
}

// turnsOnGD returns the keys that leave one change waiting on the tab
// Extensions of a fixture, gd on, and then more.
func turnsOnGD(more ...string) []string {
	return append([]string{"/", "g", "d", "enter", "space"}, more...)
}

// press returns the key press of name: a letter or a sign as itself, and a
// named key, like tab or ctrl+c, by its name.
func press(name string) tea.KeyPressMsg {
	named := map[string]tea.KeyPressMsg{
		"tab":       {Code: tea.KeyTab},
		"shift+tab": {Code: tea.KeyTab, Mod: tea.ModShift},
		"esc":       {Code: tea.KeyEscape},
		"enter":     {Code: tea.KeyEnter},
		"space":     {Code: tea.KeySpace, Text: " "},
		"up":        {Code: tea.KeyUp},
		"down":      {Code: tea.KeyDown},
		"pgup":      {Code: tea.KeyPgUp},
		"pgdown":    {Code: tea.KeyPgDown},
		"home":      {Code: tea.KeyHome},
		"end":       {Code: tea.KeyEnd},
		"ctrl+c":    {Code: 'c', Mod: tea.ModCtrl},
		"ctrl+s":    {Code: 's', Mod: tea.ModCtrl},
		"left":      {Code: tea.KeyLeft},
		"right":     {Code: tea.KeyRight},
		"delete":    {Code: tea.KeyDelete},
		"backspace": {Code: tea.KeyBackspace},
	}

	if msg, found := named[name]; found {
		return msg
	}

	return tea.KeyPressMsg{Code: []rune(name)[0], Text: name}
}

// pressed returns m after each of keys, one after another, with the commands
// that they ask run in between.
func pressed(t *testing.T, m Model, keys ...string) Model {
	t.Helper()

	for _, name := range keys {
		next, cmd := m.step(press(name))
		m = settled(t, next, cmd)
	}

	return m
}

// shown returns what the screen draws, line by line, without the spaces at
// the end of each.
func shown(m Model) []string {
	lines := strings.Split(m.View().Content, "\n")
	for i, line := range lines {
		lines[i] = strings.TrimRight(line, " ")
	}

	return lines
}

// onWindows returns content with the folder of a version as Windows writes it,
// which is how the drawings have it, so they hold where the tests run elsewhere.
func onWindows(content string) string {
	return strings.ReplaceAll(content, "versions/", `versions\`)
}

// testWait bounds every wait of a program test. A wait runs out only when the
// screen never shows what the test expects, which fails the test.
const testWait = 10 * time.Second

func TestProgram_ReadsTheHeaderAndTheLayersAndLeavesWithQ(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	tm := teatest.NewTestModel(t, New(t.Context(), f.options), teatest.WithInitialTermSize(80, 24))

	// The header says the active PHP once it is read, and the grid shows when
	// the layers are read.
	tm.Send(press("2"))
	teatest.WaitFor(t, tm.Output(), func(out []byte) bool {
		return bytes.Contains(out, []byte("active PHP 8.5.13")) && bytes.Contains(out, []byte("extension"))
	}, teatest.WithDuration(testWait))

	for _, name := range []string{"tab", "5", "shift+tab", "q"} {
		tm.Send(press(name))
	}

	final, ok := tm.FinalModel(t, teatest.WithFinalTimeout(testWait)).(Model)
	if !ok {
		t.Fatal("the final model is not the model of the screen")
	}

	if final.tab != Composer {
		t.Errorf("after 2, tab, 5 and shift+tab the screen ends on tab %d, want tab %d", final.tab, Composer)
	}
}
