package window

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
)

// lookOf returns a look without color in lang, in a terminal of 80 columns.
func lookOf(t *testing.T, lang i18n.Lang) Look {
	t.Helper()

	translator, err := i18n.New(lang)
	if err != nil {
		t.Fatalf("i18n.New(%q): %v", lang, err)
	}

	return Look{Translator: translator, Columns: 80}
}

func TestLook_TheAnswersOfAQuestionAreTheLettersOfEachLanguage(t *testing.T) {
	t.Parallel()

	got := map[string][]string{
		"en": lookOf(t, i18n.English).Words("console.yes_words"),
		"es": lookOf(t, "es").Words("console.yes_words"),
	}
	want := map[string][]string{"en": {"y"}, "es": {"s"}}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("the letters of a yes mismatch (-want +got):\n%s", diff)
	}
}

func TestLook_ALineThatIsTooLongGoesOnUnderItsFirstLetter(t *testing.T) {
	t.Parallel()

	got := Look{}.Fitted([]string{"    one two three"}, 12)
	want := []string{"    one two", "    three"}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("Fitted() mismatch (-want +got):\n%s", diff)
	}
}
