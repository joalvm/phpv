package setup

import (
	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/phpini"
)

// print tells the user what phpv setup did: the header, one line for each
// thing it sets, what the migration of a PowerShell phpv did, a warning for
// each entry that the migration left out and for each other PHP, and last,
// whether to open a new terminal. With --json it prints result alone.
func (c commands) print(result Result) error {
	if err := c.out.Info("setup.info_making"); err != nil {
		return err
	}

	if err := c.printSteps(result); err != nil {
		return err
	}

	if err := c.printMigration(result); err != nil {
		return err
	}

	if err := c.printWarnings(result); err != nil {
		return err
	}

	if err := c.out.Done(c.endKey(result)); err != nil {
		return err
	}

	return c.out.Document(result)
}

// endKey returns the text of the last block: to open a new terminal when
// the user PATH or PHPV_HOME changed, which the open ones do not see, and
// that the machine is ready when neither did.
func (c commands) endKey(result Result) string {
	if len(result.Path.Added)+len(result.Path.Removed) > 0 || result.PhpvHome.Saved {
		return "setup.done_new_terminal"
	}

	return "setup.done_ready"
}

// printSteps prints one leader line for each thing that setup sets: the user
// PATH, PHPV_HOME when the run saved it, and the launcher of Composer when
// the run did not skip it. A thing that was set already says so. The line of
// the PATH names the folders that phpv puts in it, whatever its state.
func (c commands) printSteps(result Result) error {
	path := console.AlreadySo()
	if len(result.Path.Added) > 0 {
		path = console.Done()
	}

	lines := []console.Leader{{
		Label: console.Text{Key: "setup.label_path"},
		Datum: []console.Piece{console.Plain("setup.path_datum")},
		State: path,
	}}

	if result.PhpvHome.Saved {
		lines = append(lines, console.Leader{
			Label: console.Text{Key: "setup.label_home"},
			Datum: []console.Piece{console.Plain("console.value", result.PhpvHome.Value)},
			State: console.Done(),
		})
	}

	if !result.Launcher.Skipped {
		launcher := console.AlreadySo()
		if result.Launcher.Copied {
			launcher = console.Done()
		}

		lines = append(lines, console.Leader{Label: console.Text{Key: "setup.label_launcher"}, State: launcher})
	}

	for _, line := range lines {
		if err := c.out.Leader(line); err != nil {
			return err
		}
	}

	return nil
}

// printMigration prints, as details, what the migration of a PowerShell
// phpv installation did, one for each thing it changed: the versions whose
// php.ini moved into layers, the names that went to the global layer, the
// entries that left the user PATH, the old launchers it deleted, and last,
// the folder of the old script. A run that migrated nothing prints none.
func (c commands) printMigration(result Result) error {
	migration := result.Migration
	if migration == nil {
		return nil
	}

	for _, version := range migration.Versions {
		backup := ""
		if version.Backup != nil {
			backup = *version.Backup
		}

		if err := c.out.Detail("setup.migrated_version", version.Version, backup); err != nil {
			return err
		}
	}

	var oldScript string
	if migration.OldScript != nil {
		oldScript = *migration.OldScript
	}

	oldFiles := make([]any, 0, len(migration.OldFiles))
	for _, file := range migration.OldFiles {
		oldFiles = append(oldFiles, file)
	}

	details := []struct {
		key  string
		args []any
		when bool
	}{
		{"setup.migrated_global", []any{changedNames(migration.Global)}, len(migration.Global) > 0},
		{"setup.path_removed", []any{console.List(result.Path.Removed)}, len(result.Path.Removed) > 0},
		{"setup.old_launchers_deleted", []any{console.List(migration.Deleted)}, len(migration.Deleted) > 0},
		{"setup.old_script", []any{oldScript}, migration.OldScript != nil},
		{"setup.old_files", oldFiles, len(migration.OldFiles) == 2},
	}

	for _, detail := range details {
		if !detail.when {
			continue
		}

		if err := c.out.Detail(detail.key, detail.args...); err != nil {
			return err
		}
	}

	return nil
}

// printWarnings prints a warning for each entry of a php.ini that the
// migration left out of the layers, and for each other PHP that runs before
// the one of phpv, followed by the command that shows how to remove it.
// extension_dir has no warning: every PowerShell php.ini sets it, and phpv
// sets it itself.
func (c commands) printWarnings(result Result) error {
	if result.Migration != nil {
		for _, version := range result.Migration.Versions {
			if err := c.warnLeftOut(version); err != nil {
				return err
			}
		}
	}

	for _, path := range result.OtherPHP {
		if err := c.out.Warning("setup.other_php", path); err != nil {
			return err
		}

		if err := c.out.Next("setup.other_php_next"); err != nil {
			return err
		}
	}

	return nil
}

// warnLeftOut prints a warning for each entry of the php.ini of version that
// the import left out of the layers, with its reason, as phpv ini import
// does.
func (c commands) warnLeftOut(version phpini.ImportedVersion) error {
	for _, entry := range version.LeftOut {
		if entry.Reason == phpini.LeftOutReserved {
			continue
		}

		if err := phpini.WarnLeftOut(c.out, version.Version, entry); err != nil {
			return err
		}
	}

	return nil
}

// changedNames returns the names of changes.
func changedNames(changes []phpini.ChangedName) console.List {
	names := make(console.List, len(changes))
	for i, change := range changes {
		names[i] = change.Name
	}

	return names
}
