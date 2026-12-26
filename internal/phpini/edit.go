package phpini

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/joalvm/phpv/internal/platform"
)

// emptyLayerText is the copy of a layer file that does not exist: the two
// tables and nothing else.
const emptyLayerText = "[extensions]\n\n[settings]\n"

// Editor opens a text editor on a file. platform.Editor is the real one.
type Editor interface {
	// Waits reports whether Open returns only when the user is done with
	// the file, as the program of EDITOR does. Notepad does not: Edit
	// then asks the user whether the copy is saved.
	Waits() bool
	// Open starts the text editor on the file at path.
	Open(ctx context.Context, path string) error
}

// Dialogue is how Edit talks to the user. The command implements it with
// the console, so the use case never prints or asks.
type Dialogue interface {
	// Interactive reports whether a question reaches the user. It is false
	// with --yes, with --json and without a terminal on stdin.
	Interactive() bool
	// Opening says that the copy of the layer of version, or of the global
	// layer when version is "", opens in editor. Edit calls it once, before
	// the first round.
	Opening(version string, editor Editor) error
	// Saved asks whether the user saved the copy in a text editor that
	// does not wait, so Edit can apply it.
	Saved() (bool, error)
	// Checked says whether the saved copy passed every check that comes
	// before anything is written: problem is nil when it did. Edit does
	// not call it for a copy left as it was, nor when something else than
	// the copy stops it.
	Checked(problem error) error
	// Again shows why the copy cannot be applied and asks whether to open
	// it again. It answers no when no question reaches the user.
	Again(problem error) (bool, error)
}

// EditRequest asks to edit one layer through a copy in a text editor.
type EditRequest struct {
	// Version is the minor version whose layer is edited, or "" for the
	// global layer.
	Version string
	// Force overwrites a php.ini that was edited by hand.
	Force bool
	// Dialogue is how Edit asks the user what only the user can say.
	Dialogue Dialogue
}

// EditOutcome is how an edit ended.
type EditOutcome string

const (
	// EditApplied is a copy that became the layer, and its php.ini files.
	EditApplied EditOutcome = "applied"
	// EditUnchanged is a copy left as it was, so the layer was not written.
	// Each php.ini that the layers render differently, or that a version
	// lacks, is still regenerated, as it is for a command that changes
	// nothing.
	EditUnchanged EditOutcome = "unchanged"
	// EditDeclined is a copy that the user chose not to apply, so nothing
	// was written.
	EditDeclined EditOutcome = "declined"
)

// EditResult is what Edit did: how it ended, and the Writing that the
// command prints.
type EditResult struct {
	// Outcome is how the edit ended.
	Outcome EditOutcome
	// Writing is what the edit changed. It has no change unless the Outcome
	// is EditApplied, and no notice and no version unless the Outcome is
	// EditApplied or EditUnchanged.
	Writing Writing
	// Kept is the path of the copy that holds what the user wrote, when an
	// error stopped the edit before that became the layer, and "" otherwise.
	Kept string
}

// replaceText is the edit that makes the saved copy the text of the
// layer, comments and order included.
type replaceText []byte

func (r replaceText) edit(string, []byte) ([]byte, error) {
	return r, nil
}

// editCopy is the copy of a layer that the user edits.
type editCopy struct {
	// file is the copy, in a folder of its own named like the layer file.
	file string
	// start is the text the copy started from, and base what it said.
	start []byte
	base  Layer
}

// Edit gives the user a copy of a layer in a text editor, and applies it
// with every step of Writing safely: a copy that breaks a rule of the
// layer format, or that stops PHP, changes nothing, and Edit asks whether
// to open it again. A copy left as it was does not write the layer: like a
// command that changes nothing, it only regenerates the php.ini that the
// layers render differently, or that a version lacks.
//
// The copy lives in a folder of the system's temporary folder, named like
// the layer file, and Edit removes the folder before it returns, unless an
// error stops it with text of the user that no layer holds: then the copy
// stays, and the result names it beside the error. Edit takes the lock of
// the phpv folder before the editor opens and holds it until it returns,
// through every round. It checks the version, the hand edits of php.ini,
// the read-only files and the other layers first, so the user does not
// write what cannot be applied.
//
// A text editor that does not wait, like Notepad, needs a user who can say
// when the copy is saved: without one, Edit returns platform.ErrNoEditor
// before it opens anything.
func (s *Service) Edit(ctx context.Context, req EditRequest) (EditResult, error) {
	if !s.editor.Waits() && !req.Dialogue.Interactive() {
		return EditResult{}, platform.ErrNoEditor
	}

	return withLock(ctx, s, func() (EditResult, error) {
		result, err := s.edit(ctx, req)
		if result.Outcome == EditDeclined {
			return result, err
		}

		result.Writing, err = s.noteDamaged(result.Writing, err)

		return result, err
	})
}

