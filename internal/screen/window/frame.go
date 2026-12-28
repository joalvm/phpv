package window

import (
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console"
)

const (
	// Indentation is the space at the left of every line of a window.
	Indentation = "  "

	// MinGap is the fewest spaces between two things on one line.
	MinGap = 2

	// TabGap is the space between two tabs.
	TabGap = "   "
)

// Title returns left and right on one line of width columns, right at the edge
// of the window. When both do not fit, right goes after left, and the window
// cuts the line.
func Title(left, right string, width int) string {
	if right == "" {
		return left
	}

	return left + strings.Repeat(" ", max(width-console.Width(left)-console.Width(right), MinGap)) + right
}

// Tabs returns the line of the tabs, each with its number, and under it the
// line that marks the open one. A terminal that is too narrow for the names has
// them for the open tab only, so the user always knows where they are.
func (l Look) Tabs(names []string, open, width int) (tabs, mark string) {
	tabs, mark = l.tabs(names, open, func(int) bool { return true })
	if console.Width(tabs) > width {
		tabs, mark = l.tabs(names, open, func(at int) bool { return at == open })
	}

	return tabs, mark
}

// tabs returns the line of the tabs, with the name of each tab that named says
// yes to, and the line that marks the open tab.
func (l Look) tabs(names []string, open int, named func(at int) bool) (tabs, mark string) {
	var line, under strings.Builder

	line.WriteString(Indentation)
	under.WriteString(Indentation)

	for at, name := range names {
		if at > 0 {
			line.WriteString(TabGap)
			under.WriteString(TabGap)
		}

		label := strconv.Itoa(at + 1)
		text := l.Paint(console.ToneFaint, label)

		if named(at) {
			label += " " + name
			text += " " + l.Paint(nameTone(at, open), name)
		}

		line.WriteString(text)

		if at == open {
			under.WriteString(l.Paint(console.ToneAccent, strings.Repeat("═", console.Width(label))))
		} else {
			under.WriteString(strings.Repeat(" ", console.Width(label)))
		}
	}

	return line.String(), strings.TrimRight(under.String(), " ")
}

// nameTone returns the tone of the name of the tab at: strong for the open one.
func nameTone(at, open int) console.Tone {
	if at == open {
		return console.ToneStrong
	}

	return console.ToneFaint
}

// Foot returns the rows under the notice: an empty row, the rule, and the
// footer with hints.
func (l Look) Foot(hints []Hint, width int) []string {
	rule := Indentation + l.Paint(console.ToneRule, strings.Repeat("─", max(width-len(Indentation), 0)))

	return append([]string{"", rule}, l.footer(hints, width)...)
}

// footer returns the keys of the footer, each strong with its word faint after
// it, two spaces apart, and as many lines as the width needs.
func (l Look) footer(hints []Hint, width int) []string {
	var lines []string

	var line strings.Builder

	used := 0

	for _, hint := range hints {
		piece := l.Paint(console.ToneStrong, hint.Key) + " " + l.Paint(console.ToneFaint, hint.Word)
		size := console.Width(hint.Key) + 1 + console.Width(hint.Word)

		switch {
		case used == 0:
			line.WriteString(Indentation)

			used = len(Indentation)
		case used+MinGap+size > width:
			lines = append(lines, line.String())
			line.Reset()
			line.WriteString(Indentation)

			used = len(Indentation)
		default:
			line.WriteString(strings.Repeat(" ", MinGap))

			used += MinGap
		}

		line.WriteString(piece)

		used += size
	}

	return append(lines, line.String())
}

// Layout is the frame of a window, from the top, as each of its parts takes the
// rows of the terminal: the head, then the body with the notice under it, then
// the rule and the footer, which end at the last row.
type Layout struct {
	Head   []string
	Notice []string
	Foot   []string

	// Room is how many rows the body has.
	Room int
}

// Place returns the layout of head, the notice of done and rest, and foot in a
// terminal of height rows. The notice goes before the body: the body shrinks,
// and the notice is cut only when it takes more rows than the frame leaves. The
// blocks of what was done are cut first, from the top, so an error and its hint
// stay.
func Place(head, done, rest, foot []string, height int) Layout {
	left := max(height-len(head)-len(foot), 0)
	gone := min(max(len(done)+len(rest)-left, 0), len(done))
	notice := slices.Concat(done[gone:], rest)
	notice = notice[:min(len(notice), left)]

	return Layout{Head: head, Notice: notice, Foot: foot, Room: left - len(notice)}
}

// Lines returns every line of the window, as many as the terminal of height
// rows has: when it has fewer than the frame needs, the top goes. Each line is
// cut to width.
func (l Layout) Lines(body []string, width, height int) []string {
	room, foot := l.Room, l.Foot
	if len(body) > room && len(l.Notice) == 0 {
		// The second line of the text of a row takes the empty line over the
		// rule, so no row of its list moves with the cursor.
		room, foot = room+1, foot[1:]
	}

	shown := slices.Clone(body[:min(len(body), room)])
	for len(shown) < room {
		shown = append(shown, "")
	}

	lines := slices.Concat(l.Head, shown, l.Notice, foot)
	lines = lines[max(len(lines)-height, 0):]

	for i, line := range lines {
		lines[i] = ansi.Truncate(line, width, "…")
	}

	return lines
}
