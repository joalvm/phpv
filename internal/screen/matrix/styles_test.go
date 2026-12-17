package matrix

import (
	"regexp"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/console"
)

func TestPainter_PaintsEachToneAndKeepsTheWord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tone console.Tone
		want string
	}{
		{"strong_is_bold", console.ToneStrong, "\x1b[1m"},
		{"good_is_green", console.ToneGood, "\x1b[32m"},
		{"bad_is_bright_red", console.ToneBad, "\x1b[91m"},
		{"warning_is_yellow", console.ToneWarning, "\x1b[33m"},
		{"faint_is_bright_black", console.ToneFaint, "\x1b[90m"},
		{"accent_is_cyan", console.ToneAccent, "\x1b[36m"},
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
		tone    console.Tone
		text    string
		wantRaw string
	}{
		{"no_color_keeps_a_good_word", false, console.ToneGood, "on", "on"},
		{"no_color_keeps_a_bold_word", false, console.ToneStrong, "global", "global"},
		{"no_tone_keeps_the_word", true, console.TonePlain, "gd", "gd"},
		{"an_empty_text_stays_empty", true, console.ToneGood, "", ""},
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

	if got := stripColor(painter{color: true}.paint("on", console.ToneGood) + " x"); got != "on x" {
		t.Errorf("stripColor = %q, want %q", got, "on x")
	}
}
