package phpini

import "github.com/joalvm/phpv/internal/console"

// WarnLeftOut prints in out, as a warning, why the import of the php.ini of
// version left entry out of its layer.
func WarnLeftOut(out *console.Console, version string, entry LeftOut) error {
	return out.Warning("phpini.left_out_"+string(entry.Reason), version, entry.Name)
}

// printImport prints what phpv ini import did: for each version, the layer
// it changed, each entry that moved into it, the php.ini that was written or
// could not be, each entry that stayed out with its reason as a warning, and
// where the old php.ini was saved. A version whose php.ini has no hand edits
// says that nothing was imported from it, when named says that the user chose
// it, or else that it has the settings now, when it was regenerated. No
// version taken is one DONE block.
func (c commands) printImport(result ImportResult, named bool) error {
	if len(result.Versions) == 0 {
		return c.out.Done("phpini.import_none")
	}

	for _, version := range result.Versions {
		if err := c.printImported(version, named); err != nil {
			return err
		}
	}

	return nil
}

// printImported prints what Import did in version.
func (c commands) printImported(version ImportedVersion, named bool) error {
	// Import backs up every php.ini it replaces for its hand edits, so one
	// with no backup had none.
	edited := version.Backup != nil

	key := "phpini.import_not_edited"

	switch {
	case edited:
		key = "phpini.changing_only"
	case version.Written && !named:
		key = "phpini.import_refreshed"
	}

	if err := c.out.Info(key, version.Version); err != nil {
		return err
	}

	if err := c.printMoved(version); err != nil {
		return err
	}

	if !edited {
		return nil
	}

	return c.printKept(version)
}

// printMoved prints each entry that moved from the php.ini of version into
// its layer, and then that php.ini, when phpv wrote it or could not, or when
// it had hand edits.
func (c commands) printMoved(version ImportedVersion) error {
	for _, imported := range version.Imported {
		if err := c.out.Leader(c.changeLeader(imported)); err != nil {
			return err
		}
	}

	if version.Backup == nil && !version.Written && version.Error == nil {
		return nil
	}

	return c.out.Leader(c.iniLeader(RegeneratedVersion{Version: version.Version, Written: version.Written, Took: version.Took}))
}

// printKept prints what the old php.ini of version holds and its layer does
// not, and the file that keeps it.
func (c commands) printKept(version ImportedVersion) error {
	for _, entry := range version.LeftOut {
		if err := WarnLeftOut(c.out, version.Version, entry); err != nil {
			return err
		}
	}

	return c.out.Detail("phpini.import_backup", *version.Backup)
}
