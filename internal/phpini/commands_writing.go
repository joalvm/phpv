package phpini

import (
	"context"
	"errors"
	"time"

	"github.com/joalvm/phpv/internal/console"
)

// printAfter runs a writing command and prints what it did, or returns the
// error that stopped it, with nothing printed. A failed rename is the one
// error that prints first: the php.ini that got its new text and the one that
// did not are the report, and the error follows it.
func (c commands) printAfter(ctx context.Context, write func(context.Context) (Writing, error)) error {
	writing, err := write(ctx)

	switch {
	case err == nil:
		return c.printWritingOf(writing)
	case renamed(err):
		if printErr := c.printWriting(writing); printErr != nil {
			return printErr
		}
	}

	return err
}

// renamed reports whether err is the failure of a rename, which leaves the
// result of the command worth printing.
func renamed(err error) bool {
	_, ok := errors.AsType[*RenameError](err)

	return ok
}

// printWritingOf prints what a writing command did, and w as its document
// with --json.
func (c commands) printWritingOf(w Writing) error {
	if err := c.printWriting(w); err != nil {
		return err
	}

	return c.out.Document(w)
}

// printWriting prints what a writing command did: the versions that it
// changes, each name that changed or stayed as it was, each php.ini that it
// regenerated, and last, each skipped extension and each notice.
func (c commands) printWriting(w Writing) error {
	if err := c.printChanging(w.Layer); err != nil {
		return err
	}

	return c.printChanges(w)
}

// printChanging says which versions a command changes, by the layer it
// writes: the global layer reaches every version.
func (c commands) printChanging(layer string) error {
	if layer == globalLayerName {
		return c.out.Info("phpini.changing_every")
	}

	return c.out.Info("phpini.changing_only", layer)
}

// printChanges prints each name that w changed or left as it was, each
// php.ini that it regenerated, and then its warnings.
func (c commands) printChanges(w Writing) error {
	for _, changed := range w.Changed {
		if err := c.out.Leader(c.changeLeader(changed)); err != nil {
			return err
		}
	}

	for _, name := range w.Unchanged {
		if err := c.out.Leader(console.Leader{Label: console.Value(name), State: console.AlreadySo()}); err != nil {
			return err
		}
	}

	for _, version := range w.Versions {
		line := c.iniNotWritten(version.Version)
		if version.Written {
			line = c.iniWritten(version.Version, version.Took)
		}

		if err := c.out.Leader(line); err != nil {
			return err
		}
	}

	return c.warnWriting(w)
}

// changeLeader returns the leader line of a name that a layer now says
// differently: an extension with what it became, a directive with the value
// it had and the one it has.
func (c commands) changeLeader(changed ChangedName) console.Leader {
	line := console.Leader{Label: console.Value(changed.Name)}

	if changed.Kind == KindExtension {
		line.State = extensionStateOf(ExtensionState(*changed.Value))

		return line
	}

	line.Datum = []console.Piece{c.valueMoved(changed.Old, changed.Value)}

	line.State = console.Done()
	if changed.Value == nil {
		line.State = console.Inherits()
	}

	return line
}

// extensionStateOf returns the state that a leader line says of an extension
// that a layer now turns on, turns off or leaves to the layer below.
func extensionStateOf(state ExtensionState) console.State {
	switch state {
	case ExtensionOn:
		return console.TurnedOn()
	case ExtensionOff:
		return console.TurnedOff()
	case ExtensionInherit:
	}

	return console.Inherits()
}

// valueMoved returns the datum of a directive that changed: the value that
// its layer had, if it had one, and the one it has now, or · when it has
// none and so inherits.
func (c commands) valueMoved(old, now *string) console.Piece {
	after := c.texts.Text("phpini.cell_inherit")
	if now != nil {
		after = shownValue(*now)
	}

	if old == nil {
		return console.Piece{Text: console.Value(after), Tone: console.TonePlain}
	}

	return console.Plain("phpini.value_moved", shownValue(*old), after)
}

// shownValue returns value as the user reads it: the empty value is "".
func shownValue(value string) string {
	if value == "" {
		return `""`
	}

	return value
}

// iniWritten returns the leader line of the php.ini of a version that a
// command regenerated: how long PHP took to start with it.
func (c commands) iniWritten(version string, took time.Duration) console.Leader {
	return console.Leader{
		Label: console.Text{Key: "phpini.ini_label", Args: []any{version}},
		Datum: []console.Piece{console.Faint("console.value", c.out.Elapsed(took))},
		State: console.Done(),
	}
}

// iniNotWritten returns the leader line of the php.ini of a version that a
// command could not write, because its rename failed.
func (c commands) iniNotWritten(version string) console.Leader {
	return console.Leader{Label: console.Text{Key: "phpini.ini_label", Args: []any{version}}, State: console.NotWritten()}
}

// warnWriting prints a warning for each extension that a version skipped
// and for each notice of w.
func (c commands) warnWriting(w Writing) error {
	for _, version := range w.Versions {
		for _, extension := range version.Skipped {
			if err := c.out.Warning("phpini.notice_skipped", version.Version, extension, extension); err != nil {
				return err
			}
		}
	}

	for _, notice := range w.Notices {
		if err := c.warnNotice(notice); err != nil {
			return err
		}
	}

	return nil
}

// warnNotice prints notice as a warning. A notice of an unknown directive
// names only the directive; the others name the version first.
func (c commands) warnNotice(notice Notice) error {
	key := "phpini.notice_" + notice.Code

	if notice.Code == NoticeDirectiveUnknown {
		return c.out.Warning(key, notice.Name)
	}

	return c.out.Warning(key, notice.Version, notice.Name)
}
