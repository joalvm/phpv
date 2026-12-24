package phpini

import (
	"context"
	"errors"
	"slices"

	"github.com/joalvm/phpv/internal/console"
)

// work is how a writing command says what it does: the text that opens it,
// whose key ends in _every for the global layer and in _only for the layer of
// a version, and the state of a name that was already as it asks.
type work struct {
	opening string
	already console.State
}

// changing is the work of a command that changes a layer in any way.
func changing() work {
	return work{opening: "phpini.changing", already: console.AlreadySo()}
}

// workOf returns the work of a command that puts extensions in state.
func workOf(state ExtensionState) work {
	switch state {
	case ExtensionOn:
		return work{opening: "phpini.turning_on", already: console.AlreadyActive()}
	case ExtensionOff:
		return work{opening: "phpini.turning_off", already: console.AlreadySo()}
	case ExtensionInherit:
	}

	return changing()
}

// printAfter runs a writing command and prints what it did.
func (c commands) printAfter(ctx context.Context, w work, write func(context.Context) (Writing, error)) error {
	writing, err := write(ctx)
	DiagnoseVersions(c.out, err, writing.Versions)

	return c.report(err, writing, func() error { return c.printWriting(w, writing) })
}

// report prints what a writing command did with show, and then document, or
// returns err, the error that stopped it, with nothing printed. A failed
// rename is the one error that prints first: the php.ini that got its new
// text and the one that did not are the report. The error follows it in text,
// and is inside the document with --json.
func (c commands) report(err error, document any, show func() error) error {
	if err != nil && !renamed(err) {
		return err
	}

	if showErr := show(); showErr != nil {
		return showErr
	}

	if err != nil {
		return c.out.Incomplete(document, err)
	}

	return c.out.Document(document)
}

// renamed reports whether err is the failure of a rename, which leaves the
// result of the command worth printing.
func renamed(err error) bool {
	_, ok := errors.AsType[*RenameError](err)

	return ok
}

// DiagnoseVersions gives each of versions that err, the error of the command,
// says kept its old php.ini the error that its document carries, in the
// language of out. It changes versions in place.
func DiagnoseVersions(out *console.Console, err error, versions []RegeneratedVersion) {
	failures := keptFailures(out, err)
	for i, version := range versions {
		versions[i].Error = failures[version.Version]
	}
}

// DiagnoseImported is DiagnoseVersions for the versions that an import or a
// migration wrote.
func DiagnoseImported(out *console.Console, err error, versions []ImportedVersion) {
	failures := keptFailures(out, err)
	for i, version := range versions {
		versions[i].Error = failures[version.Version]
	}
}

// keptFailures returns, by minor version, the error of each version that the
// *RenameError in err names, worded for that version alone. It is empty when
// err holds none.
func keptFailures(out *console.Console, err error) map[string]*console.Failure {
	failures := map[string]*console.Failure{}

	renameErr, ok := errors.AsType[*RenameError](err)
	if !ok {
		return failures
	}

	for _, minor := range renameErr.Versions {
		failure := out.Diagnose(&RenameError{Versions: []string{minor}}, ErrorTable())
		failures[minor] = &failure
	}

	return failures
}

// printWriting prints what a writing command did: which versions its work
// reaches, each name that changed or stayed as it was, each php.ini that it
// regenerated, and last, each skipped extension and each notice.
func (c commands) printWriting(w work, writing Writing) error {
	if err := c.printOpening(w, writing.Layer); err != nil {
		return err
	}

	return c.printChanges(writing, w.already)
}

// printOpening says which versions the work of a command reaches, by the layer
// it writes: the global layer reaches every version.
func (c commands) printOpening(w work, layer string) error {
	if layer == globalLayerName {
		return c.out.Info(w.opening + "_every")
	}

	return c.out.Info(w.opening+"_only", layer)
}

// printChanges prints each name that w changed, or that was already as the
// command asks, each php.ini that it regenerated, and then its warnings.
func (c commands) printChanges(w Writing, already console.State) error {
	for _, changed := range w.Changed {
		if err := c.out.Leader(c.changeLeader(changed)); err != nil {
			return err
		}
	}

	for _, name := range w.Unchanged {
		if err := c.out.Leader(console.Leader{Label: console.Value(name), State: already}); err != nil {
			return err
		}
	}

	for _, version := range w.Versions {
		if err := c.out.Leader(c.iniLeader(version)); err != nil {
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

	line.Datum = c.valueMoved(changed.Old, changed.Value)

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
func (c commands) valueMoved(old, now *string) []console.Piece {
	before, after := "", c.texts.Text("phpini.cell_inherit")
	if now != nil {
		after = shownValue(*now)
	}

	if old != nil {
		before = shownValue(*old)
	}

	return console.Moved(before, after)
}

// shownValue returns value as the user reads it: the empty value is "".
func shownValue(value string) string {
	if value == "" {
		return `""`
	}

	return value
}

// iniLeader returns the leader line of the php.ini of a version that a
// command regenerated: how long PHP took to start with it, or, when its
// rename failed, that it was not written.
func (c commands) iniLeader(version RegeneratedVersion) console.Leader {
	line := console.Leader{Label: console.Text{Key: "phpini.ini_label", Args: []any{version.Version}}, State: console.NotWritten()}

	if version.Written {
		line.Datum = []console.Piece{console.Faint("console.value", c.out.Elapsed(version.Took))}
		line.State = console.Done()
	}

	return line
}

// warnWriting prints a warning for each extension that a version of w skips,
// once, and then one for each other notice.
func (c commands) warnWriting(w Writing) error {
	skipped, others := splitSkipped(w)

	for _, notice := range skipped {
		if err := c.out.Warning("phpini.notice_skipped", notice.Version, notice.Name, notice.Name); err != nil {
			return err
		}
	}

	return c.warnNotices(others)
}

// splitSkipped returns, once each, the extensions that a version skips, which
// the dll_missing notices of a change to the global layer and the versions of
// w say, and the rest of the notices.
func splitSkipped(w Writing) (skipped, others []Notice) {
	for _, notice := range w.Notices {
		if notice.Code == NoticeDLLMissing && w.Layer == globalLayerName {
			skipped = append(skipped, notice)
		} else {
			others = append(others, notice)
		}
	}

	for _, version := range w.Versions {
		for _, name := range version.Skipped {
			notice := Notice{Code: NoticeDLLMissing, Name: name, Version: version.Version}
			if !slices.Contains(skipped, notice) {
				skipped = append(skipped, notice)
			}
		}
	}

	return skipped, others
}

// warnNotices prints a warning for each of notices, and at the end one for
// all the versions whose php.ini is late.
func (c commands) warnNotices(notices []Notice) error {
	for _, notice := range notices {
		if notice.Code == NoticeIniStale {
			continue
		}

		if err := c.warnNotice(notice); err != nil {
			return err
		}
	}

	return WarnStale(c.out, notices)
}

// warnNotice prints notice as a warning. A notice of an unknown directive
// names only the directive; the others name the version first.
func (c commands) warnNotice(notice Notice) error {
	key := "phpini.notice_" + notice.Code

	switch notice.Code {
	case NoticeVersionDamaged:
		return WarnDamaged(c.out, notice.Version)
	case NoticeDirectiveUnknown:
		return c.out.Warning(key, notice.Name)
	}

	return c.out.Warning(key, notice.Version, notice.Name)
}
