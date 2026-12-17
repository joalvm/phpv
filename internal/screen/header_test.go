package screen

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
)

func TestHeader_NamesTheProjectAndTheActivePHP(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		lang   i18n.Lang
		prefix string
		suffix string
	}{
		{"english", i18n.English, "  PHPV  acme/shop-api", "active PHP 8.5.13"},
		{"spanish", "es", "  PHPV  acme/shop-api", "PHP activo 8.5.13"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := shown(newFixture(t, test.lang).opened(t, 80, 24))[0]
			if !strings.HasPrefix(got, test.prefix) || !strings.HasSuffix(got, test.suffix) || console.Width(got) != 79 {
				t.Errorf("the header = %q, want it to start with %q, end with %q at column 79", got, test.prefix, test.suffix)
			}
		})
	}
}

func TestHeader_ALongNameIsCutWithAnEllipsisAndTheActivePHPStays(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)
	name := strings.Repeat("a", 30) + "/" + strings.Repeat("b", 29)

	got := shown(updated(f.opened(t, 80, 24), headerMsg{project: name, active: activePatch, read: true}))[0]
	if !strings.Contains(got, "…") || !strings.HasSuffix(got, "active PHP 8.5.13") || console.Width(got) != 79 {
		t.Errorf("the header of a name of 60 characters = %q, want the name cut with an ellipsis and the active PHP at column 79", got)
	}
}

func TestHeader_NothingThatATerminalWouldTakeForACommandReachesTheOutput(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"\x1b[31mevil\x1b[0m/shop", "evil\x1b]0;title\x07/shop", "evil\x07\r/shop"} {
		t.Run(strconv.Quote(name), func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, i18n.English)
			f.options.Dir = projectFolder(t, `{"name": `+strconv.Quote(name)+`}`)

			if got := f.opened(t, 80, 24).View().Content; strings.ContainsAny(got, "\x1b\x07\r") {
				t.Errorf("the screen of a project file with the name %q wrote a control character:\n%q", name, got)
			}
		})
	}
}

func TestHeader_AFolderWithNoProjectHasOnlyTheActivePHP(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)
	f.options.Dir = t.TempDir()

	got := shown(f.opened(t, 80, 24))[0]
	if want := []string{"PHPV", "active", "PHP", "8.5.13"}; !slices.Equal(strings.Fields(got), want) {
		t.Errorf("the header of a folder with no project = %q, want only %q", got, want)
	}
}

func TestHeader_NoActiveVersionSaysSo(t *testing.T) {
	t.Parallel()

	tests := []struct {
		lang i18n.Lang
		want string
	}{
		{i18n.English, "no active PHP"},
		{"es", "ningún PHP activo"},
	}

	for _, test := range tests {
		t.Run(string(test.lang), func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, test.lang)
			f.options.Versions = newVersions(t, phpinitest.NewHome(t))

			if got := shown(f.opened(t, 80, 24))[0]; !strings.HasSuffix(got, test.want) {
				t.Errorf("the header with no active version = %q, want it to end with %q", got, test.want)
			}
		})
	}
}
