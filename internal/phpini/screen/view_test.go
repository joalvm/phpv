package screen

import (
	"context"
	"strings"
	"testing"
	"unicode/utf8"

	tea "charm.land/bubbletea/v2"

	"github.com/joalvm/phpv/internal/i18n"
)

func TestView_ShowsTheSpinnerWhileItReads(t *testing.T) {
	t.Parallel()

	for _, test := range []struct {
		lang i18n.Lang
		want string
	}{
		{i18n.English, "Reading the layers and the PHP of each version"},
		{"es", "Leyendo las capas y el PHP de cada versión"},
	} {
		t.Run(string(test.lang), func(t *testing.T) {
			t.Parallel()

			m := newModel(context.Background(), Options{Translator: translator(t, test.lang)})

			view := m.View()
			if !strings.Contains(view.Content, test.want) || !strings.Contains(view.Content, m.spinner.View()) {
				t.Errorf("the frame while it reads lacks the spinner and %q:\n%s", test.want, view.Content)
			}

			if !view.AltScreen {
				t.Error("the view takes the alternate screen = false, want true")
			}
		})
	}
}

func TestView_WithNoVersionHasTheGlobalColumnAlone(t *testing.T) {
	t.Parallel()

	got := loadedModel(t, i18n.English, nil, "").View().Content

	for _, want := range []string{"no active version", "[Extensions]"} {
		if !strings.Contains(got, want) {
			t.Errorf("the frame with no version installed lacks %q:\n%s", want, got)
		}
	}

	if columns := strings.Fields(head(got)); len(columns) != 2 || columns[0] != "extension" || columns[1] != "global" {
		t.Errorf("the head with no version installed is %q, want the extension and global columns", columns)
	}

	if strings.Contains(got, "8.") {
		t.Errorf("the frame with no version installed names a version:\n%s", got)
	}
}

func TestView_FitsTheTerminal(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		lang          i18n.Lang
		width, height int
	}{
		{"english_at_80", i18n.English, 80, 10},
		{"spanish_wraps_its_footer_at_40", "es", 40, 12},
		{"narrow_at_24", i18n.English, 24, 12},
		{"a_short_terminal", i18n.English, 80, 5},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			next, _ := loadedModel(t, test.lang, []string{"8.4", "8.5"}, "8.5").Update(tea.WindowSizeMsg{Width: test.width, Height: test.height})
			lines := strings.Split(asModel(t, next).View().Content, "\n")

			if len(lines) != test.height {
				t.Errorf("the frame at %dx%d has %d lines, want %d", test.width, test.height, len(lines), test.height)
			}

			for _, line := range lines {
				if utf8.RuneCountInString(line) > test.width {
					t.Errorf("the line %q of the frame at %dx%d is wider than the terminal", line, test.width, test.height)
				}
			}
		})
	}
}

func TestView_ClipsTheHelpToTheHeight(t *testing.T) {
	t.Parallel()

	next, _ := loadedModel(t, i18n.English, []string{"8.5"}, "8.5").Update(tea.WindowSizeMsg{Width: 80, Height: 8})
	got, _ := play(t, asModel(t, next), "?")

	if lines := strings.Split(got.View().Content, "\n"); len(lines) != 8 {
		t.Errorf("the help at a height of 8 has %d lines, want 8:\n%s", len(lines), got.View().Content)
	}
}

func TestView_WrapsALongKeyTextUnderItself(t *testing.T) {
	t.Parallel()

	next, _ := loadedModel(t, i18n.English, []string{"8.5"}, "8.5").Update(tea.WindowSizeMsg{Width: 50, Height: 40})
	got, _ := play(t, asModel(t, next), "?")
	frame := got.View().Content

	for _, line := range strings.Split(frame, "\n") {
		if utf8.RuneCountInString(line) > 50 {
			t.Errorf("the line %q of the list of keys is wider than the terminal", line)
		}
	}

	if !strings.Contains(frame, "every pending change") {
		t.Errorf("the list of keys at 50 columns lost the end of the text of esc:\n%s", frame)
	}
}
