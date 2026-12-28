package config

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
	"github.com/joalvm/phpv/internal/phpmanual"
	"github.com/joalvm/phpv/internal/screen/config/configtest"
	"github.com/joalvm/phpv/internal/screen/window"
)

// newModel returns the model of the tabs in lang, without color, 79 columns
// wide and tall enough for a short list.
func newModel(t *testing.T, lang i18n.Lang) Model {
	t.Helper()

	return newWith(t, lang, false).Resize(79, 40)
}

// newWith returns the model of the tabs in lang, with color or without it.
func newWith(t *testing.T, lang i18n.Lang, color bool) Model {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatalf("i18n.New(%q) error = %v", lang, err)
	}

	return New(t.Context(), Options{Translator: translator, Color: color})
}

// read gives m what a read of extensions and settings returns, with the manual
// of its language.
func read(t *testing.T, m Model, extensions phpini.LoadedExtensions, settings phpini.SettingList) Model {
	t.Helper()

	manual, err := phpmanual.Open(string(m.opts.Translator.Language()))
	if err != nil {
		t.Fatalf("phpmanual.Open() error = %v", err)
	}

	m, _ = m.Update(LoadedMsg{Extensions: extensions, Settings: settings, Manual: manual})

	return m
}

// keyOf returns the press of the key called name, or of its first letter.
func keyOf(name string) tea.KeyPressMsg {
	codes := map[string]tea.Key{
		"up": {Code: tea.KeyUp}, "down": {Code: tea.KeyDown},
		"left": {Code: tea.KeyLeft}, "right": {Code: tea.KeyRight},
		"enter": {Code: tea.KeyEnter}, "esc": {Code: tea.KeyEscape},
		"space": {Code: tea.KeySpace, Text: " "}, "delete": {Code: tea.KeyDelete},
		"backspace": {Code: tea.KeyBackspace}, "ctrl+s": {Code: 's', Mod: tea.ModCtrl},
	}

	if pressed, known := codes[name]; known {
		return tea.KeyPressMsg(pressed)
	}

	r := []rune(name)[0]

	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// press gives m the keys called names; any other name is typed.
func press(m Model, names ...string) Model {
	for _, name := range names {
		if keyOf(name).Code != []rune(name)[0] {
			m, _ = m.Update(keyOf(name))

			continue
		}

		for _, r := range name {
			m, _ = m.Update(keyOf(string(r)))
		}
	}

	return m
}

// hints returns the keys of the footer of m, as the screen writes them.
func hints(m Model) string {
	words := make([]string, 0, len(m.Hints()))
	for _, hint := range m.Hints() {
		words = append(words, hint.Key+" "+hint.Word)
	}

	return strings.Join(words, "  ")
}

// told returns what the last key of names tells the screen, or "" when it
// says nothing.
func told(t *testing.T, m Model, names ...string) string {
	t.Helper()

	last := len(names) - 1
	_, cmd := press(m, names[:last]...).Update(keyOf(names[last]))

	if cmd == nil {
		return ""
	}

	notice, ok := cmd().(window.NoticeMsg)
	if !ok {
		t.Fatalf("after %q the tabs send %#v", names, cmd())
	}

	return m.opts.Translator.Text(notice.Text.Key, notice.Text.Args...)
}

// shown returns the lines of m without color and without the blanks that end
// them.
func shown(m Model) []string {
	lines := m.View()
	for i := range lines {
		lines[i] = strings.TrimRight(ansi.Strip(lines[i]), " ")
	}

	return lines
}

// rowOf returns the line of the row called name with one space between its
// words and without the cursor, or "" when no line has it.
func rowOf(m Model, name string) string {
	for _, line := range shown(m) {
		words := strings.Fields(strings.Replace(line, "›", "", 1))
		if slices.Contains(words[:min(len(words), 2)], name) {
			return strings.Join(words, " ")
		}
	}

	return ""
}

func TestModel_ReadsTheExtensionsAndSettingsOfEveryVersion(t *testing.T) {
	t.Parallel()

	_, service := phpinitest.NewService(t)
	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatalf("i18n.New() error = %v", err)
	}

	m := New(t.Context(), Options{Service: service, Translator: translator}).Resize(79, 40)
	if m.Init() == nil {
		t.Fatal("Init() = nil, want the read of the layers")
	}

	if lines := shown(m); len(lines) != 1 || !strings.Contains(lines[0], translator.Text("screen.loading")) {
		t.Errorf("before the read the tab shows %q, want the spinner", lines)
	}

	m, _ = m.Update(m.load()())

	if err := m.Err(); err != nil {
		t.Fatalf("Err() = %v after the read", err)
	}

	if got := shown(m)[0]; !strings.Contains(got, "○ 8.4   ○ 8.5") {
		t.Errorf("the scope line is %q, want 8.4 and 8.5", got)
	}

	if rowOf(m, "gd") == "" || rowOf(m.Show(Settings), "memory_limit") == "" {
		t.Errorf("gd or memory_limit has no row:\n%s", strings.Join(shown(m), "\n"))
	}
}

