package config

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
	"github.com/joalvm/phpv/internal/screen/config/configtest"
	"github.com/joalvm/phpv/internal/screen/window"
)

// sent is what the tabs told the screen while a test settled their commands.
type sent struct {
	notices []window.NoticeMsg
	changed bool
}

// settle runs cmd, and the commands that its messages ask for, as the screen
// would, and returns the tabs once none is left, with what they told the
// screen. It leaves the ticks of the spinner out: they only turn it.
func settle(t *testing.T, m Model, cmd tea.Cmd, told *sent) Model {
	t.Helper()

	if cmd == nil {
		return m
	}

	switch msg := cmd().(type) {
	case tea.BatchMsg:
		for _, one := range msg {
			m = settle(t, m, one, told)
		}
	case window.NoticeMsg:
		told.notices = append(told.notices, msg)
	case ChangedMsg:
		told.changed = true
	case SaveMsg:
		return settle(t, m, func() tea.Msg { return msg.Run(t.Context()) }, told)
	case spinner.TickMsg, nil:
	default:
		next, again := m.Update(msg)

		return settle(t, next, again, told)
	}

	return m
}

// play presses the keys called names on m, as press does, and settles what
// each asks for.
func play(t *testing.T, m Model, names ...string) (Model, sent) {
	t.Helper()

	var told sent

	for _, name := range names {
		pressed := []string{name}
		if keyOf(name).Code == []rune(name)[0] {
			pressed = strings.Split(name, "")
		}

		for _, one := range pressed {
			next, cmd := m.Update(keyOf(one))
			m = settle(t, next, cmd, &told)
		}
	}

	return m, told
}

// readBy returns the tabs in lang over service, after their first read.
func readBy(t *testing.T, service *phpini.Service, lang i18n.Lang) Model {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatalf("i18n.New(%q) error = %v", lang, err)
	}

	m := New(t.Context(), Options{Service: service, Translator: translator}).Resize(100, 40)
	m, _ = m.Update(m.load()())

	if m.Err() != nil {
		t.Fatalf("the read of the layers: %v", m.Err())
	}

	return m
}

// saveFixture returns a phpv folder with the builds 8.4 and 8.5, each with its
// php.ini, and the tabs in English over it.
func saveFixture(t *testing.T) (home.Home, Model) {
	t.Helper()

	h, service := phpinitest.NewService(t)
	if _, err := service.ApplyChanges(t.Context(), nil, phpini.ApplyOptions{}); err != nil {
		t.Fatalf("write the php.ini files: %v", err)
	}

	return h, readBy(t, service, i18n.English)
}

// gdOn are the keys that turn gd on in the chosen scope.
func gdOn() []string {
	return []string{"/", "gd", "enter", "space"}
}

// textAt returns the content of the file at path.
func textAt(t *testing.T, path string) string {
	t.Helper()

	text, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	return string(text)
}

// iniOf returns the path of the php.ini of minor.
func iniOf(t *testing.T, h home.Home, minor string) string {
	t.Helper()

	return filepath.Join(phpinitest.VersionFolder(t, h, minor), "php.ini")
}

func TestChanges_AreOneOfEveryTouchedScopeInOrder(t *testing.T) {
	t.Parallel()

	m := read(t, newModel(t, i18n.English), configtest.Extensions(), configtest.Settings())
	m.pending = map[changeKey]change{
		{face: Extensions, scope: "8.5", name: "xdebug"}:      {on: false},
		{face: Settings, scope: "8.5", name: "pcov.enabled"}:  {value: new("1")},
		{face: Settings, scope: "8.5", name: "memory_limit"}:  {},
		{face: Settings, scope: "", name: "memory_limit"}:     {value: new("1G")},
		{face: Extensions, scope: "", name: "gd"}:             {on: true},
		{face: Extensions, scope: "8.4", name: "curl"}:        {on: true},
		{face: Extensions, scope: "8.5", name: "calendar_ex"}: {on: true},
	}

	want := []phpini.Change{
		{Edits: []phpini.Edit{phpini.TurnExtension{Name: "gd", On: true}, phpini.SetSetting{Directive: "memory_limit", Value: "1G"}}},
		{Version: "8.4", Edits: []phpini.Edit{phpini.TurnExtension{Name: "curl", On: true}}},
		{Version: "8.5", Edits: []phpini.Edit{
			phpini.TurnExtension{Name: "calendar_ex", On: true}, phpini.TurnExtension{Name: "xdebug"},
			phpini.RemoveSetting{Directive: "memory_limit"}, phpini.SetSetting{Directive: "pcov.enabled", Value: "1"},
		}},
	}

	if diff := cmp.Diff(want, m.changes()); diff != "" {
		t.Errorf("changes() (-want +got):\n%s", diff)
	}
}

