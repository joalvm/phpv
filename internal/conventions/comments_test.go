package conventions

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// commentLines returns the lines of a translation file that are comments.
func commentLines(text string) []string {
	var lines []string

	for line := range strings.Lines(text) {
		if strings.HasPrefix(line, "#") {
			lines = append(lines, strings.TrimSpace(line))
		}
	}

	return lines
}

// TestTranslations_HaveTheCommentsOfEnglish holds the comments of a
// translation to the ones of the English file, word for word: they tell a
// translator what each text is, and everything in the repository but the
// texts is in English.
func TestTranslations_HaveTheCommentsOfEnglish(t *testing.T) {
	t.Parallel()

	locales := filepath.Join("..", "i18n", "locales")

	files, err := filepath.Glob(filepath.Join(locales, "*", "*.toml"))
	if err != nil || len(files) == 0 {
		t.Fatalf("list the translation files under %s: %v, found %d", locales, err, len(files))
	}

	for _, file := range files {
		translation, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}

		english, err := os.ReadFile(filepath.Join(locales, "en", filepath.Base(file)))
		if err != nil {
			t.Fatal(err)
		}

		if diff := cmp.Diff(commentLines(string(english)), commentLines(string(translation))); diff != "" {
			t.Errorf("the comments of %s differ from the ones of English (-en +it):\n%s", filepath.ToSlash(file), diff)
		}
	}
}
