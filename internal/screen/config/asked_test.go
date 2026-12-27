package config

import (
	"os"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
	"github.com/joalvm/phpv/internal/screen/config/configtest"
	"github.com/joalvm/phpv/internal/screen/window"
)

// projectTabs returns the tabs of a project of PHP 8.5 that asks for asked,
// after their read, in English without color.
func projectTabs(t *testing.T, asked ...Asked) Model {
	t.Helper()

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	m := New(t.Context(), Options{Translator: translator, Project: &Project{Minor: "8.5", Asked: asked}})

	return read(t, m.Resize(79, 30), configtest.Extensions(), phpini.SettingList{Versions: configtest.Versions()})
}

func TestModel_ListsFirstWhatAProjectAsksFor(t *testing.T) {
	t.Parallel()

	m := projectTabs(t,
		Asked{Name: "bz2", By: "composer.json", Propose: true},
		Asked{Name: "redis", By: "acme/cache", Refusal: console.Text{Key: "project.needs_pecl", Args: []any{"redis"}}},
	)

	got := strings.Join(shown(m), "\n")

	for _, want := range []string{"Asked for by the project", "The others", "asked for by"} {
		if !strings.Contains(got, want) {
			t.Errorf("the tab of a project has no %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "Scope") {
		t.Errorf("the tab of a project has a line of the scope:\n%s", got)
	}

	rows := map[string]string{
		"bz2":   "■ bz2 turns on composer.json",
		"redis": "■ redis",
	}
	if row := rowOf(m, "bz2"); row != rows["bz2"] {
		t.Errorf("row of bz2 = %q, want %q", row, rows["bz2"])
	}

	if row := rowOf(m, "redis"); !strings.Contains(row, "missing acme/cache") {
		t.Errorf("row of redis = %q, want it missing", row)
	}

	if m.Pending() != 1 {
		t.Errorf("changes that wait = %d, want the one of bz2", m.Pending())
	}
}

func TestModel_KeepsTheProposalsAndTheVersionOfAProject(t *testing.T) {
	t.Parallel()

	m := projectTabs(t, Asked{Name: "bz2", By: "composer.json", Propose: true})

	// Unmark it, and then drop every change.
	dropped := press(m, "space", "esc")
	if dropped.Pending() != 1 {
		t.Errorf("after space and esc, changes that wait = %d, want the proposed one", dropped.Pending())
	}

	if got := press(m, "left"); got.scope != "8.5" {
		t.Errorf("after ← the scope is %q, want 8.5", got.scope)
	}

	if strings.Contains(hints(m), "scope") {
		t.Errorf("footer of a project = %q, want no key of the scope", hints(m))
	}
}

// projectOver returns the tabs of a project of PHP 8.5 that proposes gd, over
// a service whose php.ini of 8.5 someone edited by hand, after their read, and
// the path of that php.ini.
func projectOver(t *testing.T, force bool) (Model, string) {
	t.Helper()

	h, service := phpinitest.NewService(t)
	if _, err := service.ApplyChanges(t.Context(), nil, phpini.ApplyOptions{}); err != nil {
		t.Fatalf("write the php.ini files: %v", err)
	}

	path := iniOf(t, h, "8.5")
	if err := os.WriteFile(path, []byte(textAt(t, path)+"; by hand\n"), 0o600); err != nil {
		t.Fatalf("edit %s: %v", path, err)
	}

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	project := &Project{Minor: "8.5", Asked: []Asked{{Name: "gd", By: "composer.json", Propose: true}}}
	m := New(t.Context(), Options{Service: service, Translator: translator, Project: project, Force: force}).Resize(100, 40)
	m, _ = m.Update(m.load()())

	return m, path
}

func TestModel_SavesForAProjectAndSaysNothingOfASuccess(t *testing.T) {
	t.Parallel()

	m, path := projectOver(t, true)

	m, told := play(t, m, "ctrl+s")

	if len(told.notices) != 0 || !told.changed || m.Pending() != 0 || m.Busy() {
		t.Errorf("ctrl+s: notices %v, changed %t, pending %d and busy %t, want a silent save", told.notices, told.changed, m.Pending(), m.Busy())
	}

	if ini := textAt(t, path); !strings.Contains(ini, "\nextension=php_gd.dll") {
		t.Errorf("the php.ini of 8.5 does not load gd:\n%s", ini)
	}
}

func TestModel_WithoutForceAHandEditStopsTheSaveOfAProject(t *testing.T) {
	t.Parallel()

	m, _ := projectOver(t, false)

	m, told := play(t, m, "ctrl+s")

	if len(told.notices) != 1 || told.notices[0].Kind != window.Problem || m.Pending() != 1 {
		t.Errorf("ctrl+s: notices %v and pending %d, want the error of the hand edit and the change", told.notices, m.Pending())
	}
}

func TestModel_AsksWhatTheProjectAsksNow(t *testing.T) {
	t.Parallel()

	m := projectTabs(t, Asked{Name: "bz2", By: "composer.json", Propose: true})
	m = press(m, "space")

	m = m.Asks(Project{Minor: "8.5", Asked: []Asked{{Name: "bz2", By: "acme/cache"}}})

	if row := rowOf(m, "bz2"); !strings.Contains(row, "acme/cache") || m.Pending() != 0 || m.Changed() {
		t.Errorf("row of bz2 = %q, pending %d and changed %t, want the new asker and nothing waiting", row, m.Pending(), m.Changed())
	}
}
