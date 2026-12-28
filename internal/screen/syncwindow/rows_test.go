package syncwindow

import (
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/project"
)

func TestModel_ListsEveryExtensionOfAProjectThatAsksForNone(t *testing.T) {
	t.Parallel()

	got := shown(open(t, machine{dlls: []string{"bz2"}, manifest: `{"name": "acme/app"}`}, plain()))

	if !strings.Contains(got, "bcmath") || strings.Contains(got, "The others") ||
		strings.Contains(got, "Asked for by the project") {
		t.Errorf("a project without extensions shows no one list without sections:\n%s", got)
	}
}

func TestModel_ProposesNothingThatThePHPHasAlready(t *testing.T) {
	t.Parallel()

	tests := map[string]machine{
		"all built in": {builtIn: []string{"bcmath"}, manifest: `{"name": "acme/app", "require": {"ext-bcmath": "*"}}`},
		"all active": {
			dlls: []string{"gd"}, on: []string{"gd"}, manifest: `{"name": "acme/app", "require": {"ext-gd": "*"}}`,
		},
	}
	for name, m := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			got := open(t, m, plain())

			if got.config.Pending() != 0 {
				t.Errorf("changes that wait = %d, want none:\n%s", got.config.Pending(), shown(got))
			}
		})
	}
}

func TestModel_ReadsTheNamesOfAProjectAsTheOnesOfTheDLLs(t *testing.T) {
	t.Parallel()

	m := machine{manifest: `{"name": "acme/app", "require": {"ext-Zend-OPcache": "*", "ext-REDIS": "*"}}`}

	got := shown(open(t, m, plain()))

	for _, name := range []string{"opcache", "redis"} {
		if !strings.Contains(got, name) {
			t.Errorf("the window has no row %s:\n%s", name, got)
		}
	}
}

func TestAsked_MarksWhatTheSettingsTurnOnAlready(t *testing.T) {
	t.Parallel()

	texts, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	report := project.Report{
		PHP: project.PHP{Minor: "8.5"},
		Extensions: []project.Extension{
			{Name: "gd", State: project.Pending, Layer: phpini.ExtensionOn, RequiredBy: []string{"composer.json"}},
		},
	}

	got := asked(texts, report)[0]

	want := console.Cell{Text: "turns on", Tone: console.ToneGood}
	if got.Word.Text != want.Text || got.Word.Tone != want.Tone || got.Mark.Text != "■" || !got.Propose {
		t.Errorf("asked() of an extension that a late php.ini does not load = %+v, want %+v and its mark", got, want)
	}
}