// edit is Edit with the lock held.
func (s *Service) edit(ctx context.Context, req EditRequest) (EditResult, error) {
	path, versions, err := s.target(req.Version)
	if err != nil {
		return EditResult{}, err
	}

	if err := s.checkEdit(req, path, versions); err != nil {
		return EditResult{}, err
	}

	start, err := startingText(path, req.Version, len(versions))
	if err != nil {
		return EditResult{}, err
	}

	return withTempFolder(func(dir string) (EditResult, error) {
		file := filepath.Join(dir, filepath.Base(path))
		if err := os.WriteFile(file, start, 0o600); err != nil {
			return EditResult{}, fmt.Errorf("write the copy %s: %w", file, err)
		}

		// A layer that cannot be read is edited to be repaired: it says
		// nothing, so every key of the repaired copy is a change.
		base, _ := parseLayer(path, start)

		c := editCopy{file: file, start: start, base: base}

		result, err := s.editRounds(ctx, req, c)
		if err != nil && result.Outcome != EditApplied && c.changed() {
			result.Kept = file
		}

		return result, err
	})
}

// checkEdit returns the error that would stop the apply of any copy of the
// layer at path, which the php.ini of versions take: a php.ini edited by
// hand, unless req forces it, a read-only file, or another layer that phpv
// cannot read.
func (s *Service) checkEdit(req EditRequest, path string, versions []build) error {
	if !req.Force {
		if err := checkHandEdits(versions); err != nil {
			return err
		}
	}

	if err := checkReadOnly([]string{path}, versions); err != nil {
		return err
	}

	return s.checkOtherLayers(path, versions)
}

// checkOtherLayers returns the error of the first layer that phpv cannot
// read among those that the php.ini of versions take, the global one and
// the one of each, except the layer at path, which the edit may repair.
func (s *Service) checkOtherLayers(path string, versions []build) error {
	paths := []string{s.home.GlobalLayerPath()}

	for _, b := range versions {
		layer, err := s.home.LayerPath(b.minor)
		if err != nil {
			return err
		}

		paths = append(paths, layer)
	}

	for _, other := range paths {
		if other == path {
			continue
		}

		if _, err := ReadLayer(other); err != nil {
			return err
		}
	}

	return nil
}

// changed reports whether the copy holds another text than the one it
// started from. A copy that cannot be read may hold one.
func (c editCopy) changed() bool {
	text, err := os.ReadFile(c.file)

	return err != nil || !bytes.Equal(text, c.start)
}

// withTempFolder runs work with a new folder in the system's temporary
// folder. It stays outside the phpv folder, whose cleanup at each write
// removes the entries that start with .tmp-. It removes the folder when
// work returns, unless the result keeps the copy that it holds.
func withTempFolder(work func(dir string) (EditResult, error)) (EditResult, error) {
	dir, err := os.MkdirTemp("", "phpv-edit-")
	if err != nil {
		return EditResult{}, fmt.Errorf("create a folder for the copy of the layer: %w", err)
	}

	result, err := work(dir)
	if result.Kept != "" {
		return result, err
	}

	// The layer is written by now, so a folder that a program still holds, as
	// one that the text editor started, fails nothing: it is left where
	// Windows keeps what is temporary.
	_ = os.RemoveAll(dir)

	return result, err
}

// startingText returns the text that a copy of the layer file at path
// starts from: the file, byte for byte; for a file that does not exist,
// the first global layer when it is the global layer of a phpv with no
// version installed, as install writes it, and the two empty tables
// otherwise.
func startingText(path, version string, installed int) ([]byte, error) {
	text, err := os.ReadFile(path)

	switch {
	case errors.Is(err, fs.ErrNotExist) && version == "" && installed == 0:
		return []byte(firstGlobalLayer), nil
	case errors.Is(err, fs.ErrNotExist):
		return []byte(emptyLayerText), nil
	case err != nil:
		return nil, fmt.Errorf("read the layer %s: %w", path, err)
	}

	return text, nil
}

