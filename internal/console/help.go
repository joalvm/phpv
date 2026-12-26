package console

import (
	"fmt"
	"io"
	"strings"
)

// rowIndent is how many columns come before a row of a section: two more
// than the title it is under.
const rowIndent = indent + 2

// helpGap separates the name of a row from its text.
const helpGap = "   "

// HelpSpan is a part of the head line of a help, in a tone.
type HelpSpan struct {
	Text string
	Tone Tone
}

// HelpRow is a name and what it is: a command, a flag, or a line of usage.
type HelpRow struct {
	Name  string
	About string
}

// HelpSection is a title and the rows under it. A section with no title has
// its rows where the titles start.
type HelpSection struct {
	Title string
	Rows  []HelpRow
}

// Help is what a command prints for --help.
type Help struct {
	// Head is the line that says what the program is, for the help of the
	// program itself. It is empty in the help of a command.
	Head []HelpSpan

	// Lead is the text before the first section: its paragraphs are
	// separated by line breaks, and a line that starts with a space is a
	// command to copy, which stays as it is, in the accent tone.
	Lead string

	// Sections are the lists of the help. One with no rows prints nothing,
	// not even its title.
	Sections []HelpSection

	// Foot is the faint line after the last section. A text between
	// backticks is a command, as in any other text.
	Foot string
}

// Help prints the help of a command on stdout, the one output of the run,
// whatever the mode: titles and names in the strong tone. The texts of every
// section share one column, which the rows with no text, like a line of usage,
// do not widen, and which are plain.
func (c *Console) Help(h Help) error {
	c.ClearProgress()

	s := &c.stdout
	width := aboutColumn(h.Sections)

	var lines []string

	if len(h.Head) > 0 {
		lines = append(lines, "", strings.Repeat(" ", indent)+s.helpHead(h.Head))
	}

	if h.Lead != "" {
		lines = append(lines, "")
		lines = append(lines, s.helpText(h.Lead)...)
	}

	for _, section := range h.Sections {
		if len(section.Rows) == 0 {
			continue
		}

		lines = append(lines, "")
		lead := indent

		if section.Title != "" {
			lines = append(lines, strings.Repeat(" ", indent)+s.paintTone(ToneStrong, section.Title))
			lead = rowIndent
		}

		for _, row := range section.Rows {
			lines = append(lines, s.helpRow(row, lead, rowIndent+width)...)
		}
	}

	if h.Foot != "" {
		lines = append(lines, "")
		lines = append(lines, s.hanging(strings.Repeat(" ", indent), indent, marked(h.Foot, ToneFaint))...)
	}

	if _, err := io.WriteString(s.w, strings.Join(lines, "\n")+"\n"); err != nil {
		return fmt.Errorf("print the help: %w", err)
	}

	return nil
}

// aboutColumn returns how many columns the names of the rows with a text take,
// the widest of every section.
func aboutColumn(sections []HelpSection) int {
	width := 0

	for _, section := range sections {
		for _, row := range section.Rows {
			if row.About != "" {
				width = max(width, Width(row.Name))
			}
		}
	}

	return width
}

// helpHead returns the spans of the head line, each in its tone.
func (s *stream) helpHead(spans []HelpSpan) string {
	var head strings.Builder

	for _, span := range spans {
		head.WriteString(s.paintTone(span.Tone, span.Text))
	}

	return head.String()
}

// helpText returns the lines of text, which wraps between words at the width
// of a line. A line break starts a line, an empty one is an empty line, and a
// line that starts with a space is a command, kept as it is in the accent
// tone.
func (s *stream) helpText(text string) []string {
	var lines []string

	for paragraph := range strings.SplitSeq(text, "\n") {
		switch {
		case paragraph == "":
			lines = append(lines, "")
		case strings.HasPrefix(paragraph, " "):
			command := strings.TrimLeft(paragraph, " ")
			lead := strings.Repeat(" ", indent) + paragraph[:len(paragraph)-len(command)]
			lines = append(lines, lead+s.paintTone(ToneAccent, command))
		default:
			lines = append(lines, s.hanging(strings.Repeat(" ", indent), indent, literal(paragraph, TonePlain))...)
		}
	}

	return lines
}

// helpRow returns the lines of row, which starts at the column lead: its name,
// strong when a text says what it is, and that text, which starts after the
// column names and wraps under itself. The spaces that start a name keep the
// names that have no shorthand under the ones that have.
func (s *stream) helpRow(row HelpRow, lead, names int) []string {
	name := strings.TrimLeft(row.Name, " ")
	painted := strings.Repeat(" ", lead) + row.Name[:len(row.Name)-len(name)]

	if row.About == "" {
		return []string{painted + name}
	}

	painted += s.paintTone(ToneStrong, name)
	pad := strings.Repeat(" ", names-lead-Width(row.Name)) + helpGap

	return s.hanging(painted+pad, names+len(helpGap), literal(row.About, TonePlain))
}
