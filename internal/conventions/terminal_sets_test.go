package conventions

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/pelletier/go-toml/v2"
)

// errNoSpanishColumn says that a table of the spec has no column with the
// words in Spanish.
var errNoSpanishColumn = errors.New("the table has no column in Spanish")

// word is how a badge or a state is called in English and in Spanish.
type word struct {
	en, es string
}

func (w word) String() string {
	return fmt.Sprintf("%s / %s", w.en, w.es)
}

// quoted finds what a cell of a table puts between backticks.
var quoted = regexp.MustCompile("`([^`]+)`")

// specWords returns the words of the first table of spec whose header
// starts with first, in English and in Spanish. A cell holds one word
// between backticks, or several, which pair with the ones of the Spanish
// cell by their order.
func specWords(spec, first string) ([]word, error) {
	rows, err := tableRows(spec, first)
	if err != nil {
		return nil, err
	}

	var words []word

	for _, cells := range rows {
		en, es := quoted.FindAllStringSubmatch(cells[0], -1), quoted.FindAllStringSubmatch(cells[1], -1)
		if len(en) != len(es) {
			return nil, fmt.Errorf("the row %q has %d words in English and %d in Spanish", "|"+strings.Join(cells, "|")+"|", len(en), len(es))
		}

		for i := range en {
			words = append(words, word{en: en[i][1], es: es[i][1]})
		}
	}

	return words, nil
}

// tableRows returns the cells of each row of the first table of spec whose
// header starts with first, without the header and the line under it. The
// second column of the table must be the Spanish one.
func tableRows(spec, first string) ([][]string, error) {
	table := tableLines(spec, first)
	if table == nil {
		return nil, fmt.Errorf("the spec has no table that starts with %q", first)
	}

	if header := tableCells(table[0]); len(header) < 2 || strings.TrimSpace(header[1]) != "In Spanish" {
		return nil, fmt.Errorf("%w: %s", errNoSpanishColumn, first)
	}

	var rows [][]string

	for _, line := range table[1:] {
		if cells := tableCells(line); !strings.HasPrefix(strings.TrimSpace(cells[0]), "---") {
			rows = append(rows, cells)
		}
	}

	return rows, nil
}

// tableLines returns the lines of the first table of spec whose header
// starts with first, the header included, or nil when there is none.
func tableLines(spec, first string) []string {
	var table []string

	for _, line := range strings.Split(spec, "\n") {
		switch {
		case !strings.HasPrefix(line, "|") && table != nil:
			return table
		case !strings.HasPrefix(line, "|"):
			continue
		case table != nil || strings.TrimSpace(tableCells(line)[0]) == first:
			table = append(table, line)
		}
	}

	return table
}

// tableCells returns the cells of a line of a table.
func tableCells(line string) []string {
	return strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
}

// textWords returns the words that a translation of English and one of
// Spanish give under the keys that start with prefix, as a pair for each
// key. A key that only one language has pairs with an empty word.
func textWords(en, es map[string]string, prefix string) []word {
	var keys []string

	for _, texts := range []map[string]string{en, es} {
		for key := range texts {
			if strings.HasPrefix(key, prefix) && !slices.Contains(keys, key) {
				keys = append(keys, key)
			}
		}
	}

	words := make([]word, len(keys))
	for i, key := range keys {
		words[i] = word{en: en[key], es: es[key]}
	}

	return words
}

// setDifferences says which words only one side has: the spec, or the
// texts of the translation files. It returns nothing when they agree.
func setDifferences(spec, texts []word) []string {
	var found []string

	for _, w := range spec {
		if !slices.Contains(texts, w) {
			found = append(found, "the spec has "+w.String()+" and the texts do not")
		}
	}

	for _, w := range texts {
		if !slices.Contains(spec, w) {
			found = append(found, "the texts have "+w.String()+" and the spec does not")
		}
	}

	slices.Sort(found)

	return found
}

// consoleTexts reads the texts of the console in one language.
func consoleTexts(t *testing.T, lang string) map[string]string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "i18n", "locales", lang, "console.toml"))
	if err != nil {
		t.Fatal(err)
	}

	var texts map[string]string
	if err := toml.Unmarshal(data, &texts); err != nil {
		t.Fatalf("read the texts of the console in %s: %v", lang, err)
	}

	return texts
}

