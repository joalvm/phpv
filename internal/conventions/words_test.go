package conventions

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/pelletier/go-toml/v2"
)

// keptWords is a word of how phpv keeps the settings, which a user never
// reads: the user has settings, for every version or for one PHP, not layers
// that a version inherits from a base.
var keptWords = regexp.MustCompile(`(?i)\b(layers?|inherit|inherits|inherited|base|capas?|hereda|heredan|heredado)\b`)

// wordsNotYetGone reports whether the catalog named name may still say those
// words. The full screen is the one exception: its tabs of extensions and
// settings draw a column for each layer, and its texts change when those tabs
// are drawn again.
func wordsNotYetGone(name string) bool {
	return name == "screen.toml"
}

// keptWordTexts returns each text of the catalogs under root, one folder per
// language, that says one of those words, as "es/app.toml: key says word".
func keptWordTexts(root string) ([]string, error) {
	catalogs, err := filepath.Glob(filepath.Join(root, "*", "*.toml"))
	if err != nil {
		return nil, err
	}

	var found []string

	for _, catalog := range catalogs {
		if wordsNotYetGone(filepath.Base(catalog)) {
			continue
		}

		content, err := os.ReadFile(catalog)
		if err != nil {
			return nil, err
		}

		var texts map[string]string
		if err := toml.Unmarshal(content, &texts); err != nil {
			return nil, fmt.Errorf("read the catalog %s: %w", catalog, err)
		}

		name := filepath.Base(filepath.Dir(catalog)) + "/" + filepath.Base(catalog)

		for _, key := range slices.Sorted(maps.Keys(texts)) {
			if word := keptWords.FindString(texts[key]); word != "" {
				found = append(found, fmt.Sprintf("%s: %s says %q", name, key, word))
			}
		}
	}

	return found, nil
}

func TestKeptWords_ReportsThemInEveryCatalogInCapitalsAndNextToASign(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	for name, content := range map[string]string{
		"en/brandnew.toml": "a = \"The LAYER, of 8.5.\"\nb = \"It (inherits) it\"\nc = \"A database of players\"\n",
		"es/brandnew.toml": "a = \"Sin CAPAS.\"\nb = \"¿Hereda?\"\nc = \"Es capaz\"\n",
		"es/screen.toml":   "a = \"La capa\"\n",
	} {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
			t.Fatal(err)
		}

		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	got, err := keptWordTexts(root)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		`en/brandnew.toml: a says "LAYER"`,
		`en/brandnew.toml: b says "inherits"`,
		`es/brandnew.toml: a says "CAPAS"`,
		`es/brandnew.toml: b says "Hereda"`,
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("keptWordTexts() (-want +got):\n%s", diff)
	}
}

func TestTexts_SpeakOfYourSettings(t *testing.T) {
	t.Parallel()

	found, err := keptWordTexts(filepath.Join("..", "i18n", "locales"))
	if err != nil {
		t.Fatal(err)
	}

	for _, text := range found {
		t.Errorf("%s: say your settings, for every version or for one PHP", text)
	}
}
