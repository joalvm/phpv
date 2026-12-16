package phpini

// printImport prints what phpv ini import did: for each version, the layer
// it changed, each entry that moved into it, the php.ini that was written,
// each entry that stayed out with its reason as a warning, and where the old
// php.ini was saved. A version whose php.ini has no hand edits says so, and
// then shows its php.ini, when it was regenerated. No php.ini with hand
// edits is one DONE block. With --json it prints the document alone.
func (c commands) printImport(result ImportResult) error {
	if len(result.Versions) == 0 {
		if err := c.out.Done("phpini.import_none"); err != nil {
			return err
		}

		return c.out.Document(result)
	}

	for _, version := range result.Versions {
		if err := c.printImported(version); err != nil {
			return err
		}
	}

	return c.out.Document(result)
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

	if version.Written {
		if err := c.out.Leader(c.iniWritten(version.Version, version.Took)); err != nil {
			return err
		}
	}

	for _, out := range version.LeftOut {
		if err := c.out.Warning("phpini.left_out_"+string(out.Reason), version.Version, out.Name); err != nil {
			return err
		}
	}

	if !edited {
		return nil
	}

	return c.out.Detail("phpini.import_backup", *version.Backup)
}
