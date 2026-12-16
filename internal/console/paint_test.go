package console

import "testing"

func TestPaint_WrapsTextInTheSequenceOfItsTone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		tone Tone
		text string
		want string
	}{
		{name: "strong", tone: ToneStrong, text: "gd", want: "\x1b[1mgd\x1b[0m"},
		{name: "good", tone: ToneGood, text: "gd", want: "\x1b[32mgd\x1b[0m"},
		{name: "bad", tone: ToneBad, text: "gd", want: "\x1b[91mgd\x1b[0m"},
		{name: "warning", tone: ToneWarning, text: "gd", want: "\x1b[33mgd\x1b[0m"},
		{name: "faint", tone: ToneFaint, text: "gd", want: "\x1b[90mgd\x1b[0m"},
		{name: "plain_stays_as_it_is", tone: TonePlain, text: "gd", want: "gd"},
		{name: "empty_text_has_no_sequence", tone: ToneGood, text: "", want: ""},
		{name: "unknown_tone_is_plain", tone: Tone(99), text: "gd", want: "gd"},
		{name: "text_with_a_line_break", tone: ToneFaint, text: "a\nb", want: "\x1b[90ma\nb\x1b[0m"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := Paint(tc.tone, tc.text); got != tc.want {
				t.Errorf("Paint(%d, %q) = %q, want %q", tc.tone, tc.text, got, tc.want)
			}
		})
	}
}

func TestPaint_AgreesWithTheCellsOfAGrid(t *testing.T) {
	t.Parallel()

	grid := New(Options{Color: true}).Grid([][]Cell{{{Text: "on", Tone: ToneGood}}})

	if got := Paint(ToneGood, "on"); got != grid {
		t.Errorf("Paint(ToneGood, %q) = %q, but the grid paints it %q", "on", got, grid)
	}
}
