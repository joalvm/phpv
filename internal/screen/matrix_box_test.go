package screen

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
)

// boxScene is the machine of the project of the approved screens, with the
// extensions that the box says each thing about: curl is on in the global layer,
// soap only in the layer of 8.5, gd is off in the layer of 8.4, pdo_pgsql has no
// DLL in 8.4, xdebug is on in 8.5 and has no DLL in 8.4, and pdo_mysql is asked by
// nobody.
func boxScene() scene {
	s := extensionsScene()
	s.onIn = map[string][]string{"8.5": {"soap", "xdebug"}}
	s.lacking = map[string][]string{"8.4": {"pdo_pgsql", "xdebug"}}

	return s
}

// boxSettings are the layers of the machine that the box says each thing about:
// post_max_size comes from the global layer, precision only from 8.4, which is
// not the version that applies, and max_input_vars only from 8.5, which is.
const boxSettings = `[settings]
memory_limit = "-1"
post_max_size = "64M"
`

// extensionsOpen returns the screen of m on the tab Extensions.
func extensionsOpen(t *testing.T, m machine, width, height int) Model {
	t.Helper()

	return m.opened(t, width, height)
}

// boxSettingsOpen returns the screen of m on the tab Settings, with the layers of
// boxSettings.
func boxSettingsOpen(t *testing.T, m machine, width, height int) Model {
	t.Helper()

	return settingsOpenWith(t, m, width, height, layers{global: boxSettings, versions: map[string]string{
		"8.4": "[settings]\nprecision = \"10\"\n",
		"8.5": "[settings]\nmax_input_vars = \"2000\"\n",
	}})
}

// opener returns the screen of m on one tab, in a terminal of width by height.
type opener func(t *testing.T, m machine, width, height int) Model

// matrixTab is a tab of the matrix as a test drives it: how it opens, the keys
// that leave one change waiting for ctrl+s, and how the screen says so in Spanish.
type matrixTab struct {
	name    string
	open    opener
	change  []string
	pending string
}

// matrixTabs returns the two tabs of the matrix.
func matrixTabs() []matrixTab {
	return []matrixTab{
		{name: "extensions", open: extensionsOpen, change: []string{"down", "down", "space"}, pending: "1 cambio sin guardar"},
		{name: "settings", open: boxSettingsOpen, change: []string{"enter", "1", "enter"}, pending: "1 cambio sin guardar"},
	}
}

// terminal is the size of the terminal that a test draws the screen in.
type terminal struct{ width, height int }

// boxLooksOf compares the tab that open returns on the scene of the box, in a
// terminal of the given size, after keys, with the golden file of each look, on
// the machine that with changes.
func boxLooksOf(t *testing.T, open opener, size terminal, keys []string, with ...func(*testing.T, *machine)) {
	t.Helper()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
		t.Helper()

		m := newMachine(t, look.Lang, boxScene())
		m.options.Color = look.Color

		for _, change := range with {
			change(t, &m)
		}

		return pressed(t, open(t, m, size.width, size.height), keys...).View().Content
	})
}

// down returns n presses of the key that moves the cursor one row down.
func down(n int) []string {
	return slices.Repeat([]string{"down"}, n)
}

func TestExtensions_TheBoxSaysWhoAsksForTheExtensionAndWhatEachVersionDoes(t *testing.T) {
	t.Parallel()

	// The rows are sorted by name: curl, fileinfo, gd, intl, mbstring, pdo_mysql,
	// pdo_pgsql, soap, xdebug and zip.
	tests := []struct {
		name string
		row  int
	}{
		{name: "on_in_the_global_layer", row: 0},
		{name: "off_in_one_version", row: 2},
		{name: "asked_by_nobody", row: 5},
		{name: "no_dll_in_one_version", row: 6},
		{name: "on_in_one_version", row: 7},
		{name: "on_in_one_version_and_no_dll_in_the_other", row: 8},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			boxLooksOf(t, extensionsOpen, terminal{width: 80, height: 24}, down(tt.row))
		})
	}
}

