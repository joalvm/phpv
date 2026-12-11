package phpini

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
	"strings"
)

// ExtensionState is what a layer says of an extension.
type ExtensionState string

const (
	// ExtensionOn turns the extension on.
	ExtensionOn ExtensionState = "on"
	// ExtensionOff turns it off.
	ExtensionOff ExtensionState = "off"
	// ExtensionInherit takes it out of the layer, so it inherits from a
	// weaker layer.
	ExtensionInherit ExtensionState = "inherit"
)

// ExtensionRequest asks to put extensions in one state in one layer.
type ExtensionRequest struct {
	// Version is the minor version whose layer changes, or "" for the
	// global layer.
	Version string
	// Names are the extensions, like gd. Their case does not matter.
	Names []string
	// State is what the layer should say of each of them.
	State ExtensionState
	// Force overwrites a php.ini that was edited by hand.
	Force bool
}

// SetExtensions puts the extensions of req in its state in its layer, and
// regenerates the php.ini of every version the layer reaches, in one
// change: the names that the layer already says that way are left out, and
// when every name is, the layer is not written, and only the php.ini that
// the layers render differently, or that a version lacks, are regenerated.
// It holds the lock of the phpv folder from the first read of the layer to
// the last write.
//
// Turning an extension on, while a version is installed, needs a DLL for
// it in some installed version, or SetExtensions returns an
// *UnknownExtensionError. With no version installed, any name is
// written. For the layer of a version, ApplyChanges refuses an extension that
// version lacks with a *MissingDLLError, while turning one off still
// writes, with a notice.
//
// A failed rename returns the Writing, with Written false for the versions
// that kept their old php.ini, and the *RenameError.
func (s *Service) SetExtensions(ctx context.Context, req ExtensionRequest) (Writing, error) {
	names, err := extensionNames(req.Names)
	if err != nil {
		return Writing{}, err
	}

	return withLock(ctx, s, func() (Writing, error) { return s.setExtensions(ctx, req, names) })
}

// extensionNames returns raw as extension names: each one in lowercase,
// once, in the order given. A name that breaks the name rule is a
// *NameError.
func extensionNames(raw []string) ([]string, error) {
	names := make([]string, 0, len(raw))

	for _, name := range raw {
		if !namePattern.MatchString(name) {
			return nil, &NameError{Name: name}
		}

		if lower := strings.ToLower(name); !slices.Contains(names, lower) {
			names = append(names, lower)
		}
	}

	return names, nil
}

// setExtensions is SetExtensions with the lock held and the names checked.
func (s *Service) setExtensions(ctx context.Context, req ExtensionRequest, names []string) (Writing, error) {
	path, targets, err := s.target(req.Version)
	if err != nil {
		return Writing{}, err
	}

	writing, edits, err := s.planExtensions(req, names, path)
	if err != nil {
		return writing, err
	}

	if len(edits) == 0 {
		return s.refreshed(ctx, writing, req.Version, req.Force)
	}

	if req.State == ExtensionOff && req.Version != "" {
		if writing.Notices, err = missingDLLNotices(targets[0], writing.Changed); err != nil {
			return Writing{}, err
		}
	}

	result, err := s.apply(ctx, []Change{{Version: req.Version, Edits: edits}}, ApplyOptions{Force: req.Force})
	writing.addVersions(result)

	return writing, err
}

// planExtensions returns the Writing that tells which names change and
// which the layer at path already says, and the edits that make the
// changes. It is where the first global layer takes effect: a change to
// the global layer, with no version installed, starts from it and writes
// it first.
func (s *Service) planExtensions(req ExtensionRequest, names []string, path string) (Writing, []Edit, error) {
	installed, err := s.home.Installed()
	if err != nil {
		return Writing{}, nil, err
	}

	if req.State == ExtensionOn {
		if err := s.checkKnown(names, installed); err != nil {
			return Writing{}, nil, err
		}
	}

	layer, unwritten, err := startingLayer(path, req.Version, len(installed))
	if err != nil {
		return Writing{}, nil, err
	}

	writing, edits := diffExtensions(layer, req, names)

	if unwritten && len(edits) > 0 {
		if _, err := s.EnsureGlobalLayer(); err != nil {
			return Writing{}, nil, err
		}
	}

	return writing, edits, nil
}

// diffExtensions returns the Writing that sorts names into those that
// change and those that layer already says, and the edits of the first.
func diffExtensions(layer Layer, req ExtensionRequest, names []string) (Writing, []Edit) {
	writing := newWriting(req.Version)
	edits := make([]Edit, 0, len(names))

	for _, name := range names {
		if saysState(layer, name, req.State) {
			writing.Unchanged = append(writing.Unchanged, name)

			continue
		}

		writing.Changed = append(writing.Changed, ChangedName{Kind: KindExtension, Name: name, Value: new(string(req.State))})
		edits = append(edits, req.State.edit(name))
	}

	return writing, edits
}

// startingLayer returns the layer at path that a change starts from, and
// whether it is the first global layer, which the file at path lacks and
// the change must write. Only a change to the global layer, with version
// empty, of a phpv with no version installed starts from it.
func startingLayer(path, version string, installed int) (Layer, bool, error) {
	if version == "" && installed == 0 {
		if _, err := os.Lstat(path); errors.Is(err, fs.ErrNotExist) {
			layer, err := parseLayer(path, []byte(firstGlobalLayer))

			return layer, err == nil, err
		}
	}

	layer, err := ReadLayer(path)

	return layer, false, err
}

// checkKnown returns an *UnknownExtensionError for the first of names that
// no installed version has a DLL for. With no version installed it knows
// no DLL, so it accepts every name.
func (s *Service) checkKnown(names, installed []string) error {
	if len(installed) == 0 {
		return nil
	}

	builds, err := s.folders(installed)
	if err != nil {
		return err
	}

	known := map[string]bool{}

	for _, b := range builds {
		dlls, err := readDLLs(b.extDir())
		if err != nil {
			return err
		}

		for name := range dlls {
			known[name] = true
		}
	}

	for _, name := range names {
		if !known[name] {
			return &UnknownExtensionError{Name: name}
		}
	}

	return nil
}

// saysState reports whether layer already says state of the extension
// name.
func saysState(layer Layer, name string, state ExtensionState) bool {
	on, present := layer.Extensions[name]

	switch state {
	case ExtensionOn:
		return present && on
	case ExtensionOff:
		return present && !on
	case ExtensionInherit:
		return !present
	}

	return false
}

// edit returns the edit that puts the extension name in state: a state
// that is not on or off leaves the name out of the layer.
func (state ExtensionState) edit(name string) Edit {
	switch state {
	case ExtensionOn:
		return SetExtension{Name: name, On: true}
	case ExtensionOff:
		return SetExtension{Name: name, On: false}
	case ExtensionInherit:
	}

	return RemoveExtension{Name: name}
}

// missingDLLNotices returns a dll_missing notice for each of changed that
// the build b lacks a DLL for.
func missingDLLNotices(b build, changed []ChangedName) ([]Notice, error) {
	dlls, err := readDLLs(b.extDir())
	if err != nil {
		return nil, err
	}

	notices := []Notice{}

	for _, name := range changed {
		if _, present := dlls[name.Name]; !present {
			notices = append(notices, Notice{Code: NoticeDLLMissing, Name: name.Name, Version: b.minor})
		}
	}

	return notices, nil
}
