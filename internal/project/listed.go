package project

import (
	"cmp"
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
)

// Listing is an extension that a project asks for, as a list shows it before
// anything is turned on.
type Listing struct {
	Extension

	// Unmet says that the PHP does not give what is asked of it.
	Unmet bool

	// Word is what phpv sync --check says of it when its state does not say it:
	// the version that the PHP has, or why no DLL of it is there. It is zero
	// otherwise.
	Word console.Cell

	// AskedBy names the first who asks for it and counts the others, and Detail
	// names them all.
	AskedBy, Detail string

	// Refusal says why no setting gives it, or is zero.
	Refusal console.Text
}

// The groups of a list, in its order.
const (
	groupPending = iota
	groupUnmet
	groupActive
	groupBuiltIn
)

// Listed returns the extensions of report in the order of a list: the ones that
// a setting turns on, then the ones that the PHP does not meet, the ones that
// are on and the ones that it builds in, each group by name.
func Listed(texts *i18n.Translator, report Report) []Listing {
	c := commands{texts: texts}
	listed := make([]Listing, 0, len(report.Extensions))

	for _, row := range checkRows(report) {
		by := row.RequiredBy
		one := Listing{
			Extension: row.Extension,
			Unmet:     row.unmet != nil,
			AskedBy:   c.askers(by),
			Detail:    texts.Text(texts.Plural("project.detail", len(by)), row.Name, c.askersList(by, len(by))),
		}

		switch {
		case row.unmet != nil && row.unmet.Version != "":
			one.Word, one.Refusal = c.extensionCell(row), versionRefusal(report.PHP.Minor, *row.unmet)
		case row.State == Missing:
			one.Word, one.Refusal = c.extensionCell(row), missingRefusal(row.Name)
		}

		listed = append(listed, one)
	}

	slices.SortFunc(listed, func(a, b Listing) int {
		return cmp.Or(cmp.Compare(a.group(), b.group()), cmp.Compare(a.Name, b.Name))
	})

	return listed
}

// group returns where a list puts l.
func (l Listing) group() int {
	switch {
	case l.State == Pending:
		return groupPending
	case l.Unmet || l.State == OffInVersion || l.State == NotLoaded || l.State == Missing:
		return groupUnmet
	case l.State == Active:
		return groupActive
	default:
		return groupBuiltIn
	}
}

// versionRefusal returns why no setting gives check, which asks for another
// version than the one that the PHP of minor has.
func versionRefusal(minor string, check Check) console.Text {
	return console.Text{
		Key:  "project.requirement_version",
		Args: []any{check.RequiredBy[0], packageLabel(check.Package), check.Constraint, minor, check.Version},
	}
}

// missingRefusal returns why no setting gives the extension name, which the PHP
// has no DLL for.
func missingRefusal(name string) console.Text {
	key := "project.unknown_extension"

	switch phpbuild.SourceOf(name) {
	case phpbuild.SourcePECL:
		key = "project.needs_pecl"
	case phpbuild.SourceNotOnWindows:
		key = "project.not_on_windows"
	case phpbuild.SourceUnknown:
	}

	return console.Text{Key: key, Args: []any{name}}
}
