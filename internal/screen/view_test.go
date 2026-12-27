package screen

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/window"
)

func TestView_EachTabHasTheFrame(t *testing.T) {
	t.Parallel()

	for _, tab := range []Tab{Versions, Extensions, Settings, Composer, Diagnosis} {
		t.Run(tab.key(), func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, i18n.English)
			f.openOn = tab

			consoletest.Golden(t, onWindows(f.opened(t, 80, 24).View().Content))
		})
	}
}

func TestView_TheFrameInSpanishAndWithColor(t *testing.T) {
	t.Parallel()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
		t.Helper()

		f := newFixture(t, look.Lang)
		f.options.Color = look.Color

		return f.opened(t, 80, 24).View().Content
	})
}

func TestView_TheListOfKeysTakesTheBodyAndTheFooterKeepsTwoKeys(t *testing.T) {
	t.Parallel()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
		t.Helper()

		f := newFixture(t, look.Lang)
		f.options.Color = look.Color

		return pressed(t, f.opened(t, 80, 24), "?").View().Content
	})
}

func TestView_AnErrorShowsItsMessageAndItsHintOfTwoLines(t *testing.T) {
	t.Parallel()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
		t.Helper()

		f := newFixture(t, look.Lang)
		f.options.Color = look.Color
		f.options.Errors = phpini.ErrorTable()

		failed := &console.HintedError{
			Err:  &phpini.RenameError{Versions: []string{"8.5"}, Err: errors.New("busy")},
			Hint: console.Text{Key: "screen.hint_not_renamed"},
		}

		return updated(f.opened(t, 80, 24), window.NoticeMsg{Kind: window.Problem, Err: failed}).View().Content
	})
}

func TestView_AQuestionIsOneLineWithItsTwoAnswers(t *testing.T) {
	t.Parallel()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
		t.Helper()

		f := newFixture(t, look.Lang)
		f.options.Color = look.Color

		return pressed(t, f.opened(t, 80, 24), turnsOnGD("q")...).View().Content
	})
}

func TestView_FitsEverySizeWithTheFooterAtTheLastRow(t *testing.T) {
	t.Parallel()

	for _, size := range []struct{ width, height int }{{40, 10}, {80, 24}, {200, 60}} {
		t.Run(fmt.Sprintf("%dx%d", size.width, size.height), func(t *testing.T) {
			t.Parallel()

			f := newFixture(t, i18n.English)

			for _, opened := range []Model{
				f.opened(t, size.width, size.height),
				pressed(t, f.opened(t, size.width, size.height), turnsOnGD("q")...),
				pressed(t, f.opened(t, size.width, size.height), "?"),
			} {
				assertFits(t, opened, size.width, size.height)
			}
		})
	}
}

func TestView_TheListOfKeysNamesEveryKeyOfExtensionsAndSettingsAtAnyWidth(t *testing.T) {
	t.Parallel()

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		for _, tab := range []Tab{Extensions, Settings} {
			for _, width := range []int{50, 80, 160} {
				t.Run(fmt.Sprintf("%s_tab_%d_%d_columns", lang, tab, width), func(t *testing.T) {
					t.Parallel()

					f := newFixture(t, lang)
					f.openOn = tab
					m := pressed(t, f.opened(t, width, 60), "?")

					assertFits(t, m, width, 60)
					assertListsTheKeys(t, m, f.options.Translator)
				})
			}
		}
	}
}

// assertListsTheKeys checks that m says what every key of Extensions and
// Settings does, wherever its lines wrap.
func assertListsTheKeys(t *testing.T, m Model, texts *i18n.Translator) {
	t.Helper()

	listed := strings.Join(strings.Fields(strings.Join(shown(m), " ")), " ")

	for _, name := range []string{"rows", "pages", "ends", "columns", "space", "enter", "delete", "search", "apply", "esc"} {
		if want := texts.Text("screen.key_" + name); !strings.Contains(listed, want) {
			t.Errorf("the list of keys lacks %q:\n%s", want, strings.Join(shown(m), "\n"))
		}
	}
}

// assertFits checks that the screen draws a row for each row of the terminal,
// leaves the last column of each free, and ends with its footer.
func assertFits(t *testing.T, m Model, width, height int) {
	t.Helper()

	lines := strings.Split(m.View().Content, "\n")
	if len(lines) != height {
		t.Fatalf("the screen has %d rows in a terminal of %d, want one for each", len(lines), height)
	}

	for _, line := range lines {
		if got := console.Width(line); got >= width {
			t.Errorf("the line %q takes %d columns of %d: the last one stays free", line, got, width)
		}
	}

	if foot := lines[len(lines)-1]; !strings.Contains(foot, "q ") {
		t.Errorf("the last row of the screen is %q, want the footer", foot)
	}
}

func TestView_ANarrowTerminalNamesOnlyTheOpenTab(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	lines := shown(f.opened(t, 40, 10))
	if want := "  1   2 Extensions   3   4   5"; lines[2] != want {
		t.Errorf("the tabs of a terminal of 40 columns = %q, want %q", lines[2], want)
	}

	if want := "      ════════════"; lines[3] != want {
		t.Errorf("the mark of the open tab = %q, want %q", lines[3], want)
	}
}

func TestView_ACutLineEndsWithAnEllipsis(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)
	f.openOn = Versions

	lines := shown(f.opened(t, 12, 10))
	if got := lines[2]; !strings.HasSuffix(got, "…") || console.Width(got) > 11 {
		t.Errorf("the tabs in 12 columns = %q, want a line of 11 columns at most that ends with an ellipsis", got)
	}
}

func TestResize_ARedrawKeepsTheQuestionOnTheScreen(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)

	m := pressed(t, f.opened(t, 80, 24), turnsOnGD("q")...)

	for _, size := range []struct{ width, height int }{{40, 10}, {200, 60}, {80, 24}} {
		m = resized(m, size.width, size.height)

		content := m.View().Content

		lines := strings.Split(content, "\n")
		if len(lines) != size.height {
			t.Errorf("after a resize to %dx%d the screen has %d rows", size.width, size.height, len(lines))
		}

		flat := strings.Join(strings.Fields(content), " ")
		if !strings.Contains(flat, "Quit and drop 1 change that is not saved?") || !strings.Contains(flat, "y yes n no") {
			t.Errorf("after a resize to %dx%d the question is gone:\n%s", size.width, size.height, content)
		}
	}
}
