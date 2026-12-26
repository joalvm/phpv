package phpini

import (
	"context"
	"slices"
	"strings"
)

// SyncRequest asks to turn on the extensions that a project needs.
type SyncRequest struct {
	// Version is the minor version whose layer changes, and the only target
	// version, or "" for the global layer, whose targets are every
	// installed version.
	Version string
	// Names are the extensions that the project asks for, as
	// composer.Project.ExtensionNames gives them. Their case does not matter.
	Names []string
	// Leave are the ones of Names that the run does not turn on. One that the
	// layer turns on already stays on, and is in Unchanged.
	Leave []string
	// DryRun writes nothing, and puts in the result what the sync would
	// change.
	DryRun bool
	// Force overwrites a php.ini that was edited by hand.
	Force bool
}

// NeedsPECL is an extension that some target versions lack: it is neither
// built into their PHP nor has a DLL in their build.
type NeedsPECL struct {
	// Name is the extension, like redis.
	Name string `json:"name"`
	// Versions are the target versions that lack it, sorted as numbers.
	Versions []string `json:"versions"`
	// Source says where it comes from, like pecl, and URL is where it is
	// downloaded from, or "" when phpv does not know. Elsewhere reports
	// that an installed version that is not in Versions has it. phpv sync
	// fills in the three.
	Source    string `json:"source"`
	URL       string `json:"url"`
	Elsewhere bool   `json:"-"`
}

// NotLoadedExtension is an extension that a version has a DLL for and its
// PHP does not load: the sync left it out of that version, and out of the
// layer, and the Reason is the line that PHP printed about it.
type NotLoadedExtension struct {
	// Name is the extension, like redis.
	Name string `json:"name"`
	// Version is the minor version whose PHP printed the line.
	Version string `json:"version"`
	// Reason is the line of PHP, as it printed it.
	Reason string `json:"reason"`
}

// SyncResult is what SyncExtensions did, and the --json document that
// phpv sync prints: the Writing of turning the extensions on, which
// holds no version and no notice for a dry run, and what the rest of the
// names came to. Every list is empty, never nil, so each prints as [].
type SyncResult struct {
	Writing

	// DryRun reports that nothing was written: Changed and Unchanged say
	// what the sync would do.
	DryRun bool `json:"dry_run"`
	// BuiltIn are the names that every target version builds in, which
	// need no DLL and are left out, sorted.
	BuiltIn []string `json:"built_in"`
	// NeedsPECL are the names that some target versions lack, sorted.
	NeedsPECL []NeedsPECL `json:"needs_pecl"`
	// NotLoaded are the names that the PHP of a target version could not
	// load, one entry for each version whose line named it, sorted by name
	// and then by version as numbers. A dry run starts no PHP, so it has
	// none.
	NotLoaded []NotLoadedExtension `json:"not_loaded"`
}

// Unsynced returns the result of a sync of the global layer that was not run:
// nothing changed, and every list is empty. dryRun is the one of the run.
func Unsynced(dryRun bool) SyncResult {
	return SyncResult{
		Writing: Writing{
			Layer: globalLayerName, Changed: []ChangedName{}, Unchanged: []string{},
			Versions: []RegeneratedVersion{}, Notices: []Notice{},
		},
		DryRun: dryRun, BuiltIn: []string{}, NeedsPECL: []NeedsPECL{}, NotLoaded: []NotLoadedExtension{},
	}
}

// SyncExtensions turns on, in the layer of req.Version or in the global
// layer, the extensions of req.Names that PHP does not build in and that
// some target version has a DLL for, except the ones of req.Leave, as
// SetExtensions does: in one change under one lock, names the layer already
// turns on included. A run with a name that has a DLL finishes a php.ini that
// a failed rename left, also when it turns on nothing. A name is built into
// a version when php -n -m of that version lists it, as Composer names
// extensions (ExtensionName). The names that every target version builds in
// are left out, and each name that some target version neither builds in
// nor has a DLL for goes to NeedsPECL with those versions; neither
// changes what the sync writes.
//
// A name that a target version has a DLL for and whose PHP prints that it
// could not load it (PHP's "Unable to load dynamic library" or "Failed
// loading Zend extension" line) is left out of the layer and of every
// php.ini, and goes to NotLoaded with each version and its line; the rest
// is written. A name that the layer already turned on before, or any other
// warning of PHP, is not left out: the run stops with the *CheckError of
// the first version that failed, and writes nothing.
//
// The targets are req.Version, which must be installed, or every installed
// version; with none installed it returns a *NoVersionsError. A PHP that
// does not run is a *PHPError. With req.DryRun, nothing is written: the
// result holds the changes that SetExtensions would make, no version, and a
// NoticeIniStale for each target whose php.ini is late, and what stops the
// real run before it starts a PHP with a new php.ini stops it too, as a
// php.ini that someone edited by hand does, unless req.Force. A failed
// rename returns the result, with Written false for the versions that kept
// their old php.ini, and the *RenameError.
func (s *Service) SyncExtensions(ctx context.Context, req SyncRequest) (SyncResult, error) {
	run := withLock[SyncResult]
	if req.DryRun {
		run = holding[SyncResult]
	}

	return run(ctx, s, func() (SyncResult, error) { return s.syncExtensions(ctx, req) })
}

