package matrix

import (
	"slices"
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
)

func TestKeyMap_EveryKeyHasItsTextInEveryLanguage(t *testing.T) {
	t.Parallel()

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		texts := translator(t, lang)
		seen := []string{}

		for _, binding := range newKeyMap().list() {
			help := binding.Help()

			if help.Key == "" || len(binding.Keys()) == 0 {
				t.Errorf("a key of the list has the label %q and the keys %v, want both", help.Key, binding.Keys())
			}

			text := texts.Text(help.Desc)
			if text == help.Desc {
				t.Errorf("%s has no text %q", lang, help.Desc)
			}

			if slices.Contains(seen, help.Desc) {
				t.Errorf("the list names the text %q twice", help.Desc)
			}

			seen = append(seen, help.Desc)
		}
	}
}

func TestKeyMap_ListsTheKeysOfTheSpec(t *testing.T) {
	t.Parallel()

	var labels []string
	for _, binding := range newKeyMap().list() {
		labels = append(labels, binding.Help().Key)
	}

	want := []string{"↑ ↓", "pgup pgdown", "home end", "← →", "space", "enter", "delete", "/", "ctrl+s", "esc"}
	if !slices.Equal(labels, want) {
		t.Errorf("the keys of the list = %q, want %q", labels, want)
	}
}

func TestModel_MovesIsTrueForTheKeysThatOnlyMoveTheCursor(t *testing.T) {
	t.Parallel()

	m := New(t.Context(), Options{})

	for name, want := range map[string]bool{
		"up": true, "down": true, "pgup": true, "pgdown": true, "home": true, "end": true, "left": true, "right": true,
		"space": false, "enter": false, "delete": false, "/": false, "ctrl+s": false, "esc": false, "x": false,
	} {
		if got := m.Moves(press(name)); got != want {
			t.Errorf("Moves(%s) = %v, want %v", name, got, want)
		}
	}
}
