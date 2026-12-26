package console

import (
	"fmt"
	"io"
	"strings"
)

// indent is how many columns come before the text of every block.
const indent = 2

// blockKind is what a block is, which says whether the block that follows
// it joins it or starts after an empty line.
type blockKind int

const (
	blockNone blockKind = iota
	blockBadge
	blockAside
	blockLeader
	blockDetail
	blockNext
	blockSection
	blockTable
	blockListing
	blockLegend
	blockFinding

	// blockGap is not a block: it is the empty line that a box needed above
	// it and that is still there once the box went away, so the block that
	// follows needs none of its own. Only a stream that shows on the screen
	// of the box has it, and the first block on either stream takes it.
	blockGap
)

// joins reports whether a block of this kind goes on the block of prev with
// no empty line between them. Leader lines in a row are one block, and so
// are the detail lines and the next steps, the leader lines that follow the
// title of a section join it, and so do the lines that go on a badge.
func (k blockKind) joins(prev blockKind) bool {
	switch k {
	case blockLeader:
		return prev == blockLeader || prev == blockSection
	case blockAside:
		return prev == blockBadge || prev == blockAside
	case blockDetail, blockNext:
		return prev == k
	case blockNone, blockBadge, blockSection, blockTable, blockListing, blockLegend, blockFinding, blockGap:
		return false
	}

	return false
}

// stream is one of the two outputs of the console, with what it needs to
// print blocks: whether it shows color, which blocks write nothing, and the
// kind of the last block it printed.
type stream struct {
	w     io.Writer
	color bool

	// terminal is Options.Width or Options.StderrWidth.
	terminal func() int

	// silent turns every block of the stream into no output, as --json does
	// to stdout: the document is its only output.
	silent bool

	last blockKind

	// hang is the column where the text of the last badge starts, which the
	// lines that go on the badge start at.
	hang int
}

// width returns how many columns a line fills now, its indent included.
func (s *stream) width() int {
	if s.terminal == nil {
		return LineWidth(0)
	}

	return LineWidth(s.terminal())
}

// badgeKind is the kind of a badge, which says its colors.
type badgeKind int

const (
	badgeTopic badgeKind = iota
	badgeInfo
	badgeDone
	badgeWarning
	badgeError
)

// codes returns the SGR codes of the badge, which is bold: white on the dark
// blue of the 256 colors for the topic, and white on blue, black on green,
// black on yellow and white on red for the others. The black is the one of the
// 256 colors, since a terminal may draw the black of the 16 as gray when it is
// bold.
func (k badgeKind) codes() string {
	switch k {
	case badgeInfo:
		return "1;97;44"
	case badgeDone:
		return "1;38;5;16;42"
	case badgeWarning:
		return "1;38;5;16;43"
	case badgeError:
		return "1;97;41"
	case badgeTopic:
		return "1;97;48;5;24"
	}

	return ""
}

// wordKey returns the key of the word of the badge, or none for a topic,
// whose word is given.
func (k badgeKind) wordKey() string {
	switch k {
	case badgeInfo:
		return "console.badge_info"
	case badgeDone:
		return "console.badge_done"
	case badgeWarning:
		return "console.badge_warning"
	case badgeError:
		return "console.badge_error"
	case badgeTopic:
		return ""
	}

	return ""
}

// Badge is the key of the word of a topic: what a command is about.
type Badge string

// The topics of the commands.
const (
	BadgePHP        Badge = "console.badge_php"
	BadgeExtensions Badge = "console.badge_extensions"
	BadgeSettings   Badge = "console.badge_settings"
	BadgeDoctor     Badge = "console.badge_doctor"
	BadgeSync       Badge = "console.badge_sync"
)

// emit writes the lines of one block on s, after an empty line unless the
// block joins the one before it.
func (c *Console) emit(s *stream, kind blockKind, lines []string) error {
	if s.silent {
		return nil
	}

	c.ClearProgress()

	var out strings.Builder

	if !kind.joins(s.last) && s.last != blockGap {
		out.WriteByte('\n')
	}

	for _, line := range lines {
		out.WriteString(line)
		out.WriteByte('\n')
	}

	c.takeGap(s)
	s.last = kind
	c.keep(kind, out.String())

	if _, err := io.WriteString(s.w, out.String()); err != nil {
		return fmt.Errorf("print a block: %w", err)
	}

	return nil
}

// hanging returns the lines of text, wrapped at the width of a line. The
// first one starts with first, which shows hang columns, and each one after
// it starts under the first letter of the text.
func (s *stream) hanging(first string, hang int, text styledText) []string {
	wrapped := text.wrap(max(s.width()-hang, 1))
	lines := make([]string, len(wrapped))

	for i, line := range wrapped {
		prefix := strings.Repeat(" ", hang)
		if i == 0 {
			prefix = first
		}

		lines[i] = prefix + line.paintOn(s)
	}

	return lines
}

// badge prints a block that opens with a badge of kind, whose word is the
// text of wordKey, and goes on with text two columns after it. With color, the
// badge has a space on each side of its word, and it starts where the text of
// the other blocks does. Without color, the word does.
func (c *Console) badge(s *stream, kind badgeKind, wordKey string, text styledText) error {
	if kind == badgeDone || kind == badgeWarning {
		c.outcome = true
	}

	return c.worded(s, kind, c.opts.Translator.Text(wordKey), text)
}

// worded prints a block that opens with a badge of kind that says word, and
// goes on with text, two spaces after it. A block with no text ends with the
// badge.
func (c *Console) worded(s *stream, kind badgeKind, word string, text styledText) error {
	if s.color {
		word = " " + word + " "
	}

	first := strings.Repeat(" ", indent) + s.paintCodes(kind.codes(), word)
	if len(text.runes) > 0 {
		first += "  "
	}

	hang := indent + Width(word) + 2
	lines := s.hanging(first, hang, text)

	if err := c.emit(s, blockBadge, lines); err != nil {
		return err
	}

	s.hang = hang

	return nil
}

