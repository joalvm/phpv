package phpini

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/console"
)

// WarnLeftOut prints in out, as a warning, why the import of the php.ini of
// version left entry out of its layer.
func WarnLeftOut(out *console.Console, version string, entry LeftOut) error {
	return out.Warning("phpini.left_out_"+string(entry.Reason), version, entry.Name)
}

// printImport prints what phpv ini import did: where it looked, which is the
// php.ini of the version named or each one, a row for each version, a warning
// for each entry that stayed out, the result unless a php.ini could not be
// replaced, and the file of the phpv folder root that keeps each old php.ini.
func (c commands) printImport(result ImportResult, root, named string) error {
	if err := c.printSearching(named); err != nil {
		return err
	}

	for _, minor := range result.Looked {
		if err := c.out.Leader(c.importLeader(importedInto(result.Versions, minor))); err != nil {
			return err
		}
	}

	if err := c.warnLeftOut(result.Versions); err != nil {
		return err
	}

	if !slices.ContainsFunc(result.Versions, func(v ImportedVersion) bool { return v.Error != nil }) {
		key, args := c.importOutcome(tallyImport(result.Versions))
		if err := c.out.Done(key, args...); err != nil {
			return err
		}
	}

	return c.printBackups(result.Versions, root)
}

// printSearching says which php.ini the import reads for hand edits.
func (c commands) printSearching(named string) error {
	if named == "" {
		return c.out.Info("phpini.import_searching_every")
	}

	return c.out.Info("phpini.import_searching_only", named)
}

// importedInto returns what Import did in minor: one of versions, or nothing,
// which is what it did in a version with no hand edits and a current php.ini.
func importedInto(versions []ImportedVersion, minor string) ImportedVersion {
	at := slices.IndexFunc(versions, func(v ImportedVersion) bool { return v.Version == minor })
	if at < 0 {
		return ImportedVersion{Version: minor}
	}

	return versions[at]
}

// importLeader returns the row of a version: what moved from its hand edits,
// that its late php.ini is up to date now, or that nobody edited it, which
// skips it. A php.ini that could not be replaced was not written.
func (c commands) importLeader(version ImportedVersion) console.Leader {
	line := console.Leader{Label: console.Text{Key: "phpini.import_version", Args: []any{version.Version}}, State: console.Done()}

	switch {
	case version.Backup != nil:
		line.Datum = c.movedDatum(line, version.Imported)
	case version.Written:
		line.Datum = []console.Piece{console.Faint("phpini.import_refreshed")}
	case version.Error == nil:
		line.Datum, line.State = []console.Piece{console.Faint("phpini.import_unedited")}, console.Skipped()
	}

	if version.Error != nil {
		line.State = console.NotWritten()
	}

	return line
}

// movedDatum returns what line says of the entries that moved into the
// settings of its version: their names, how many they are when the names do
// not fit in the line, or that nothing moved.
func (c commands) movedDatum(line console.Leader, imported []ChangedName) []console.Piece {
	if len(imported) == 0 {
		return []console.Piece{console.Faint("phpini.import_nothing_moved")}
	}

	names := make([]string, len(imported))
	for i, entry := range imported {
		names[i] = entry.Name
	}

	line.Datum = []console.Piece{console.Plain("console.value", strings.Join(names, ", "))}
	if c.out.LeaderFits(line) {
		return line.Datum
	}

	return []console.Piece{console.Plain(c.texts.Plural("phpini.import_moved", len(names)), len(names))}
}

// warnLeftOut warns of each entry that stayed out of the settings of its
// version.
func (c commands) warnLeftOut(versions []ImportedVersion) error {
	for _, version := range versions {
		for _, entry := range version.LeftOut {
			if err := WarnLeftOut(c.out, version.Version, entry); err != nil {
				return err
			}
		}
	}

	return nil
}

// importTally counts what an import did in all its versions.
type importTally struct {
	// moved counts the entries that moved into your settings, and takers
	// are the versions whose settings took them.
	moved  int
	takers console.Names
	// extension reports whether one of those entries is an extension.
	extension bool
	// edited reports whether some php.ini had hand edits, and refreshed
	// counts the late ones without any that were written again.
	edited    bool
	refreshed int
}

// tallyImport counts what Import did in versions.
func tallyImport(versions []ImportedVersion) importTally {
	var tally importTally

	for _, version := range versions {
		switch {
		case version.Backup != nil:
			tally.edited = true
		case version.Written:
			tally.refreshed++
		}

		if len(version.Imported) > 0 {
			tally.moved += len(version.Imported)
			tally.takers = append(tally.takers, version.Version)
		}

		tally.extension = tally.extension || slices.ContainsFunc(version.Imported, func(c ChangedName) bool { return c.Kind == KindExtension })
	}

	return tally
}

// importOutcome returns the text of the result of an import, and its
// arguments.
func (c commands) importOutcome(tally importTally) (string, []any) {
	switch {
	case tally.moved > 0 && tally.extension:
		return c.texts.Plural("phpini.import_done_changes", tally.moved), []any{tally.moved, tally.takers}
	case tally.moved > 0:
		return c.texts.Plural("phpini.import_done_directives", tally.moved), []any{tally.moved, tally.takers}
	case tally.edited:
		return "phpini.import_done_nothing", nil
	case tally.refreshed > 0:
		return c.texts.Plural("phpini.import_done_refreshed", tally.refreshed), []any{tally.refreshed}
	}

	return "phpini.import_none", nil
}

// printBackups prints where the old php.ini of each of versions that has one
// is saved, as a path from the phpv folder root.
func (c commands) printBackups(versions []ImportedVersion, root string) error {
	for _, version := range versions {
		if version.Backup == nil {
			continue
		}

		path, err := filepath.Rel(root, *version.Backup)
		if err != nil {
			return fmt.Errorf("name the backup of PHP %s: %w", version.Version, err)
		}

		if err := c.out.Detail("phpini.import_backup", path); err != nil {
			return err
		}
	}

	return nil
}
