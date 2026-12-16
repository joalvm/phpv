package console

import (
	"strings"
	"unicode/utf8"
)

// minDots is how few dots separate a label from what is on its right.
const minDots = 2

// Piece is a part of the datum of a leader line, with the tone it shows in.
type Piece struct {
	Text Text
	Tone Tone
}

// Faint returns a piece of the text of key, in the tone of a detail, which
// is the one of a datum unless it is the answer that the user asked for.
func Faint(key string, args ...any) Piece {
	return Piece{Text: Text{Key: key, Args: args}, Tone: ToneFaint}
}

// Plain returns a piece of the text of key, in the color of the terminal,
// for the datum that is the answer that the user asked for.
func Plain(key string, args ...any) Piece {
	return Piece{Text: Text{Key: key, Args: args}, Tone: TonePlain}
}

// Value is the text of a value that the user or the machine gave, like a
// version or a path, as an argument of a text, or as a label or a state.
func Value(value string) Text {
	return Text{Key: "console.value", Args: []any{value}}
}

// Leader is one fact on one line: what it is on the left, its datum and the
// word of its state on the right, and dots between them. The datum and the
// state are optional. The word of the state is bold, in the tone of the
// state.
type Leader struct {
	Label Text
	Datum []Piece
	State State
}

// Leader prints a leader line. Leader lines in a row are one block, and the
// ones after the title of a section join it.
func (c *Console) Leader(l Leader) error {
	return c.emit(&c.stdout, blockLeader, []string{c.leaderLine(&c.stdout, l)})
}

// leaderLine lays the leader line out in lineWidth columns: the indent, the
// label, a space, the dots, a space and what is on the right. Two dots stay
// when the texts leave no room for more, so the line grows past the width,
// and no text is ever cut.
func (c *Console) leaderLine(s *stream, l Leader) string {
	label := c.leaderText(l.Label)
	right := c.rightSide(s, l)
	room := lineWidth - indent - utf8.RuneCountInString(label) - 1

	if right.width > 0 {
		room -= right.width + 1
	}

	dots := strings.Repeat(".", max(minDots, room))

	line := strings.Repeat(" ", indent) + label + " " + s.paintTone(ToneFaint, dots)
	if right.width > 0 {
		line += " " + right.text
	}

	return line
}

// side is what is on the right of a leader line, with how many columns it
// shows.
type side struct {
	text  string
	width int
}

// rightSide returns the datum and the state of l, a space apart. A part with
// no text is left out.
func (c *Console) rightSide(s *stream, l Leader) side {
	var parts []string

	width := -1

	add := func(text, painted string) {
		if text != "" {
			parts = append(parts, painted)
			width += utf8.RuneCountInString(text) + 1
		}
	}

	for _, piece := range l.Datum {
		text := c.leaderText(piece.Text)
		add(text, s.paintTone(piece.Tone, text))
	}

	state := c.leaderText(Text{Key: l.State.key()})
	add(state, s.paintCodes(boldCodes(l.State.tone), state))

	return side{text: strings.Join(parts, " "), width: max(0, width)}
}

// boldCodes returns the SGR codes of a bold text in tone.
func boldCodes(tone Tone) string {
	return "1;" + toneCodes(tone)
}

// leaderText returns the text of a part of a leader line, which has no
// marks and wraps nowhere.
func (c *Console) leaderText(t Text) string {
	if t.Key == "" {
		return ""
	}

	return c.text(t.Key, t.Args)
}
