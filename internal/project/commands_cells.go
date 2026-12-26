package project

import (
	"strings"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
)

// columnTitles returns the titles of the columns of the extensions: the name,
// who asks, the settings of the PHP of minor, which the run writes, and what
// happens on apply.
func (c commands) columnTitles(minor string) []string {
	return []string{
		c.texts.Text("project.column_extension"),
		c.texts.Text("project.column_asked_for_by"),
		c.texts.Text("project.column_in_php", minor),
		c.texts.Text("project.column_on_apply"),
	}
}

// rowCells returns the cells of an extension that follow its name: who asks
// for it, what the settings say, and what happens when phpv applies.
func (c commands) rowCells(row Extension, minor string) []console.Cell {
	return []console.Cell{
		{Text: c.askers(row.RequiredBy), Tone: console.ToneFaint},
		c.layerCell(row),
		c.applyCell(row, minor),
	}
}

// applyCell returns what happens to an extension when phpv applies.
func (c commands) applyCell(row Extension, minor string) console.Cell {
	switch row.State {
	case Pending:
		return console.Cell{Text: c.texts.Text("project.apply_turns_on"), Tone: console.ToneGood}
	case Active:
		return console.Cell{Text: c.texts.Text("project.apply_active"), Tone: console.ToneFaint}
	case OffInVersion:
		return console.Cell{Text: c.texts.Text("project.apply_off_in", minor), Tone: console.ToneWarning}
	case NotLoaded:
		return console.Cell{Text: c.texts.Text("project.apply_not_loaded"), Tone: console.ToneWarning}
	case Missing:
		return console.Cell{Text: c.texts.Text(missingCell(row.Name)), Tone: console.ToneWarning}
	case BuiltIn:
	}

	return console.Cell{}
}

// missingCell returns the key of what happens to the extension name, which the
// PHP has no DLL for, when phpv applies: where it comes from.
func missingCell(name string) string {
	switch phpbuild.SourceOf(name) {
	case phpbuild.SourcePECL:
		return "project.apply_pecl"
	case phpbuild.SourceNotOnWindows:
		return "project.apply_not_on_windows"
	case phpbuild.SourceUnknown:
	}

	return "project.apply_unknown"
}

// askers returns who asks for an extension: the first, and how many more.
func (c commands) askers(by []string) string {
	if len(by) <= 1 {
		return strings.Join(by, "")
	}

	return c.texts.Text("project.asked_more", by[0], len(by)-1)
}

// layerCell returns what the settings say of an extension: on, off, or missing
// for an extension that has no DLL.
func (c commands) layerCell(row Extension) console.Cell {
	switch {
	case row.State == Missing:
		return console.Cell{Text: c.texts.Text("project.layer_missing"), Tone: console.ToneWarning}
	case row.Layer == phpini.ExtensionOn:
		return console.Cell{Text: c.texts.Text("project.layer_on"), Tone: console.ToneGood}
	default:
		return console.Cell{Text: c.texts.Text("project.layer_off"), Tone: console.ToneBad}
	}
}