// syncExtensions is SyncExtensions with the lock held.
func (s *Service) syncExtensions(ctx context.Context, req SyncRequest) (SyncResult, error) {
	path, targets, err := s.target(req.Version)
	if err != nil {
		return SyncResult{}, err
	}

	if len(targets) == 0 {
		return SyncResult{}, &NoVersionsError{}
	}

	plan, err := planSync(ctx, targets, syncNames(req.Names))
	if err != nil {
		return SyncResult{}, err
	}

	writing, notLoaded, err := s.syncWriting(ctx, req, path, plan.enable)
	writing.Notices = omittedNotices(writing, plan.needsPECL)
	writing, err = s.noteDamaged(writing, err)

	if req.DryRun && err == nil {
		writing, err = s.noteStale(writing, targets)
	}

	return SyncResult{
		Writing:   writing,
		DryRun:    req.DryRun,
		BuiltIn:   plan.builtIn,
		NeedsPECL: plan.needsPECL,
		NotLoaded: notLoaded,
	}, err
}

// syncNames returns raw in lowercase, sorted and without repeats.
func syncNames(raw []string) []string {
	names := make([]string, 0, len(raw))
	for _, name := range raw {
		names = append(names, strings.ToLower(name))
	}

	slices.Sort(names)

	return slices.Compact(names)
}

// syncWriting turns on the extensions withDLL, except the ones of req.Leave,
// in the layer of req.Version, whose file is at path, or only says what that
// would change for a dry run, and returns the names that PHP could not load,
// which it left out. With no name in withDLL it changes nothing and
// regenerates nothing.
func (s *Service) syncWriting(ctx context.Context, req SyncRequest, path string, withDLL []string) (Writing, []NotLoadedExtension, error) {
	if len(withDLL) == 0 {
		return newWriting(req.Version), []NotLoadedExtension{}, nil
	}

	layer, err := ReadLayer(path)
	if err != nil {
		return Writing{}, []NotLoadedExtension{}, err
	}

	names := slices.DeleteFunc(withDLL, func(name string) bool {
		return slices.Contains(req.Leave, name) && !saysState(layer, name, ExtensionOn)
	})
	turnOn := ExtensionRequest{Version: req.Version, Names: names, State: ExtensionOn, Force: req.Force}

	switch {
	case req.DryRun:
		writing, err := s.wouldEnable(layer, turnOn)

		return writing, []NotLoadedExtension{}, err
	case len(names) == 0:
		writing, err := s.setExtensions(ctx, turnOn, names)

		return writing, []NotLoadedExtension{}, err
	default:
		return s.enableWhatLoads(ctx, turnOn, names)
	}
}

// wouldEnable returns the Writing that setExtensions would return for req,
// whose layer is layer, without a version and without writing a thing. It
// stops where setExtensions stops before it starts a PHP: at a layer of
// another version that cannot be read, at an extension that a version layer
// turns on and the version lacks, at a php.ini that someone edited by hand,
// unless req.Force, and at a read-only file.
func (s *Service) wouldEnable(layer Layer, req ExtensionRequest) (Writing, error) {
	global, err := s.givenLayer(req.Version, layer)
	if err != nil {
		return Writing{}, err
	}

	writing, edits := diffExtensions(layer, global, req, req.Names)

	if err := s.checkChanges([]Change{{Version: req.Version, Edits: edits}}, ApplyOptions{Force: req.Force}); err != nil {
		return Writing{}, err
	}

	return writing, nil
}
