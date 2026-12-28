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
// written. A version that neither has its DLL nor builds it in has a
// dll_missing notice in a change to the global layer, whether or not the
// layer changes. For the layer of a version, SetExtensions refuses such an
// extension with a *MissingDLLError and writes nothing, also when the
// settings turn it on already, while turning one off still writes, with a
// notice.
//
// The layer of a version holds only what differs from the global layer. A
// name that the version already has as asked, by its own key or by the
// global layer, is left as it is. Any other name loses its key in the
// layer of the version when the global layer gives the asked state, which
// is on when it says true and off otherwise, and gets the key when it does
// not. Either way the name is changed, and its value is the asked state.
//
// A version that builds an extension in always loads it. A name that every
// version the layer reaches builds in is left out as already on, and turning
// it off is a *BuiltInError. Turning off in the global layer a name that some
// of them build in has a built_in notice for each of those. Running the PHP
// of each version for this, a PHP that does not run is a *PHPError.
//
// A failed rename returns the Writing, with Written false for the versions
// that kept their old php.ini, and the *RenameError.
func (s *Service) SetExtensions(ctx context.Context, req ExtensionRequest) (Writing, error) {
	names, err := extensionNames(req.Names)
	if err != nil {
		return Writing{}, err
	}

	return withLock(ctx, s, func() (Writing, error) { return s.noteDamaged(s.setExtensions(ctx, req, names)) })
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
	writing, _, err := s.writeExtensions(ctx, req, names, ApplyOptions{Force: req.Force})

	return writing, err
}

// writeExtensions is setExtensions that applies its edits with opts, and
// returns too the extensions that opts.LeaveNotLoaded kept out, which the
// Writing does not count as changed. The list is empty, never nil.
func (s *Service) writeExtensions(
	ctx context.Context, req ExtensionRequest, names []string, opts ApplyOptions,
) (Writing, []NotLoadedExtension, error) {
	none := []NotLoadedExtension{}

	path, targets, err := s.target(req.Version)
	if err != nil {
		return Writing{}, none, err
	}

	plan, err := s.planExtensions(ctx, req, names, path, targets)
	if err != nil {
		return Writing{}, none, err
	}

	writing := plan.writing
	if writing.Notices, err = extensionNotices(ctx, req, names, targets, plan); err != nil {
		return Writing{}, none, err
	}

	if len(plan.edits) == 0 {
		writing, err = s.refreshed(ctx, writing, req.Version, req.Force)

		return writing, none, err
	}

	result, err := s.applyLoading(ctx, []Change{{Version: req.Version, Edits: plan.edits}}, opts)
	writing.addVersions(result)
	writing.Changed = slices.DeleteFunc(writing.Changed, func(c ChangedName) bool { return isLeft(result.NotLoaded, c.Name) })

	return writing, append(none, result.NotLoaded...), err
}

// extensionPlan is what a change of extensions writes: the Writing that
// tells which names change and which the layer already says, the edits that
// make the changes, and what the versions that the layer reaches build in.
type extensionPlan struct {
	writing Writing
	edits   []Edit
	in      builtIns
}

// planExtensions returns the plan of req for the layer at path, which
// reaches targets. It is where the first global layer takes effect: a
// change to the global layer, with no version installed, starts from it and
// writes it first.
func (s *Service) planExtensions(ctx context.Context, req ExtensionRequest, names []string, path string, targets []build) (extensionPlan, error) {
	installed, err := s.home.Installed()
	if err != nil {
		return extensionPlan{}, err
	}

	unknown, err := s.withoutDLL(req.State, names, installed)
	if err != nil {
		return extensionPlan{}, err
	}

	layer, unwritten, err := startingLayer(path, req.Version, len(installed))
	if err != nil {
		return extensionPlan{}, err
	}

	global, err := s.givenLayer(req.Version, layer)
	if err != nil {
		return extensionPlan{}, err
	}

	var plan extensionPlan

	plan.writing, plan.edits = diffExtensions(layer, global, req, names)

	if plan, err = plan.withBuiltIns(ctx, req.State, targets, names, unknown); err != nil {
		return extensionPlan{}, err
	}

	if unwritten && len(plan.edits) > 0 {
		if _, err := s.EnsureGlobalLayer(); err != nil {
			return extensionPlan{}, err
		}
	}

	return plan, nil
}

// givenLayer returns the layer that gives a version what its own layer
// leaves unsaid: the global layer, read from its file. For a change to the
// global layer, with version empty, it is layer itself.
func (s *Service) givenLayer(version string, layer Layer) (Layer, error) {
	if version == "" {
		return layer, nil
	}

	return ReadLayer(s.home.GlobalLayerPath())
}