func TestModel_ReadsAgainWhenTheUserComesBackAfterAFailure(t *testing.T) {
	t.Parallel()

	failure := errors.New("php.exe does not run")

	m, told := newModel(t, i18n.English).Update(LoadedMsg{Err: failure})
	if told != nil || !errors.Is(m.Err(), failure) || len(m.View()) != 0 {
		t.Errorf("after a failed read Err() = %v and the tab shows %q", m.Err(), m.View())
	}

	if _, cmd := m.Start(); cmd != nil {
		t.Error("Start() reads again before the user comes back")
	}

	again, cmd := m.Show(Settings).Start()
	if again.Err() != nil || cmd == nil {
		t.Errorf("coming back: Err() = %v, a read = %t; want no error and a read", again.Err(), cmd != nil)
	}
}

func TestModel_KeepsWhatItShowsWhenAReadAfterAChangeFails(t *testing.T) {
	t.Parallel()

	m := read(t, newModel(t, i18n.English), configtest.Extensions(), configtest.Settings())

	if m.Reload() == nil {
		t.Fatal("Reload() = nil, want a read")
	}

	failed, cmd := m.Update(LoadedMsg{Err: errors.New("busy")})
	if cmd == nil {
		t.Fatal("a failed read after a change tells nothing")
	}

	notice, ok := cmd().(window.NoticeMsg)
	if !ok || notice.Kind != window.Problem || notice.Err == nil {
		t.Errorf("a failed read after a change tells %#v, want a problem with its error", cmd())
	}

	if failed.Err() != nil || rowOf(failed, "bcmath") == "" {
		t.Errorf("a failed read after a change dropped the rows: %v", failed.Err())
	}

}

func TestModel_ReadsAgainOnceWhenTheUserComesBackAfterAFailedReload(t *testing.T) {
	t.Parallel()

	m := read(t, newModel(t, i18n.English), configtest.Extensions(), configtest.Settings())
	failed, _ := m.Update(LoadedMsg{Err: errors.New("busy")})

	// The screen calls Start after every message.
	if _, cmd := failed.Start(); cmd != nil {
		t.Error("a failed read is read again before the user comes back")
	}

	back, cmd := failed.Show(Extensions).Start()
	if cmd == nil {
		t.Error("coming back after a failed read does not read again")
	}

	if _, again := back.Show(Extensions).Start(); again != nil {
		t.Error("coming back once more reads twice")
	}
}

func TestModel_SaysNothingOfAReadThatTheUserStopped(t *testing.T) {
	t.Parallel()

	m := read(t, newModel(t, i18n.English), configtest.Extensions(), configtest.Settings())

	canceled, cmd := m.Update(LoadedMsg{Err: context.Canceled})
	if cmd != nil || canceled.Err() != nil || rowOf(canceled, "bcmath") == "" {
		t.Errorf("a canceled read tells something: %v", canceled.Err())
	}
}

func TestModel_SaysToInstallAVersionWhenThereIsNone(t *testing.T) {
	t.Parallel()

	tests := map[i18n.Lang]string{
		i18n.English: "  No PHP is installed. Install a version in the Versions tab.",
		"es":         "  No hay PHP instalado. Instala una versión en la pestaña Versiones.",
	}

	for lang, want := range tests {
		m := read(t, newModel(t, lang), phpini.LoadedExtensions{}, phpini.SettingList{})

		if lines := shown(press(m, "right", "/", "x")); len(lines) != 1 || lines[0] != want {
			t.Errorf("%s: with no version the tab shows %q, want %q", lang, lines, want)
		}
	}
}

func TestModel_SearchesEachTabOnItsOwn(t *testing.T) {
	t.Parallel()

	m := press(read(t, newModel(t, i18n.English), configtest.Extensions(), configtest.Settings()), "/", "curl", "enter")

	if got := shown(m.Show(Settings))[1]; !strings.HasSuffix(got, "251 directives") {
		t.Errorf("the search of Extensions reaches Settings: %q", got)
	}

	if got := shown(m)[1]; !strings.Contains(got, "1 of 65") {
		t.Errorf("the search of Extensions is gone: %q", got)
	}

	typing := press(m, "/")
	if !typing.Typing() || m.Typing() {
		t.Error("Typing() does not follow the search of the tab")
	}

	pasted, _ := typing.Update(tea.PasteMsg{Content: "x\n"})
	if got := shown(pasted)[1]; !strings.Contains(got, "curlx") {
		t.Errorf("a paste into the search shows %q", got)
	}
}
