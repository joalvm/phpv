package config

import (
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/config/configtest"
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
