package phpini

import (
	"slices"

	"github.com/joalvm/phpv/internal/console"
)

// printEdit prints how an edit ended: each php.ini that it regenerated and
// how many versions got your settings, when it applied the copy; when the
// copy did not change, the php.ini that were written all the same, if any;
// and otherwise that nothing was written, as a block of its own.
func (c commands) printEdit(result EditResult) error {
	w := result.Writing

	switch {
	case result.Outcome == EditApplied && len(w.Versions) == 0:
		return c.printEdited(w, "phpini.edit_saved")
	case result.Outcome == EditApplied:
		return c.printEdited(w, c.texts.Plural("phpini.edit_applied", len(w.Versions)), len(w.Versions))
	case result.Outcome == EditUnchanged && len(w.Versions) > 0:
		return c.printEdited(w, "phpini.edit_unchanged_written")
	}

	// An unchanged edit that regenerated nothing may still have a damaged
	// version to tell of. A declined one carries no notice.
	if err := c.warnWriting(w); err != nil {
		return err
	}

	return c.out.Done("phpini.edit_" + string(result.Outcome))
}

// printEdited prints the php.ini of each version that the edit regenerated,
// its warnings, the block of key when every one of them got its new text, and
// the backups of those that were edited by hand.
func (c commands) printEdited(w Writing, key string, args ...any) error {
	for _, version := range w.Versions {
		if err := c.out.Leader(c.iniLeader(version)); err != nil {
			return err
		}
	}

	if err := c.warnWriting(w); err != nil {
		return err
	}

	if !slices.ContainsFunc(w.Versions, func(version RegeneratedVersion) bool { return !version.Written }) {
		if err := c.out.Done(key, args...); err != nil {
			return err
		}
	}

	return PrintBackups(c.out, w.BackupNames())
}

// consoleDialogue is the Dialogue of phpv ini edit: its questions go
// through the console.
type consoleDialogue struct {
	commands
}

// Interactive reports whether a question reaches the user.
func (d consoleDialogue) Interactive() bool {
	return d.out.Interactive()
}

// Opening says which of your settings open, and where: in Notepad, or in the
// text editor that waits.
func (d consoleDialogue) Opening(version string, editor Editor) error {
	key := "phpini.edit_opening_notepad"
	if editor.Waits() {
		key = "phpini.edit_opening_editor"
	}

	if version == "" {
		return d.out.Info(key + "_every")
	}

	return d.out.Info(key+"_only", version)
}

// Saved asks whether the user saved the copy.
func (d consoleDialogue) Saved() (bool, error) {
	return d.out.Ask("phpini.edit_apply")
}

// Checked prints the step that checked the copy: done, or failed when it
// has a problem.
func (d consoleDialogue) Checked(problem error) error {
	state := console.Done()
	if problem != nil {
		state = console.Failed()
	}

	return d.out.Leader(console.Leader{Label: console.Text{Key: "phpini.edit_step_check"}, State: state})
}

// Again says why the copy cannot be applied, and asks whether to open it
// again. Where no question reaches the user it says nothing: the error
// that stops the command says it.
func (d consoleDialogue) Again(problem error) (bool, error) {
	if !d.out.Interactive() {
		return false, nil
	}

	if err := d.out.Explain(problem, ErrorTable()); err != nil {
		return false, err
	}

	return d.out.Ask("phpini.edit_again")
}
