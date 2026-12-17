package matrix

import (
	"context"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
)

func TestBody_ShowsTheSpinnerWhileItReads(t *testing.T) {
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

			m := New(context.Background(), Options{Translator: translator(t, test.lang)})

			body := strings.Join(m.Body(), "\n")
			if !strings.Contains(body, test.want) || !strings.Contains(body, m.spinner.View()) {
				t.Errorf("the body while it reads lacks the spinner and %q:\n%s", test.want, body)
			}
		})
	}
}

func TestBody_WithNoVersionHasTheGlobalColumnAlone(t *testing.T) {
	t.Parallel()

	got := loadedModel(t, i18n.English, nil, "").View().Content

	if columns := strings.Fields(head(got)); len(columns) != 2 || columns[0] != "extension" || columns[1] != "all" {
		t.Errorf("the head with no version installed is %q, want the extension and all columns", columns)
	}

	if strings.Contains(got, "8.") {
		t.Errorf("the body with no version installed names a version:\n%s", got)
	}
}

func TestBody_NeverHasMoreLinesThanTheRoom(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name          string
		width, height int
	}{
		{"wide", 80, 10},
		{"a_short_room", 80, 3},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			lines := loadedModel(t, i18n.English, []string{"8.4", "8.5"}, "8.5").Resize(test.width, test.height).Body()

			if len(lines) > test.height {
				t.Errorf("the body in a room of %dx%d has %d lines, want at most %d", test.width, test.height, len(lines), test.height)
			}

		})
	}
}

func TestBody_TheTailTakesRoomFromTheRows(t *testing.T) {
	t.Parallel()

	m := loadedModel(t, i18n.English, []string{"8.5"}, "8.5").Resize(80, 4)
	rows := len(m.Body())

	if rows > 4 {
		t.Fatalf("the body of a room of 4 has %d lines, want at most 4", rows)
	}

	if got := len(withPending(m, 1).Body()); got > 4 {
		t.Errorf("the body of a room of 4 with a pending change has %d lines, want at most 4: the count takes the place of a row", got)
	}
}

func TestHints_TheFooterKeysFollowWhatTheMatrixTakes(t *testing.T) {
	t.Parallel()

	extensions := loadedModel(t, i18n.English, []string{"8.5"}, "8.5")
	settings := extensions.Show(Settings)

	tests := []struct {
		name  string
		model Model
		want  []Hint
	}{
		{"extensions", extensions, []Hint{{"space", "change"}, {"ctrl+s", "save"}, {"/", "search"}}},
		{"settings", settings, []Hint{{"enter", "edit"}, {"ctrl+s", "save"}, {"/", "search"}}},
		{"a_search_being_typed", play(t, extensions, "/"), []Hint{{"enter", "keep"}, {"esc", "clear"}}},
		{"an_edit_being_typed", play(t, onSettings(t), onMemoryLimit("enter")...), []Hint{{"enter", "keep"}, {"esc", "drop"}}},
		{"an_apply_running", func() Model { m := extensions; m.applying = true; return m }(), nil},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(test.want, test.model.Hints()); diff != "" {
				t.Errorf("the hints of the footer (-want +got):\n%s", diff)
			}
		})
	}
}

func TestHints_NameTheSpaceKeyInTheLanguageOfTheUser(t *testing.T) {
	t.Parallel()

	want := []Hint{{"espacio", "cambia"}, {"ctrl+s", "guarda"}, {"/", "busca"}}
	if diff := cmp.Diff(want, loadedModel(t, "es", []string{"8.5"}, "8.5").Hints()); diff != "" {
		t.Errorf("the Spanish hints of Extensions (-want +got):\n%s", diff)
	}
}

func TestKeys_ListEveryKeyOfTheMatrixInTheLanguageOfTheUser(t *testing.T) {
	t.Parallel()

	got := loadedModel(t, "es", []string{"8.5"}, "8.5").Keys()
	if len(got) != len(newKeyMap().list()) {
		t.Fatalf("the list holds %d keys, want %d", len(got), len(newKeyMap().list()))
	}

	for _, hint := range got {
		if hint.Key == "" || hint.Word == "" || strings.HasPrefix(hint.Word, "screen.") {
			t.Errorf("the key %+v has no label or no Spanish text", hint)
		}
	}

	if got[4] != (Hint{Key: "espacio", Word: "recorrer una extensión: activada, desactivada, heredar"}) {
		t.Errorf("the key of the space = %+v, want it named in Spanish", got[4])
	}
}