// editRounds opens the copy, round after round, until the user is done:
// a round ends the edit, or finds a problem that the user may fix.
func (s *Service) editRounds(ctx context.Context, req EditRequest, c editCopy) (EditResult, error) {
	if err := req.Dialogue.Opening(req.Version, s.editor); err != nil {
		return EditResult{}, err
	}

	for {
		round, err := s.editRound(ctx, req, c)
		if err != nil {
			return round.result, err
		}

		if round.problem == nil {
			return round.result, nil
		}

		if err := req.Dialogue.Checked(round.problem); err != nil {
			return EditResult{}, err
		}

		again, err := req.Dialogue.Again(round.problem)
		if err != nil {
			return EditResult{}, err
		}

		if !again {
			return EditResult{}, round.problem
		}
	}
}

// roundOutcome is the outcome of one round: how the edit ended, or the
// problem of the copy, a *LayerError, a *MissingDLLError or a *CheckError,
// which the user may fix.
type roundOutcome struct {
	result  EditResult
	problem error
}

// problemOutcome is the outcome of a round whose copy has a problem that
// the user may fix: it is not an error of the edit, which goes on.
func problemOutcome(problem error) (roundOutcome, error) {
	return roundOutcome{problem: problem}, nil
}

// editRound opens the copy once and reads what the user left.
func (s *Service) editRound(ctx context.Context, req EditRequest, c editCopy) (roundOutcome, error) {
	if err := s.editor.Open(ctx, c.file); err != nil {
		return roundOutcome{}, err
	}

	if !s.editor.Waits() {
		saved, err := req.Dialogue.Saved()
		if err != nil {
			return roundOutcome{}, err
		}

		if !saved {
			return roundOutcome{result: EditResult{Outcome: EditDeclined, Writing: newWriting(req.Version)}}, nil
		}
	}

	text, err := os.ReadFile(c.file)
	if err != nil {
		return roundOutcome{}, fmt.Errorf("read the copy %s: %w", c.file, err)
	}

	if bytes.Equal(text, c.start) {
		return s.leftAsItWas(ctx, req)
	}

	layer, err := parseLayer(c.file, text)
	if err != nil {
		return problemOutcome(err)
	}

	return s.applyCopy(ctx, req, c, text, layer)
}

// applyCopy makes text, the saved copy, the layer, with every step of
// Writing safely. PHP that does not start with the new php.ini, and an
// extension that the copy turns on for its own version when the version
// lacks its DLL, are problems of the copy; every other error stops the
// edit. An edit that wrote nothing returns no result: only a failed rename
// leaves the layer written.
func (s *Service) applyCopy(ctx context.Context, req EditRequest, c editCopy, text []byte, layer Layer) (roundOutcome, error) {
	change := Change{Version: req.Version, Edits: []Edit{replaceText(text)}}

	// The copy passed its checks once nothing is left to do but write.
	passed := func() error { return req.Dialogue.Checked(nil) }

	applied, err := s.applyThen(ctx, []Change{change}, ApplyOptions{Force: req.Force}, passed)
	if isCopyProblem(err, req.Version) {
		return problemOutcome(err)
	}

	if failedWithoutWriting(err) {
		return roundOutcome{}, err
	}

	writing := newWriting(req.Version)
	writing.Changed = diffLayers(c.base, layer)
	writing.addVersions(applied)

	return roundOutcome{result: EditResult{Outcome: EditApplied, Writing: writing}}, err
}

// failedWithoutWriting reports whether err, which a write of php.ini files
// gave, is an error that left the layer and every php.ini as they were:
// only a failed rename leaves something written.
func failedWithoutWriting(err error) bool {
	if err == nil {
		return false
	}

	_, renamed := errors.AsType[*RenameError](err)

	return !renamed
}

// isCopyProblem reports whether err, which applying the copy of the layer
// of version gave, is a problem that the user may fix in the copy: PHP
// that does not start, or a DLL that the version lacks for an extension
// that its own layer turns on. The global layer never gives the second: it
// skips what a version lacks, so a missing DLL belongs to another layer.
func isCopyProblem(err error, version string) bool {
	if _, startup := errors.AsType[*CheckError](err); startup {
		return true
	}

	missing, ok := errors.AsType[*MissingDLLError](err)

	return ok && version != "" && missing.Version == version
}