func TestSettings_TheBoxSaysWhereTheValueComesFrom(t *testing.T) {
	t.Parallel()

	// The rows follow the order of the files: memory_limit and post_max_size of the
	// global layer, then precision of 8.4 and max_input_vars of 8.5.
	tests := []struct {
		name string
		row  int
	}{
		{name: "what_the_directive_does", row: 0},
		{name: "from_the_global_layer", row: 1},
		{name: "from_a_version_that_does_not_apply", row: 2},
		{name: "from_the_version_that_applies", row: 3},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			boxLooksOf(t, boxSettingsOpen, terminal{width: 80, height: 24}, down(tt.row))
		})
	}
}

func TestMatrix_TheBoxLeavesWhenTheBodyHasNoRoomForIt(t *testing.T) {
	t.Parallel()

	for _, tab := range matrixTabs() {
		for _, height := range []int{16, 17} {
			t.Run(fmt.Sprintf("%s_80x%d", tab.name, height), func(t *testing.T) {
				t.Parallel()

				boxLooksOf(t, tab.open, terminal{width: 80, height: height}, tab.change)
			})
		}
	}
}

func TestMatrix_TheBoxIsThereFromTheHeightThatTheApprovedScreenTakes(t *testing.T) {
	t.Parallel()

	for _, tab := range matrixTabs() {
		for height, box := range map[int]bool{15: false, 16: false, 17: true, 18: true, 30: true} {
			m := newMachine(t, spanish, boxScene())
			got := pressed(t, tab.open(t, m, 80, height), tab.change...)

			assertFits(t, got, 80, height)

			if has := strings.Contains(got.View().Content, "┌"); has != box {
				t.Errorf("in %d rows the screen has a box = %v, want %v:\n%s", height, has, box, got.View().Content)
			}

			mustSay(t, got, tab.pending)

			if !strings.Contains(on(got), "›") {
				t.Errorf("in %d rows the cursor is out of sight:\n%s", height, got.View().Content)
			}
		}
	}
}

func TestMatrix_TheBoxFollowsTheTerminalAtEveryWidth(t *testing.T) {
	t.Parallel()

	for _, width := range []int{50, 80, 160} {
		t.Run(fmt.Sprintf("%d_columns", width), func(t *testing.T) {
			t.Parallel()

			boxLooksOf(t, extensionsOpen, terminal{width: width, height: 24}, nil)
		})

		for _, lang := range []i18n.Lang{spanish, i18n.English} {
			t.Run(fmt.Sprintf("%d_columns_%s_no_line_is_wider", width, lang), func(t *testing.T) {
				t.Parallel()

				for _, open := range []opener{extensionsOpen, boxSettingsOpen} {
					m := open(t, newMachine(t, lang, boxScene()), width, 24)

					for _, keys := range [][]string{nil, {"down"}, {"end"}, {"down", "space"}, {"/", "x", "enter"}, {"?"}, {"right", "right", "right"}} {
						assertFits(t, pressed(t, m, keys...), width, 24)
					}
				}
			})
		}
	}
}

// TestExtensions_TheBoxCutsNothingOfWhatItSays opens the box of an extension that
// four packages ask for and a version turns off, which no line of 80 columns holds
// in full: it names the packages that fit, and takes more lines where one is not
// enough.
func TestExtensions_TheBoxCutsNothingOfWhatItSays(t *testing.T) {
	t.Parallel()

	s := boxScene()
	s.lock = `{"packages": [
		{"name": "barryvdh/laravel-dompdf", "require": {"ext-gd": "*"}},
		{"name": "intervention/image", "require": {"ext-gd": "*"}},
		{"name": "mpdf/mpdf", "require": {"ext-gd": "*"}},
		{"name": "phpoffice/phpspreadsheet", "require": {"ext-gd": "*"}}]}`

	tests := []struct {
		width int
		want  []string
	}{
		{120, []string{"La piden phpoffice/phpspreadsheet, barryvdh/laravel-dompdf, intervention/image y más. PHP 8.4 la tiene apagada."}},
		{80, []string{"La piden phpoffice/phpspreadsheet y más. PHP 8.4 la tiene apagada."}},
		{50, []string{"La piden phpoffice/phpspreadsheet y más. PHP", "8.4 la tiene apagada."}},
	}

	for _, tt := range tests {
		t.Run(strconv.Itoa(tt.width), func(t *testing.T) {
			t.Parallel()

			got := extensionsOpen(t, newMachine(t, spanish, s), tt.width, 24)
			got = pressed(t, got, "down", "down")

			assertFits(t, got, tt.width, 24)

			var inside []string

			for _, line := range shown(got) {
				if text, boxed := strings.CutPrefix(line, " │ "); boxed {
					inside = append(inside, strings.TrimSpace(strings.TrimSuffix(text, "│")))
				}
			}

			if diff := cmp.Diff(tt.want, inside); diff != "" {
				t.Errorf("the box in %d columns (-want +got):\n%s", tt.width, diff)
			}
		})
	}
}

