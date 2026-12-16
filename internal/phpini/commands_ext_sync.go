package phpini

import (
	"github.com/joalvm/phpv/internal/console"
)

// finishSync prints what a sync did, which ran with the error ran, and
// returns the error that ends the command. A failed rename prints the
// result first, and then it is the error. A sync that left some name out,
// because PHP could not load it, ends with console.ErrIncomplete, after
// its document with --json. required is how many extensions the project
// requires.
func (c commands) finishSync(result SyncResult, ran error, required int) error {
	if ran != nil && !renamed(ran) {
		return ran
	}

	if err := c.printSync(result, required); err != nil {
		return err
	}

	if ran != nil {
		return ran
	}

	if err := c.out.Document(result); err != nil {
		return err
	}

	if len(result.NotLoaded) > 0 {
		return console.ErrIncomplete
	}

	return nil
}

// printSync prints what a sync did. A project that requires nothing, or that
// has all it requires, is one DONE block. Otherwise it is the header, one
// line for each name that the sync turned on and for each php.ini that it
// regenerated, the names built in, a warning for each name that needs PECL,
// an error for each name that PHP could not load, and DONE when the project
// has every extension it asks for.
func (c commands) printSync(result SyncResult, required int) error {
	switch {
	case required == 0:
		return c.out.Done("phpini.sync_none")
	case syncSaysNothing(result):
		return c.out.Done("phpini.sync_complete")
	}

	if err := c.printSyncLines(result); err != nil {
		return err
	}

	return c.printSyncEnd(result)
}

// syncSaysNothing reports whether a sync turned nothing on, left nothing out
// and has nothing to say.
func syncSaysNothing(result SyncResult) bool {
	return len(result.Changed)+len(result.Unchanged)+len(result.Versions)+len(result.Notices) == 0 &&
		len(result.BuiltIn)+len(result.NeedsPECL)+len(result.NotLoaded) == 0
}

// printSyncLines prints the header of a sync and what it did to the layer
// and to each php.ini.
func (c commands) printSyncLines(result SyncResult) error {
	key, args := "phpini.sync_changing_every", []any(nil)
	if result.Layer != globalLayerName {
		key, args = "phpini.sync_changing_only", []any{result.Layer}
	}

	if err := c.out.Info(key, args...); err != nil {
		return err
	}

	if err := c.printChanges(result.Writing, console.AlreadyActive()); err != nil {
		return err
	}

	if len(result.BuiltIn) == 0 {
		return nil
	}

	return c.out.Detail("phpini.sync_built_in", console.List(result.BuiltIn))
}

// printSyncEnd prints what the sync could not turn on, and how it ends: a
// warning for each name that needs PECL, an error for each name that PHP
// could not load, with the line that PHP printed. It ends with DONE when
// the run was a dry one, which says that nothing was written, and when the
// project has every extension it asks for.
func (c commands) printSyncEnd(result SyncResult) error {
	for _, pecl := range result.NeedsPECL {
		if err := c.out.Warning("phpini.notice_needs_pecl", pecl.Name, console.List(pecl.Versions)); err != nil {
			return err
		}
	}

	for _, left := range result.NotLoaded {
		if err := c.out.Problem("phpini.sync_not_loaded", left.Name, left.Version); err != nil {
			return err
		}

		if err := c.out.Detail("console.value", left.Reason); err != nil {
			return err
		}
	}

	switch {
	case len(result.NotLoaded) > 0:
		return nil
	case result.DryRun:
		return c.out.Done("phpini.sync_dry_run")
	case len(result.NeedsPECL) > 0:
		return nil
	}

	return c.out.Done("phpini.sync_complete")
}
