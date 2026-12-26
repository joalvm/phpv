package screen

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
)

func TestHeader_HasTheBadgeAndTheActivePHPAtEveryWidth(t *testing.T) {
	t.Parallel()

	for lang, active := range map[i18n.Lang]string{i18n.English: "active PHP 8.5.13", spanish: "PHP activo 8.5.13"} {
		for _, width := range []int{20, 50, 80, 160} {
			t.Run(fmt.Sprintf("%s_%d_columns", lang, width), func(t *testing.T) {
				t.Parallel()

				got := shown(newFixture(t, lang).opened(t, width, 24))[0]
				if !strings.HasPrefix(got, "  PHPV ") || console.Width(got) >= width {
					t.Fatalf("the header in %d columns = %q, want the badge of phpv first and the last column free", width, got)
				}

				switch {
				case width >= 50 && (!strings.HasSuffix(got, active) || console.Width(got) != console.LineWidth(width)):
					t.Errorf("the header in %d columns = %q, want %q at the right edge", width, got, active)
				case width < 50 && !strings.HasSuffix(got, "…"):
					t.Errorf("the header in %d columns = %q, want it cut with an ellipsis", width, got)
				}
			})
		}
	}
}

func TestHeader_NoActiveVersionSaysSo(t *testing.T) {
	t.Parallel()

	for lang, want := range map[i18n.Lang]string{i18n.English: "no active PHP", spanish: "ningún PHP activo"} {
		t.Run(string(lang), func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, lang)
			f.options.Versions = newVersions(t, phpinitest.NewHome(t))

			if got := shown(f.opened(t, 80, 24))[0]; !strings.HasSuffix(got, want) {
				t.Errorf("the header with no active version = %q, want it to end with %q", got, want)
			}
		})
	}
}

func TestHeader_ADamagedActiveVersionShowsItsMinorVersion(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, approvedScene())
	if err := os.Remove(filepath.Join(phpinitest.VersionFolder(t, m.home, "8.5"), "php.exe")); err != nil {
		t.Fatalf("remove the php.exe of 8.5: %v", err)
	}

	got := shown(m.opened(t, 80, 24))[0]
	if want := []string{"PHPV", "PHP", "activo", "8.5"}; !slices.Equal(strings.Fields(got), want) {
		t.Errorf("the header with a damaged active version = %q, want %q", got, want)
	}
}

// The screen reads no folder, so it shows the same in a project, in any other
// folder and in one that is gone, and nothing that the files of a project say.
// It changes the folder of the process, so it does not run in parallel.
func TestScreen_ShowsTheSameInAnyFolder(t *testing.T) {
	f := newFixture(t, i18n.English)

	hostile := "evil\x1b]0;title\x07/shop"
	folders := map[string]string{
		"a_project":         projectFolder(t, `{"name": `+strconv.Quote(hostile)+`, "require": {"ext-gd": "*"}}`),
		"a_folder_of_files": t.TempDir(),
		"a_folder_gone":     t.TempDir(),
	}

	screens := map[string][]string{}

	for name, folder := range folders {
		t.Run(name, func(t *testing.T) {
			t.Chdir(folder)

			if name == "a_folder_gone" {
				// Windows keeps a folder that is the current one of a process.
				_ = os.Remove(folder)
			}

			open := f.opened(t, 80, 24)
			for _, tab := range []string{"1", "2", "3", "4"} {
				screens[name] = append(screens[name], text(pressed(t, open, tab)))
			}
		})
	}

	for name, got := range screens {
		if !slices.Equal(got, screens["a_folder_of_files"]) {
			t.Errorf("the screen in %s differs from the one in a folder of files:\n%s", name, strings.Join(got, "\n"))
		}

		if all := strings.Join(got, "\n"); strings.Contains(all, "evil") {
			t.Errorf("the screen in %s shows a text of a project file:\n%s", name, all)
		}
	}
}
