package screen

import (
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/screen/list"
	"github.com/joalvm/phpv/internal/screen/window"
)

const (
	// listBesideBox is the fewest lines that the list keeps over the box: the
	// search, the names of the columns and a row. With less, the list goes.
	listBesideBox = 3

	// frameLines is what the frame of the box takes of its lines.
	frameLines = 2

	// The fewest columns of the name, the downloads and the description of a
	// result.
	packageColumns, downloadColumns, descriptionColumns = 20, 9, 39

	// million and thousand are what the downloads are counted in.
	million, thousand = 1_000_000, 1_000
)

// fitAdd shows the box under the list, which gives way when both do not fit.
func (m Model) fitAdd(width, room int) Model {
	results, box := m.addBox(width, room)
	m.composer.add.list = results
	above := room - len(box) - 1
	under := append([]string{""}, box...)

	if above < listBesideBox {
		above, under = 0, box
	}

	m.composer.under = under
	m.composer.list = m.composer.list.Resize(width, above).HideText(true).Blur(true)
	m.composer.list = m.composer.list.SetContent(m.composerContent())

	return m
}

// addBox returns the box in width columns and at most room lines: the search,
// the results, which scroll when they do not fit, and what the box says. It
// returns the list of the results in the room that it got too.
func (m Model) addBox(width, room int) (list.List, []string) {
	inner := window.Inside(width)
	said := m.addSaid(inner)

	// The list indents each line by two columns, which the frame does already.
	columns := inner + len(indentation)
	content := m.addContent(columns)

	// The search, the names of the columns and the results. The list shows its
	// search only with a line under it.
	height := max(min(2+len(content.Rows), room-frameLines-len(said)), 2)
	results := m.composer.add.list.Resize(columns, height).SetContent(content)

	lines := results.View()
	for i, line := range lines {
		lines[i] = strings.TrimPrefix(line, indentation)
	}

	return results, window.Box(m.opts.Color, width, m.addTitle(), append(lines, said...), m.addHints())
}

// addContent returns the results as rows of a list in width columns.
func (m Model) addContent(width int) list.Content {
	content := list.Content{Total: m.text("screen.packages_site")}
	if len(m.composer.add.found) == 0 {
		return content
	}

	content.Header = []string{
		m.text("screen.composer_column_package"),
		m.text("screen.packages_column_downloads"),
		m.text("screen.packages_column_description"),
	}
	content.Minimums = []int{packageColumns, downloadColumns, descriptionColumns}

	// A description is cut to the room that the other columns leave it, so a
	// long one does not narrow them.
	const beforeCells, gaps = 4, 4
	description := max(width-beforeCells-packageColumns-downloadColumns-gaps, descriptionColumns)

	for _, found := range m.composer.add.found {
		says := ansi.Truncate(found.Description, description, "…")
		if slices.ContainsFunc(m.composer.packages, sameName(found.Name)) {
			says = m.text("screen.packages_here")
		}

		content.Rows = append(content.Rows, list.Row{
			ID:    found.Name,
			Name:  found.Name,
			Cells: []console.Cell{{Text: found.Name}, {Text: counted(found.Downloads)}, {Text: says, Tone: console.ToneFaint}},
		})
	}

	return content
}

// addSaid returns what the box says under its search while it has no results:
// that it is asking, that nothing matches, or why the search failed.
func (m Model) addSaid(width int) []string {
	add := m.composer.add
	text := strings.TrimSpace(add.list.Query())

	switch {
	case add.err != nil:
		return m.failureLines(add.err, width)
	case len(add.found) > 0 || text == "":
		return nil
	case add.pending:
		return []string{indentation + m.composer.spinner.View() + " " + m.text("screen.packages_searching")}
	}

	lines := m.fitted([]string{indentation + m.text("screen.packages_none", text)}, width)
	for i, line := range lines {
		lines[i] = m.paint(console.ToneFaint, line)
	}

	return lines
}

// sameName reports whether a global package has name.
func sameName(name string) func(global composer.GlobalPackage) bool {
	return func(global composer.GlobalPackage) bool { return strings.EqualFold(global.Name, name) }
}

// counted returns a count of downloads in millions, in thousands or whole,
// never rounded up, and nothing for none.
func counted(downloads int) string {
	switch {
	case downloads >= million:
		return strconv.Itoa(downloads/million) + " M"
	case downloads >= thousand:
		return strconv.Itoa(downloads/thousand) + " k"
	case downloads > 0:
		return strconv.Itoa(downloads)
	}

	return ""
}
