package phpini

// printEdit prints how an edit ended: what it changed, when it applied the
// copy, and otherwise that nothing was written.
func (c commands) printEdit(result EditResult) error {
	if result.Outcome == EditApplied {
		return c.printWriting(result.Writing)
	}

	return c.out.Print(c.texts.Text("phpini.edit_"+string(result.Outcome)), result.Writing)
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