func TestSave_WritesBothTabsAndScopesAndReadsThemAgain(t *testing.T) {
	t.Parallel()

	h, m := saveFixture(t)
	m, _ = play(t, m, gdOn()...)
	m, _ = play(t, m, "right", "space")
	m, _ = play(t, m.Show(Settings), "left", "/", "memory_limit", "enter", "enter", "backspace", "backspace", "backspace", "backspace", "1G", "enter")

	if got := m.Pending(); got != 3 {
		t.Fatalf("pending = %d before the save, want 3", got)
	}

	m, told := play(t, m, "ctrl+s")

	if got := said(t, i18n.English, told.notices); got != "DONE Applied. php.ini regenerated: 8.4, 8.5" || !told.changed {
		t.Errorf("notice = %q and changed = %t, want both versions regenerated", got, told.changed)
	}

	if m.Pending() != 0 || m.Busy() {
		t.Errorf("after the save %d changes are pending and busy = %t", m.Pending(), m.Busy())
	}

	// gd went on in every version, and then off again in 8.4.
	ini84, ini85 := textAt(t, iniOf(t, h, "8.4")), textAt(t, iniOf(t, h, "8.5"))
	got := []bool{strings.Contains(ini84, "\nextension=php_gd.dll"), strings.Contains(ini85, "\nextension=php_gd.dll"), strings.Contains(ini84, "1G")}

	if diff := cmp.Diff([]bool{false, true, true}, got); diff != "" {
		t.Errorf("gd in 8.4 and in 8.5, and 1G in 8.4 (-want +got):\n%s\n%s\n%s", diff, ini84, ini85)
	}

	if row := rowOf(press(m.Show(Settings), "esc"), "memory_limit"); !strings.Contains(row, "1G") || strings.Contains(row, "not saved") {
		t.Errorf("the row of memory_limit after the save = %q", row)
	}
}

func TestSave_UntilItEndsOnlyTheKeysThatMoveDoAnything(t *testing.T) {
	t.Parallel()

	_, m := saveFixture(t)
	m, _ = play(t, m, gdOn()...)

	busy, cmd := m.Update(keyOf("ctrl+s"))
	if cmd == nil || !busy.Busy() || len(busy.Hints()) != 0 {
		t.Fatalf("ctrl+s: a command = %t, busy = %t and hints %v", cmd != nil, busy.Busy(), busy.Hints())
	}

	if lines := strings.Join(shown(busy), "\n"); !strings.Contains(lines, "Applying") {
		t.Errorf("a save that runs shows no spinner:\n%s", lines)
	}

	after := press(busy, "space", "delete", "esc", "/")
	after, _ = after.Update(tea.PasteMsg{Content: "x"})

	if _, again := after.Update(keyOf("ctrl+s")); again != nil || after.Pending() != 1 || after.Typing() {
		t.Errorf("while it saves: a second save = %t, pending = %d, typing = %t", again != nil, after.Pending(), after.Typing())
	}

	if moved := press(after, "right"); moved.scope != "8.4" {
		t.Errorf("→ while it saves leaves the scope %q, want 8.4", moved.scope)
	}
}

func TestSave_InTheEditorOfAValueCtrlSBelongsToIt(t *testing.T) {
	t.Parallel()

	_, m := saveFixture(t)
	m, told := play(t, m.Show(Settings), "/", "memory_limit", "enter", "enter", "ctrl+s")

	if len(told.notices) != 0 || m.Busy() || !m.Editing() {
		t.Errorf("ctrl+s in the editor: notices %v, busy = %t, editing = %t", told.notices, m.Busy(), m.Editing())
	}
}

