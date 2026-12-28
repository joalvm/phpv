package config

import (
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/screen/list"
)

// Project is what a project asks of one version. Tabs that have one show that
// version alone: they have no line of the scope and take no key that changes
// it.
type Project struct {
	// Minor is the version, like 8.5.
	Minor string

	// Asked are the extensions that the project asks for, in the order in which
	// the tab Extensions lists them, in a section before the others.
	Asked []Asked
}

// Asked is an extension that a project asks for, as the tab Extensions lists
// it.
type Asked struct {
	// Name is the name of its DLL, like gd.
	Name string

	// Mark and Word are what its row shows in the place of what its state gives
	// while no change waits for it, or zero for what its state gives.
	Mark, Word console.Cell

	// By says who asks for it in the last cell, and Text says it under the list.
	By, Text string

	// Propose says that the tabs open with it marked to be turned on.
	Propose bool

	// Refusal says why no setting gives it, or is zero.
	Refusal console.Text
}

// Asks returns the tabs of the project with what it asks for now, which a
// window says after it read the project again.
func (m Model) Asks(project Project) Model {
	m.opts.Project = &project

	return m.refresh()
}

// proposals returns the changes that wait before the user does anything: the
// ones that turn on what the project asks for and a setting gives.
func (m Model) proposals() map[changeKey]change {
	if m.opts.Project == nil {
		return nil
	}

	proposed := map[changeKey]change{}

	for _, asked := range m.opts.Project.Asked {
		if asked.Propose {
			proposed[changeKey{face: Extensions, scope: m.opts.Project.Minor, name: asked.Name}] = change{on: true}
		}
	}

	return proposed
}

// refusal returns why no setting gives the extension name, when the project
// asks for it and none does.
func (m Model) refusal(name string) (console.Text, bool) {
	if m.opts.Project == nil {
		return console.Text{}, false
	}

	at := slices.IndexFunc(m.opts.Project.Asked, func(a Asked) bool { return a.Name == name })
	if at < 0 {
		return console.Text{}, false
	}

	refusal := m.opts.Project.Asked[at].Refusal

	return refusal, refusal.Key != ""
}

// projectRows returns the rows of the tab Extensions for a project: the ones
// that it asks for, in its order, and then every other one that the version
// has, by name. A project that asks for none has one list without sections.
func (m Model) projectRows() []list.Row {
	asked := m.opts.Project.Asked
	rows := make([]list.Row, 0, len(asked)+len(m.extensions.Extensions))
	listed := map[string]bool{}

	for _, one := range asked {
		row := m.askedRow(one)
		row.Section = m.say("screen.sync_section_asked")
		rows, listed[one.Name] = append(rows, row), true
	}

	others := ""
	if len(asked) > 0 {
		others = m.say("screen.sync_section_others")
	}

	for _, extension := range m.extensions.Extensions {
		if !listed[extension.Name] && extension.States[m.scope] != phpini.LoadAbsent {
			row := m.otherRow(extension)
			row.Section = others
			rows = append(rows, row)
		}
	}

	return rows
}

// askedRow returns the row of an extension that the project asks for. One that
// no read of the version has is a missing one.
func (m Model) askedRow(asked Asked) list.Row {
	extension, found := m.extension(asked.Name)
	if !found {
		extension = phpini.LoadedRow{Name: asked.Name, States: map[string]phpini.LoadState{m.scope: phpini.LoadMissing}}
	}

	row := m.extensionRow(m.turnedExtension(extension))
	row.Cells[2] = console.Cell{Text: asked.By, Tone: console.ToneFaint}
	row.Text = asked.Text

	if what, waits := m.turning(extension); waits {
		row.Cells[1] = console.Cell{Text: m.say(what.turnWord()), Tone: console.ToneGood}

		return row
	}

	if asked.Mark.Text != "" {
		row.Mark = asked.Mark
	}

	if asked.Word.Text != "" {
		row.Cells[1] = asked.Word
	}

	return row
}

// otherRow returns the row of an extension that the project does not ask for,
// which says nothing but what the version uses, without a tone when it does not
// use it.
func (m Model) otherRow(extension phpini.LoadedRow) list.Row {
	row := m.extensionRow(m.turnedExtension(extension))
	row.Cells[2] = console.Cell{}

	if m.turnedExtension(extension).States[m.scope] == phpini.LoadOff {
		row.Cells[1].Tone = console.TonePlain
	}

	if what, waits := m.turning(extension); waits {
		row.Cells[1] = console.Cell{Text: m.say(what.turnWord()), Tone: console.ToneGood}
		row.Cells[2] = m.unsaved(row.Cells[2])
	}

	return row
}
