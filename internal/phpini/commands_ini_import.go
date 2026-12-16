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
// says so, and then shows its php.ini, when it was regenerated. No php.ini
// with hand edits is one DONE block.
func (c commands) printImport(result ImportResult) error {
	if len(result.Versions) == 0 {
		return c.out.Done("phpini.import_none")
	}

	for _, version := range result.Versions {
		if err := c.printImported(version); err != nil {
			return err
		}
	}

	return nil
}

// printImported prints what Import did in version.
func (c commands) printImported(version ImportedVersion) error {
	// Import backs up every php.ini it replaces for its hand edits, so one
	// with no backup had none.
	edited := version.Backup != nil

	key, args := "phpini.import_not_edited", []any{version.Version}
	if edited {
		key, args = "phpini.changing_only", []any{version.Version}
	}

	if err := c.out.Info(key, args...); err != nil {
		return err
	}

	for _, imported := range version.Imported {
		if err := c.out.Leader(c.changeLeader(imported)); err != nil {
			return err
		}
	}

	if edited || version.Written {
		ini := RegeneratedVersion{Version: version.Version, Written: version.Written, Took: version.Took}
		if err := c.out.Leader(c.iniLeader(ini)); err != nil {
			return err
		}
	}

	if !edited {
		return nil
	}

	return c.printKept(version)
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