// diffExtensions returns the Writing that sorts names into those that
// change and those that layer already has as req asks, and the edits of the
// first. global is the layer that gives a version what its own layer leaves
// unsaid.
func diffExtensions(layer, global Layer, req ExtensionRequest, names []string) (Writing, []Edit) {
	writing := newWriting(req.Version)
	edits := make([]Edit, 0, len(names))

	for _, name := range names {
		edit, changes := extensionEdit(layer, global, req, name)
		if !changes {
			writing.Unchanged = append(writing.Unchanged, name)

			continue
		}

		writing.Changed = append(writing.Changed, ChangedName{Kind: KindExtension, Name: name, Value: new(string(req.State))})
		edits = append(edits, edit)
	}

	return writing, edits
}

// extensionEdit returns the edit that puts the extension name in layer as
// req asks, and whether layer needs it. In the global layer, a name needs
// the edit unless the layer already says the state. In a version layer, a
// name needs none when the layer says the asked state, or says nothing and
// global gives it: on when global says true, off otherwise. Any other name
// loses its key when global gives the asked state, and gets the key when it
// does not, so a version layer holds only what differs from global.
func extensionEdit(layer, global Layer, req ExtensionRequest, name string) (Edit, bool) {
	if req.Version == "" || req.State == ExtensionInherit {
		return req.State.edit(name), !saysState(layer, name, req.State)
	}

	asked := req.State == ExtensionOn
	own, present := layer.Extensions[name]
	given := global.Extensions[name] == asked

	switch {
	case present && own == asked, !present && given:
		return nil, false
	case given:
		return RemoveExtension{Name: name}, true
	}

	return req.State.edit(name), true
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

// withoutDLL returns the names that a change to state turns on and no
// installed version has a DLL for. With no version installed it knows no
// DLL, and returns none, so every name is accepted.
func (s *Service) withoutDLL(state ExtensionState, names, installed []string) ([]string, error) {
	if state != ExtensionOn || len(installed) == 0 {
		return nil, nil
	}

	builds, err := s.folders(installed)
	if err != nil {
		return nil, err
	}

	known := map[string]bool{}

	for _, b := range builds {
		dlls, err := readDLLs(b.extDir())
		if err != nil {
			return nil, err
		}

		for name := range dlls {
			known[name] = true
		}
	}

	return slices.DeleteFunc(slices.Clone(names), func(name string) bool { return known[name] }), nil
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

// withBuiltIns returns the plan of a change of names to state, checked
// against what targets build in, as builtIns.settle does. It reads that only
// when readsBuiltIns says the change needs it; unknown holds the names that
// no installed version has a DLL for.
func (p extensionPlan) withBuiltIns(ctx context.Context, state ExtensionState, targets []build, names, unknown []string) (extensionPlan, error) {
	if readsBuiltIns(state, unknown, p.edits) {
		in, err := readBuiltIns(ctx, targets)
		if err != nil {
			return extensionPlan{}, err
		}

		p.in = in
	}

	writing, edits, err := p.in.settle(state, names, unknown, p.writing, p.edits)
	if err != nil {
		return extensionPlan{}, err
	}

	p.writing, p.edits = writing, edits

	return p, nil
}

// readsBuiltIns reports whether a change to state needs to know what the
// versions it reaches build in, which runs their PHP: to turn names off
// always, and to turn them on when one of unknown has no DLL or edits
// change the layer. A change that takes names out of a layer never does.
func readsBuiltIns(state ExtensionState, unknown []string, edits []Edit) bool {
	switch state {
	case ExtensionOff:
		return true
	case ExtensionOn:
		return len(unknown) > 0 || len(edits) > 0
	case ExtensionInherit:
	}

	return false
}

// changeNotices returns the notices of req, whose names changed: those of
// the layer of its version, or, for the global layer, a built_in notice for
// each version of in that builds in a name it turns off.
func changeNotices(req ExtensionRequest, targets []build, in builtIns, changed []ChangedName) ([]Notice, error) {
	if req.Version != "" {
		return versionNotices(req.State, targets[0], changed)
	}

	if req.State == ExtensionOff {
		return in.stayNotices(changed), nil
	}

	return []Notice{}, nil
}

// versionNotices returns the notices of a change of state to the layer of
// the version of b, whose names changed: turning off has a dll_missing notice
// for each name that b lacks a DLL for.
func versionNotices(state ExtensionState, b build, changed []ChangedName) ([]Notice, error) {
	if state != ExtensionOff {
		return []Notice{}, nil
	}

	names := make([]string, 0, len(changed))
	for _, name := range changed {
		names = append(names, name.Name)
	}

	return missingDLLNotices(b, names)
}

// missingDLLNotices returns a dll_missing notice for each of names that the
// build b lacks a DLL for.
func missingDLLNotices(b build, names []string) ([]Notice, error) {
	dlls, err := readDLLs(b.extDir())
	if err != nil {
		return nil, err
	}

	notices := []Notice{}

	for _, name := range names {
		if _, present := dlls[name]; !present {
			notices = append(notices, Notice{Code: NoticeDLLMissing, Name: name, Version: b.minor})
		}
	}

	return notices, nil
}
