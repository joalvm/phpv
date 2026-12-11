package screen

import (
	"regexp"
	"strings"
	"testing"
)

func TestPainter_PaintsEachToneAndKeepsTheWord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tone tone
		want string
	}{
		{"strong_is_bold", toneStrong, "\x1b[1m"},
		{"good_is_green", toneGood, "\x1b[32m"},
		{"bad_is_red", toneBad, "\x1b[31m"},
		{"warning_is_yellow", toneWarning, "\x1b[33m"},
		{"faint_is_dim", toneFaint, "\x1b[2m"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			got := painter{color: true}.paint("word", test.tone)
			if !strings.HasPrefix(got, test.want) || !strings.Contains(got, "word") {
				t.Errorf("paint(word, %v) = %q, want the word after %q", test.tone, got, test.want)
			}
		})
	}
}

func TestPainter_LeavesTheWordPlainWhenThereIsNoColorOrNoTone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		color   bool
		tone    tone
		text    string
		wantRaw string
	}{
		{"no_color_keeps_a_good_word", false, toneGood, "on", "on"},
		{"no_color_keeps_a_bold_word", false, toneStrong, "global", "global"},
		{"no_tone_keeps_the_word", true, toneNone, "gd", "gd"},
		{"an_empty_text_stays_empty", true, toneGood, "", ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			if got := (painter{color: test.color}).paint(test.text, test.tone); got != test.wantRaw {
				t.Errorf("paint(%q, %v) with color %v = %q, want %q", test.text, test.tone, test.color, got, test.wantRaw)
			}
		})
	}
}

// stripColor returns text without its color and style sequences.
func stripColor(text string) string {
	return regexp.MustCompile("\x1b\\[[0-9;]*m").ReplaceAllString(text, "")
}

func TestStripColor_RemovesTheSequencesAndNothingElse(t *testing.T) {
	t.Parallel()

	if got := stripColor(painter{color: true}.paint("on", toneGood) + " x"); got != "on x" {
		t.Errorf("stripColor = %q, want %q", got, "on x")
	}
}

func TestStyleOf_NoToneAddsNothing(t *testing.T) {
	t.Parallel()

	if got := styleOf(toneNone).Render("word"); got != "word" {
		t.Errorf("styleOf(toneNone).Render(word) = %q, want the word alone", got)
	}
}
