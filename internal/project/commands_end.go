package project

import (
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// printEnd prints how a sync that turned its extensions on ends: DONE with how
// many it turned on, INFO that there was nothing to turn on and what the
// project lacks, or DONE that it lacks nothing. With nothing turned on, a
// faint line names the command that changes the PHP.
func (c commands) printEnd(s *Service, report Report, result phpini.SyncResult) error {
	turned := turnedOn(result)
	names := lacks(report, slices.Concat(turned, result.Unchanged))
	sentence := lacksText(report, names)

	switch {
	case len(turned) > 0:
		return c.out.Done(c.texts.Plural("project.done_turned_on", len(turned)), len(turned), sentence)
	case len(names) > 0:
		if err := c.out.Info("project.nothing_to_turn_on", sentence); err != nil {
			return err
		}
	default:
		if err := c.out.Done(sentence.Key); err != nil {
			return err
		}
	}

	return c.printChange(s, report)
}

// turnedOn returns the names of the extensions that the sync turned on.
func turnedOn(result phpini.SyncResult) []string {
	var names []string

	for _, changed := range result.Changed {
		if changed.Kind == phpini.KindExtension {
			names = append(names, changed.Name)
		}
	}

	return names
}

// printChange prints the faint line that names the command that changes the
// PHP to the one that the project is made for.
func (c commands) printChange(s *Service, report Report) error {
	change, ok, err := s.Change(report)
	if err != nil || !ok {
		return err
	}

	if change.Installed {
		return c.out.Detail("project.change_use", change.Minor)
	}

	return c.out.Detail("project.change_install", change.Minor)
}

// lacks returns the names of the extensions that the project still lacks
// after a sync that left the ones of on in the layer that it wrote: the ones
// that have no DLL, the ones that a version layer turns off, and the ones that
// no layer turns on. Another phpv may have turned one on since the report.
func lacks(report Report, on []string) []string {
	var names []string

	for _, extension := range rowsOf(report.Extensions) {
		if extension.State == Pending && slices.Contains(on, extension.Name) || extension.State == Active {
			continue
		}

		names = append(names, extension.Name)
	}

	return names
}

// lacksText returns the sentence of what the project of report lacks, which
// names the extensions, or says that it lacks nothing: no extension, when the
// PHP does not meet it.
func lacksText(report Report, names []string) console.Text {
	switch len(names) {
	case 0:
		if report.PHP.refused() {
			return console.Text{Key: "project.has_every_extension"}
		}

		return console.Text{Key: "project.has_everything"}
	case 1:
		return console.Text{Key: "project.lacks_one", Args: []any{names[0]}}
	default:
		return console.Text{Key: "project.lacks_many", Args: []any{console.Names(names)}}
	}
}
