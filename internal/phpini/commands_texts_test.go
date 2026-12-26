package phpini

import (
	"path/filepath"
	"regexp"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

// TestTexts_SpeakOfYourSettings holds every text that this package prints to
// the words of the glossary: the user has settings, not layers that a version
// inherits from a base.
func TestTexts_SpeakOfYourSettings(t *testing.T) {
	t.Parallel()

	internal := regexp.MustCompile(`(?i)\b(layers?|inherit|inherits|inherited|base|capas?|hereda|heredan|heredado)\b`)

	for _, lang := range []string{"en", "es"} {
		var texts map[string]string
		if err := toml.Unmarshal(readFile(t, filepath.Join("..", "i18n", "locales", lang, "phpini.toml")), &texts); err != nil {
			t.Fatal(err)
		}

		for key, text := range texts {
			if word := internal.FindString(text); word != "" {
				t.Errorf("the %s text %s says %q: %s", lang, key, word, text)
			}
		}
	}
}
