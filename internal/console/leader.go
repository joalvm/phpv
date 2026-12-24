package console

import (
	"strings"

	"github.com/charmbracelet/x/ansi"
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

// Moved returns the datum of something that went from one value to another:
// the old one, a faint arrow and the new one in strong text, which is the
// answer. Without an old value, the new one stands alone.
func Moved(from, to string) []Piece {
	now := Piece{Text: Value(to), Tone: ToneStrong}
	if from == "" {
		return []Piece{now}
	}

	return []Piece{{Text: Value(from)}, {Text: Value("→"), Tone: ToneFaint}, now}
}

// Leader is one fact on one line: what it is on the left, its datum and the
// word of its state on the right, and dots between them. The datum and the
// state are optional.
type Leader struct {
	// Name is a short name before the label, two spaces from it, like the
	// minor version of a patch. It is optional.
	Name Piece

	// Label says what the line is about, in LabelTone.
	Label     Text
	LabelTone Tone

	Datum []Piece
	State State
}

// Leader prints a leader line. Leader lines in a row are one block, and the
// ones after the title of a section join it.
func (c *Console) Leader(l Leader) error {
	return c.emit(&c.stdout, blockLeader, []string{c.leaderLine(&c.stdout, l)})
}

// LeaderFits reports whether l has room for its dots in a line of stdout, as
// wide as the terminal is now, so a command can take a shorter datum when it
// has not.
func (c *Console) LeaderFits(l Leader) bool {
	return c.leaderRoom(&c.stdout, c.leftSide(&c.stdout, l), c.rightSide(&c.stdout, l)) >= minDots
}

// leaderRoom returns how many dots the line of s has room for between left and
// right, which is negative when the texts alone are wider.
func (c *Console) leaderRoom(s *stream, left, right side) int {
	room := s.width() - indent - left.width - 1

	if right.width > 0 {
		room -= right.width + 1
	}

	return room
}

// leaderLine lays the leader line out in the width of s: the indent, the
// label, a space, the dots, a space and what is on the right. Two dots stay
// when the texts leave no room for more, so the line grows past the width,
// and no text is ever cut.
func (c *Console) leaderLine(s *stream, l Leader) string {
	left := c.leftSide(s, l)
	right := c.rightSide(s, l)
	dots := strings.Repeat(".", max(minDots, c.leaderRoom(s, left, right)))

	line := strings.Repeat(" ", indent) + left.text + " " + s.paintTone(ToneRule, dots)
	if right.width > 0 {
		line += " " + right.text
	}

	return line
}

// side is what is on one side of a leader line, with how many columns it
// shows.
type side struct {
	text  string
	width int
}

// leftSide returns the name and the label of l, two spaces apart when it has
// both. A name without a label keeps the two spaces before what follows it,
// of which the space before the dots is one.
func (c *Console) leftSide(s *stream, l Leader) side {
	name, label := c.leaderText(l.Name.Text), c.leaderText(l.Label)
	between := ""

	switch {
	case name != "" && label != "":
		between = "  "
	case name != "":
		between = " "
	}

	return side{
		text:  s.paintTone(l.Name.Tone, name) + between + s.paintTone(l.LabelTone, label),
		width: Width(name + between + label),
	}
}

// rightSide returns the datum and the state of l, a space apart. A part with
// no text is left out.
func (c *Console) rightSide(s *stream, l Leader) side {
	var parts []string

	width := -1

	add := func(text, painted string) {
		if text != "" {
			parts = append(parts, painted)
			width += Width(text) + 1
		}
	}

	for _, piece := range l.Datum {
		styled := c.leaderStyled(piece)
		add(styled.String(), styled.paintOn(s))
	}

	state := c.leaderText(Text{Key: l.State.Key()})
	add(state, s.paintCodes(l.State.codes(), state))

	return side{text: strings.Join(parts, " "), width: max(0, width)}
}

// leaderStyled returns the text of a piece in its tone, with the tone of each
// Toned argument inside it: the datum "14, and PHP already includes 9" has
// its number in strong text. Like the rest of a leader line, it wraps nowhere.
func (c *Console) leaderStyled(piece Piece) styledText {
	if piece.Text.Key == "" {
		return styledText{base: piece.Tone}
	}

	return marked(c.render(piece.Text.Key, piece.Text.Args), piece.Tone)
}

// leaderText returns the text of a part of a leader line, which has no
// marks and wraps nowhere.
func (c *Console) leaderText(t Text) string {
	if t.Key == "" {
		return ""
	}

	return c.text(t.Key, t.Args)
}

// IsLeader reports whether line is a leader line, as Leader prints it, with
// color or without: a word made of dots, as many as minDots at least, which
// no other line of a console has. The full screen tells the lines of the
// steps of a change from the ones of its result by it.
func IsLeader(line string) bool {
	for _, word := range strings.Fields(ansi.Strip(line)) {
		if len(word) >= minDots && strings.Trim(word, ".") == "" {
			return true
		}
	}

	return false
}
