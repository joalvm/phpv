package console

import (
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/i18n"
)

// TestStates_EachHasItsWordInBothLanguagesAndItsTone holds the table
// "States" of docs/specs/terminal.md, which the test of internal/conventions
// compares with the translation files: here, each state of console is the
// row of the table that it must be.
func TestStates_EachHasItsWordInBothLanguagesAndItsTone(t *testing.T) {
	t.Parallel()

	const (
		good    = "1;32"
		accent  = "36"
		warning = "1;33"
		bad     = "1;91"
		faint   = "90"
	)

	tests := []struct {
		state       State
		en, es, sgr string
	}{
		{Active(), "ACTIVE", "ACTIVA", good},
		{ActiveAll(), "ACTIVE", "ACTIVAS", good},
		{Done(), "DONE", "LISTO", good},
		{Inherits(), "INHERITS", "HEREDA", good},
		{Meets(), "MEETS", "CUMPLE", good},
		{OK(), "OK", "BIEN", good},
		{TurnedOff(), "TURNED OFF", "DESACTIVADA", good},
		{TurnedOn(), "TURNED ON", "ACTIVADA", good},
		{UpToDate(), "UP TO DATE", "AL DÍA", good},
		{Updated(), "UPDATED", "ACTUALIZADA", good},
		{Installed(), "INSTALLED", "INSTALADA", accent},
		{InstalledBehind(), "INSTALLED", "INSTALADA", warning},
		{Kept(), "KEPT", "CONSERVADA", warning},
		{DoesNotLoad(), "DOES NOT LOAD", "NO CARGA", bad},
		{DoesNotMeet(), "DOES NOT MEET", "NO CUMPLE", bad},
		{Failed(), "FAILED", "FALLÓ", bad},
		{None(), "NONE", "NINGUNO", bad},
		{NotWritten(), "NOT WRITTEN", "NO ESCRITO", bad},
		{Problem(), "PROBLEM", "PROBLEMA", bad},
		{AlreadyActive(), "ALREADY ACTIVE", "YA ACTIVA", faint},
		{AlreadySo(), "ALREADY SO", "YA ESTABA", faint},
		{Skipped(), "SKIPPED", "OMITIDO", faint},
	}

	for _, tc := range tests {
		for lang, word := range map[i18n.Lang]string{i18n.English: tc.en, "es": tc.es} {
			t.Run(string(lang)+"_"+tc.en+"_"+tc.sgr, func(t *testing.T) {
				t.Parallel()

				translator, err := i18n.New(lang)
				if err != nil {
					t.Fatal(err)
				}

				got := leaderOutput(t, Options{Translator: translator, Color: true}, Leader{Label: Value("a"), State: tc.state})

				if want := " \x1b[" + tc.sgr + "m" + word + "\x1b[0m"; !strings.HasSuffix(got, want) {
					t.Errorf("Leader() with the state %q in %s = %q, want it to end with %q", tc.en, lang, got, want)
				}
			})
		}
	}
}

func TestLeader_AStateThatIsNoneAddsNoWord(t *testing.T) {
	t.Parallel()

	got := leaderOutput(t, Options{Translator: english()}, Leader{Label: Value("8.5.13")})

	if strings.HasSuffix(got, " ") || !strings.HasSuffix(got, "..") {
		t.Errorf("Leader() with no state = %q, want it to end in its dots", got)
	}
}

func TestState_PaintWrapsTheWordInItsTone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		state State
		word  string
		want  string
	}{
		{"good_is_bold", Active(), "ACTIVA", "\x1b[1;32mACTIVA\x1b[0m"},
		{"accent_is_not_bold", Installed(), "instalada", "\x1b[36minstalada\x1b[0m"},
		{"no_word_has_no_color", Active(), "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := tt.state.Paint(tt.word); got != tt.want {
				t.Errorf("Paint(%q) = %q, want %q", tt.word, got, tt.want)
			}
		})
	}
}

func TestState_KeyNamesTheWordInTheTranslationFiles(t *testing.T) {
	t.Parallel()

	if got, want := UpToDate().Key(), "console.state_up_to_date"; got != want {
		t.Errorf("UpToDate().Key() = %q, want %q", got, want)
	}

	if got := (State{}).Key(); got != "" {
		t.Errorf("the zero State has the key %q, want none", got)
	}
}
