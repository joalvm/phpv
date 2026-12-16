package picker

import (
	"regexp"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
)

// sgr matches a sequence that sets the color or the weight of text.
var sgr = regexp.MustCompile(`\x1b\[[0-9;]*m`)

func TestRender_WithoutColorThereIsNoEscapeSequence(t *testing.T) {
	t.Parallel()

	for _, choose := range []choice{choiceOne, choiceSeveral} {
		opts := extensionsBox(t)
		opts.Rows[0].Cells[0].Tone = console.ToneGood
		opts.Header[0].Tone = console.ToneFaint

		m := resized(opts, choose, 79, 24)

		if strings.Contains(m.render(), "\x1b") {
			t.Errorf("choice %d: the box holds an escape byte with color off:\n%q", choose, m.render())
		}

		play(m, "space", "enter")

		if strings.Contains(m.render(), "\x1b") {
			t.Errorf("choice %d: the last drawing holds an escape byte with color off:\n%q", choose, m.render())
		}
	}
}

func TestRender_WithColorThereAreTheSameCharacters(t *testing.T) {
	t.Parallel()

	for _, width := range []int{79, 60, 30} {
		plain := extensionsBox(t)
		plain.Rows[0].Cells[3].Tone = console.ToneGood
		plain.Rows[3].Cells[3].Tone = console.ToneWarning

		colored := plain
		colored.Color = true

		want := resized(plain, choiceSeveral, width, 24).render()
		got := resized(colored, choiceSeveral, width, 24).render()

		if !strings.Contains(got, "\x1b[") {
			t.Fatalf("in %d columns the box with color has no escape sequence:\n%q", width, got)
		}

		if diff := cmp.Diff(want, sgr.ReplaceAllString(got, "")); diff != "" {
			t.Errorf("in %d columns the box with color reads differently (-plain +colored):\n%s", width, diff)
		}
	}
}

func TestRender_PaintsEachPartInItsTone(t *testing.T) {
	t.Parallel()

	opts := extensionsBox(t)
	opts.Color = true
	opts.Rows[1].Cells[3].Tone = console.ToneGood
	opts.Header[0].Tone = console.ToneFaint

	got := shown(resized(opts, choiceSeveral, 79, 24))

	tests := []struct {
		name string
		line string
		want string
	}{
		{"the frame is cyan", got[0], "\x1b[36m┌\x1b[0m"},
		{"the cursor is cyan", got[2], "\x1b[36m›\x1b[0m"},
		{"a plain cell on the row of the cursor is bold", got[2], "\x1b[1mgd\x1b[0m"},
		{"a plain cell on another row is plain", got[3], "\x1b[0m intl  "},
		{"a mark is cyan", got[3], "\x1b[36m■\x1b[0m"},
		{"a cell with a tone keeps it", got[3], "\x1b[32mturns on\x1b[0m"},
		{"the header has the tone it came with", got[1], "\x1b[90mextension\x1b[0m"},
		{"a row that is already there has a green mark", got[4], "\x1b[32m●\x1b[0m"},
		{"a row with a warning has a yellow mark", got[5], "\x1b[33m!\x1b[0m"},
		{"the detail is faint", got[7], "\x1b[90m  gd: asked"},
		{"a key is strong and what it does is faint", got[9], "\x1b[1m↑↓\x1b[0m \x1b[90mmove\x1b[0m"},
		{"the bottom line is cyan", got[6], "\x1b[36m└"},
		{"the count of the bottom line is faint", got[6], "\x1b[90m2 marked\x1b[0m"},
	}

	for _, tc := range tests {
		if !strings.Contains(tc.line, tc.want) {
			t.Errorf("%s: %q does not hold %q", tc.name, tc.line, tc.want)
		}
	}
}