// paintCodes returns text inside the sequence of codes when the stream shows
// color.
func (s *stream) paintCodes(codes, text string) string {
	if !s.color {
		return text
	}

	return sgr(codes) + text + sgrReset
}

// Topic prints the block that opens a command: a badge with its word, and
// the text of key.
func (c *Console) Topic(word Badge, key string, args ...any) error {
	return c.badge(&c.stdout, badgeTopic, string(word), marked(c.render(key, args), TonePlain))
}

// Info prints a block that says what phpv is doing now.
func (c *Console) Info(key string, args ...any) error {
	return c.badge(&c.stdout, badgeInfo, badgeInfo.wordKey(), marked(c.render(key, args), TonePlain))
}

// Done prints a block that says that the command ended well.
func (c *Console) Done(key string, args ...any) error {
	return c.badge(&c.stdout, badgeDone, badgeDone.wordKey(), marked(c.render(key, args), TonePlain))
}

// Warning prints a block that says that the command ended and something
// needs a look.
func (c *Console) Warning(key string, args ...any) error {
	return c.badge(&c.stdout, badgeWarning, badgeWarning.wordKey(), marked(c.render(key, args), TonePlain))
}

// Problem prints a block that says that something could not be done, in the
// report of a command that goes on, like each version that phpv update could
// not update. The error that ends a command is Report's.
func (c *Console) Problem(key string, args ...any) error {
	return c.badge(&c.stdout, badgeError, badgeError.wordKey(), marked(c.render(key, args), TonePlain))
}

// Tally prints a badge in the colors of ERROR that counts what went wrong,
// like 1 PROBLEM, and says nothing after it. key is the text of the count,
// which takes args.
func (c *Console) Tally(key string, args ...any) error {
	return c.worded(&c.stdout, badgeError, c.text(key, args), styledText{})
}

// Aside prints a faint line that goes on the badge before it, under the first
// letter of its text, like the second line of a WARNING. After anything else
// it is a faint line at the indent of the blocks, as Detail prints it.
func (c *Console) Aside(key string, args ...any) error {
	s := &c.stdout
	hang := indent

	if s.last == blockBadge || s.last == blockAside {
		hang = s.hang
	}

	return c.emit(s, blockAside, s.hanging(strings.Repeat(" ", hang), hang, marked(c.render(key, args), ToneFaint)))
}

// Detail prints a faint line of what the user may want to know.
func (c *Console) Detail(key string, args ...any) error {
	return c.detail(&c.stdout, marked(c.render(key, args), ToneFaint))
}

// Rest prints a faint line about what the leader lines above it leave out, as
// one more line of their block.
func (c *Console) Rest(key string, args ...any) error {
	return c.emit(&c.stdout, blockLeader, c.stdout.hanging(strings.Repeat(" ", indent), indent, marked(c.render(key, args), ToneFaint)))
}

// detail prints text on s as a block of detail lines.
func (c *Console) detail(s *stream, text styledText) error {
	return c.emit(s, blockDetail, s.hanging(strings.Repeat(" ", indent), indent, text))
}

// Next prints a line that says what to do next, after an arrow.
func (c *Console) Next(key string, args ...any) error {
	return c.next(&c.stdout, marked(c.render(key, args), TonePlain))
}

// next prints text on s as a block of next steps.
func (c *Console) next(s *stream, text styledText) error {
	return c.emit(s, blockNext, s.arrowed(text))
}

// arrowed returns the lines of text after an arrow, wrapped under its first
// letter.
func (s *stream) arrowed(text styledText) []string {
	arrow := strings.Repeat(" ", indent) + s.paintTone(ToneAccent, "→") + " "

	return s.hanging(arrow, indent+2, text)
}

// Section prints the title of a section, in strong text. The leader lines
// that follow it are one block with it.
func (c *Console) Section(key string, args ...any) error {
	text := marked(c.render(key, args), ToneStrong)

	return c.emit(&c.stdout, blockSection, c.stdout.hanging(strings.Repeat(" ", indent), indent, text))
}

// Table prints rows as a table. The first row is the header: its cells are
// faint and a line of dashes goes below it. Columns are three spaces apart, and
// no column is so narrow that the next one touches it.
func (c *Console) Table(rows [][]Cell) error {
	if len(rows) == 0 {
		return nil
	}

	grid := c.tableLines(append([][]Cell{fainted(rows[0])}, rows[1:]...))

	return c.ruled(grid)
}

// fainted returns the header of a table, in faint cells.
func fainted(header []Cell) []Cell {
	faint := make([]Cell, len(header))
	for i, cell := range header {
		faint[i] = Cell{Text: cell.Text, Tone: ToneFaint}
	}

	return faint
}

// ruled prints the lines of a table: the header, a line of dashes and the
// rows.
func (c *Console) ruled(grid []string) error {
	margin := strings.Repeat(" ", indent)
	lines := []string{margin + grid[0], margin + c.stdout.paintTone(ToneRule, strings.Repeat("─", max(c.stdout.width()-indent, 0)))}

	for _, line := range grid[1:] {
		lines = append(lines, margin+line)
	}

	return c.emit(&c.stdout, blockTable, lines)
}

// Document prints the document of a command, the one output of a run with
// --json, and nothing without it.
func (c *Console) Document(value any) error {
	if !c.opts.JSON {
		return nil
	}

	c.ClearProgress()

	return c.writeJSON(value)
}