func TestSave_WithNothingPendingBringsUpToDateOrSaysThatNothingWasNeeded(t *testing.T) {
	t.Parallel()

	_, service := phpinitest.NewService(t)
	m := readBy(t, service, i18n.English)

	m, told := play(t, m, "ctrl+s")
	if got := said(t, i18n.English, told.notices); got != "DONE Applied. php.ini regenerated: 8.4, 8.5" || !told.changed {
		t.Errorf("with no php.ini yet the notice = %q and changed = %t", got, told.changed)
	}

	_, told = play(t, m, "ctrl+s")
	if got := said(t, i18n.English, told.notices); !strings.HasPrefix(got, "DONE Nothing regenerated") || told.changed {
		t.Errorf("with nothing behind the notice = %q and changed = %t", got, told.changed)
	}
}

func TestSave_AHandEditedPHPIniStopsItAndOverwriteKeepsACopy(t *testing.T) {
	t.Parallel()

	h, m := saveFixture(t)
	ini := iniOf(t, h, "8.5")

	if err := os.WriteFile(ini, []byte(textAt(t, ini)+"; mine\n"), 0o600); err != nil {
		t.Fatalf("edit %s: %v", ini, err)
	}

	left, told := play(t, m, "ctrl+s")
	if got := said(t, i18n.English, told.notices); !strings.Contains(got, "A php.ini edited by hand stays as it is") {
		t.Errorf("with nothing pending over a hand edit the notice = %q", got)
	}

	m, _ = play(t, left, gdOn()...)

	m, _ = play(t, m, "ctrl+s")
	if m.Pending() != 1 || !strings.Contains(textAt(t, ini), "; mine") {
		t.Fatalf("ctrl+s over a hand edit left %d changes pending, want 1 and the edit in place", m.Pending())
	}

	var over sent

	next, cmd := m.Overwrite()
	m = settle(t, next, cmd, &over)

	if m.Pending() != 0 || strings.Contains(textAt(t, ini), "; mine") || !strings.Contains(textAt(t, ini+".phpv-bak"), "; mine") {
		t.Errorf("Overwrite left %d changes pending, or no new php.ini with its copy", m.Pending())
	}

	want := filepath.Join("versions", "8.5", "php.ini.phpv-bak")
	if len(over.notices) == 0 || !slices.Contains(over.notices[len(over.notices)-1].Backups, want) {
		t.Errorf("the notices of Overwrite = %+v, want the backup %q", over.notices, want)
	}
}

func TestSave_AnotherPhpvHoldingTheLockStopsIt(t *testing.T) {
	t.Parallel()

	h, m := saveFixture(t)
	m, _ = play(t, m, gdOn()...)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatalf("take the lock: %v", err)
	}

	t.Cleanup(func() { _ = holder.Release() })

	m.opts.Service = phpini.New(home.New(h.Root(), home.Options{LockWait: 10 * time.Millisecond}))

	m, told := play(t, m, "ctrl+s")
	if got := said(t, i18n.English, told.notices); !strings.Contains(got, "Another phpv holds the lock") || m.Pending() != 1 || m.Busy() {
		t.Errorf("with the lock held: %d changes pending, busy = %t and the notice %q", m.Pending(), m.Busy(), got)
	}
}

func TestWarn_TellsOnceWhichPHPIniDoesNotHaveTheSettings(t *testing.T) {
	t.Parallel()

	_, service := phpinitest.NewService(t)

	m, cmd := readBy(t, service, i18n.English).Warn()

	var told sent

	m = settle(t, m, cmd, &told)

	want := "WARNING The php.ini files of PHP 8.4 and 8.5 do not have your settings yet. Press ctrl+s to bring them up to date."
	if got := said(t, i18n.English, told.notices); got != want || !told.notices[0].Read {
		t.Errorf("Warn() tells %q, Read = %t; want %q, a notice of a read", got, told.notices[0].Read, want)
	}

	if _, again := m.Warn(); again != nil {
		t.Error("Warn() tells the same read twice")
	}

	_, current := saveFixture(t)
	if _, told := current.Warn(); told != nil {
		t.Error("Warn() tells something with every php.ini up to date")
	}
}
