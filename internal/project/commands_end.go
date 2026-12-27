package project

import (
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// The sentences of the end of a sync that lacks nothing.
const (
	keyHasEverything = "project.has_everything"
	// keyChecked says it of what phpv could check, when something is left.
	keyChecked = "project.has_everything_checked"
	// keyRefused says that composer install refuses the project all the same.
	keyRefused = "project.composer_refuses"
	// keyEveryExtension says it of the extensions alone, when the PHP does not
	// meet the project.
	keyEveryExtension = "project.has_every_extension"
)

// printEnd prints how a sync that turned its extensions on ends: DONE with how
// many it turned on, INFO that there was nothing to turn on and what the
// project lacks, or DONE that it lacks nothing. With something that phpv could
// not check, and nothing that fails, the block is INFO. With nothing turned on,
// a faint line names the command that changes the PHP.
func (c commands) printEnd(s *Service, report Report, result phpini.SyncResult) error {
	turned := turnedOn(result)
	if len(turned) == 0 {
		if err := c.printNothingTurnedOn(report, result); err != nil {
			return err
		}

		return c.printChange(s, report)
	}

	sentence := lacksText(report, lacked(report, slices.Concat(turned, result.Unchanged)))
	key := c.texts.Plural("project.done_turned_on", len(turned))

	if sentence.Key == keyChecked {
		return c.out.Info(key, len(turned), sentence)
	}

	return c.out.Done(key, len(turned), sentence)
}

// printNothingTurnedOn prints the end of a sync that turned nothing on: INFO
// with what the project lacks, or DONE that it lacks nothing. Another phpv
// may have turned on what the report said was pending, which result.Unchanged
// names.
func (c commands) printNothingTurnedOn(report Report, result phpini.SyncResult) error {
	names := lacked(report, slices.Concat(turnedOn(result), result.Unchanged))
	sentence := lacksText(report, names)

	switch {
	case len(names) > 0:
		return c.out.Info("project.nothing_to_turn_on", sentence)
	case sentence.Key == keyRefused:
		return c.out.Info("project.nothing_to_turn_on", sentence)
	case sentence.Key == keyChecked:
		return c.out.Info(sentence.Key)
	default:
		return c.out.Done(sentence.Key)
	}
}

// lacked returns what the project still lacks after a sync that left the
// extensions of on in the layer that it wrote: extensions, and requirements
// that no extension turned on would meet.
func lacked(report Report, on []string) []string {
	names := lacks(report, on)

	return append(names, unmet(report, names)...)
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

	for _, extension := range report.rows() {
		if extension.State == Pending && slices.Contains(on, extension.Name) || extension.State == Active {
			continue
		}

		names = append(names, extension.Name)
	}

	return names
}

// Lacking returns the sentence of what the project of report still lacks, as
// the last block of phpv sync says it.
func Lacking(report Report) console.Text {
	return lacksText(report, lacks(report, nil))
}

// lacksText returns the sentence of what the project of report lacks, which
// names it, or says that it lacks nothing: no extension, when the PHP does not
// meet it, nothing that keeps composer install from refusing it, when the
// simulated platform does, and nothing that phpv could check, when something is
// left.
func lacksText(report Report, names []string) console.Text {
	switch len(names) {
	case 0:
		refused := refusedByComposer(report.Requirements)

		switch {
		case report.PHP.refused():
			return console.Text{Key: keyEveryExtension}
		case len(refused) > 0:
			return console.Text{Key: keyRefused, Args: []any{refused}}
		case slices.ContainsFunc(report.Requirements, Check.unknown):
			return console.Text{Key: keyChecked}
		default:
			return console.Text{Key: keyHasEverything}
		}
	case 1:
		return console.Text{Key: "project.lacks_one", Args: []any{names[0]}}
	default:
		return console.Text{Key: "project.lacks_many", Args: []any{console.Names(names)}}
	}
}