func readFixture(t *testing.T) string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "sets", "terminal.md"))
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func TestSpecWords_ReadsEachWordOfEachRowInBothLanguages(t *testing.T) {
	t.Parallel()

	spec := readFixture(t)

	badges, err := specWords(spec, "Badge")
	if err != nil {
		t.Fatal(err)
	}

	wantBadges := []word{
		{"SYNC", "SYNC"}, {"PHP", "PHP"}, {"EXTENSIONS", "EXTENSIONES"}, {"SETTINGS", "AJUSTES"}, {"DOCTOR", "DOCTOR"}, {"PHPV", "PHPV"},
		{"INFO", "INFO"}, {"DONE", "LISTO"}, {"WARNING", "AVISO"}, {"ERROR", "ERROR"},
	}

	if diff := cmp.Diff(wantBadges, badges, cmp.AllowUnexported(word{})); diff != "" {
		t.Errorf("specWords(badges) (-want +got):\n%s", diff)
	}

	states, err := specWords(spec, "State")
	if err != nil {
		t.Fatal(err)
	}

	wantStates := []word{
		{"ACTIVE", "ACTIVA"}, {"DONE", "LISTO"}, {"UP TO DATE", "AL DÍA"}, {"INSTALLED", "INSTALADA"},
		{"DOES NOT LOAD", "NO CARGA"}, {"ALREADY SO", "YA ESTABA"},
	}

	if diff := cmp.Diff(wantStates, states, cmp.AllowUnexported(word{})); diff != "" {
		t.Errorf("specWords(states) (-want +got):\n%s", diff)
	}
}

func TestSpecWords_FailsOnATableThatLacksSomething(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		spec  string
		first string
		want  string
	}{
		{"no_table", "# A spec\n", "State", `the spec has no table that starts with "State"`},
		{"no_spanish_column", "| State | Tone |\n|---|---|\n| `DONE` | Good |\n", "State", "the table has no column in Spanish: State"},
		{
			"uneven_row", "| State | In Spanish |\n|---|---|\n| `NOT`, `WRITTEN` | `NO` |\n", "State",
			"the row \"| `NOT`, `WRITTEN` | `NO` |\" has 2 words in English and 1 in Spanish",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := specWords(tc.spec, tc.first)
			if err == nil || err.Error() != tc.want {
				t.Errorf("specWords(%q) error = %v, want %q", tc.first, err, tc.want)
			}
		})
	}
}

func TestSetDifferences_NamesTheWordThatOnlyOneSideHas(t *testing.T) {
	t.Parallel()

	spec := []word{{"DONE", "LISTO"}, {"SKIPPED", "OMITIDO"}}

	tests := []struct {
		name  string
		texts []word
		want  []string
	}{
		{"they_agree", []word{{"SKIPPED", "OMITIDO"}, {"DONE", "LISTO"}}, nil},
		{"a_state_that_no_text_has", []word{{"DONE", "LISTO"}}, []string{"the spec has SKIPPED / OMITIDO and the texts do not"}},
		{
			"a_text_with_a_state_that_the_spec_lacks", []word{{"DONE", "LISTO"}, {"SKIPPED", "OMITIDO"}, {"NEW", "NUEVO"}},
			[]string{"the texts have NEW / NUEVO and the spec does not"},
		},
		{
			"a_spanish_word_that_differs", []word{{"DONE", "HECHO"}, {"SKIPPED", "OMITIDO"}},
			[]string{"the spec has DONE / LISTO and the texts do not", "the texts have DONE / HECHO and the spec does not"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, setDifferences(spec, tc.texts)); diff != "" {
				t.Errorf("setDifferences() (-want +got):\n%s", diff)
			}
		})
	}
}

func TestTextWords_PairsTheTextsOfEachKeyAndLeavesAMissingOneEmpty(t *testing.T) {
	t.Parallel()

	en := map[string]string{"state_done": "DONE", "state_kept": "KEPT", "badge_info": "INFO", "other": "x"}
	es := map[string]string{"state_done": "LISTO", "state_skipped": "OMITIDO"}

	got := textWords(en, es, "state_")
	slices.SortFunc(got, func(a, b word) int { return strings.Compare(a.en+a.es, b.en+b.es) })

	want := []word{{"DONE", "LISTO"}, {"KEPT", ""}, {"", "OMITIDO"}}

	if diff := cmp.Diff(want, got, cmp.AllowUnexported(word{})); diff != "" {
		t.Errorf("textWords(state_) (-want +got):\n%s", diff)
	}
}

// TestTerminalSets_TheTextsAgreeWithTheSpec holds the words of the badges
// and of the states of terminal.md to the console.badge_* and
// console.state_* texts of English and of Spanish, both ways.
func TestTerminalSets_TheTextsAgreeWithTheSpec(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile(filepath.Join("..", "..", "docs", "specs", "terminal.md"))
	if err != nil {
		t.Fatal(err)
	}

	en, es := consoleTexts(t, "en"), consoleTexts(t, "es")

	for _, set := range []struct{ header, prefix string }{{"Badge", "badge_"}, {"State", "state_"}} {
		spec, err := specWords(string(data), set.header)
		if errors.Is(err, errNoSpanishColumn) {
			t.Skipf("terminal.md has not got the words in Spanish of its %s table yet: %v", set.header, err)
		}

		if err != nil {
			t.Fatal(err)
		}

		if diff := setDifferences(spec, textWords(en, es, set.prefix)); len(diff) > 0 {
			t.Errorf("the %s table of terminal.md and the %s* texts of the console differ:\n%s", set.header, set.prefix, strings.Join(diff, "\n"))
		}
	}
}
