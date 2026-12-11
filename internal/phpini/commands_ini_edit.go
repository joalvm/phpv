package phpini

// printEdit prints how an edit ended: what it changed, when it applied the
// copy; when the copy did not change, that the layer was not written and
// the versions that were regenerated all the same; and otherwise that
// nothing was written.
func (c commands) printEdit(result EditResult) error {
	w := result.Writing

	switch {
	case result.Outcome == EditApplied:
		return c.printWriting(w)
	case result.Outcome == EditUnchanged && len(w.Versions) > 0:
		lines := append([]string{c.texts.Text("phpini.edit_unchanged_layer")}, c.writingLines(w)...)

		return c.printResult(lines, w)
	}

	return c.out.Print(c.texts.Text("phpini.edit_"+string(result.Outcome)), w)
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

// Saved asks whether the user saved the copy.
func (d consoleDialogue) Saved() (bool, error) {
	return d.out.Ask(d.texts.Text("phpini.edit_apply"))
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

	return d.out.Ask(d.texts.Text("phpini.edit_again"))
}