func TestExtensions_TheProjectItselfStartsTheSentenceOfWhoAsks(t *testing.T) {
	t.Parallel()

	for lang, want := range map[i18n.Lang]string{
		i18n.English: "Your composer.json and laravel/framework ask for it.",
		spanish:      "La piden tu composer.json y laravel/framework.",
	} {
		s := boxScene()
		s.manifest = `{"name": "acme/tienda-api", "require": {"ext-curl": "*", "laravel/framework": "^12.0"}}`
		s.lock = `{"packages": [{"name": "laravel/framework", "require": {"ext-curl": "*"}}]}`

		mustSay(t, extensionsOpen(t, newMachine(t, lang, s), 80, 24), want)
	}
}

func TestMatrix_FollowsTheTerminalWhileItIsOpen(t *testing.T) {
	t.Parallel()

	sizes := []struct{ width, height int }{{50, 24}, {160, 24}, {80, 16}, {80, 17}, {100, 40}}

	for _, to := range sizes {
		for _, tab := range matrixTabs() {
			t.Run(fmt.Sprintf("%s_to_%dx%d", tab.name, to.width, to.height), func(t *testing.T) {
				t.Parallel()

				opened := pressed(t, tab.open(t, newMachine(t, spanish, boxScene()), 100, 24), tab.change...)
				fresh := pressed(t, tab.open(t, newMachine(t, spanish, boxScene()), to.width, to.height), tab.change...)

				if got, want := resized(opened, to.width, to.height).View().Content, fresh.View().Content; got != want {
					t.Errorf("the screen resized to %dx%d differs from one opened there:\n%s\n--- opened there:\n%s", to.width, to.height, got, want)
				}
			})
		}
	}
}

// boxInside returns the line under the top line of the box in lines, which is
// the one that holds its text, or none when lines have no box.
func boxInside(lines []string) string {
	for i, line := range lines {
		if strings.Contains(line, "┌") && i+1 < len(lines) {
			return lines[i+1]
		}
	}

	return ""
}

func TestMatrix_AFilterThatKeepsNoRowLeavesTheBoxEmptyAndInItsPlace(t *testing.T) {
	t.Parallel()

	for _, open := range []opener{extensionsOpen, boxSettingsOpen} {
		m := open(t, newMachine(t, spanish, boxScene()), 80, 24)
		with := pressed(t, m, "/", "z", "z", "z", "enter")

		assertFits(t, with, 80, 24)

		if got, want := strings.Count(with.View().Content, "┌"), 1; got != want {
			t.Errorf("a filter with no row leaves %d boxes, want %d:\n%s", got, want, with.View().Content)
		}

		if inside := boxInside(shown(with)); strings.Trim(inside, " │") != "" {
			t.Errorf("a filter with no row leaves the box saying %q, want nothing:\n%s", inside, with.View().Content)
		}

		if got, want := len(shown(with)), len(shown(m)); got != want {
			t.Errorf("a filter with no row has %d rows, want the %d of the screen without it", got, want)
		}
	}
}

func TestExtensions_AFolderWithoutAProjectDoesNotSayWhoAsks(t *testing.T) {
	t.Parallel()

	for _, row := range []int{0, 5, 7, 8} {
		t.Run(fmt.Sprintf("row_%d", row), func(t *testing.T) {
			t.Parallel()

			boxLooksOf(t, extensionsOpen, terminal{width: 80, height: 24}, down(row), withNoProject)
		})
	}
}
