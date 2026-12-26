package phpini

import (
	"context"
	"slices"
	"strings"

	"github.com/joalvm/phpv/internal/home"
)

// SyncRequest asks to turn on the extensions that a project needs.
type SyncRequest struct {
	// Version is the minor version whose layer the run writes, like 8.5. It
	// must be installed, and no other version is touched.
	Version string
	// Names are the extensions that the project asks for, as
	// composer.Extension names them. Their case does not matter.
	Names []string
	// Leave are the ones of Names that the run does not turn on. One that the
	// layer turns on already stays on, and is in Unchanged.
	Leave []string
	// Force overwrites a php.ini that was edited by hand.
	Force bool
}

// NeedsPECL is an extension that the version of a sync lacks: it is neither
// built into its PHP nor has a DLL in its build.
type NeedsPECL struct {
	// Name is the extension, like redis.
	Name string `json:"name"`
	// Versions are the versions that lack it, sorted as numbers.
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
// phpv sync prints: the Writing of turning the extensions on, and what the
// rest of the names came to. Every list is empty, never nil, so each prints
// as [].
type SyncResult struct {
	Writing

	// BuiltIn are the names that the PHP of the version builds in, which
	// need no DLL and are left out, sorted.
	BuiltIn []string `json:"built_in"`
	// NeedsPECL are the names that the version lacks, sorted.
	NeedsPECL []NeedsPECL `json:"needs_pecl"`
	// NotLoaded are the names that the PHP of the version could not load,
	// sorted by name.
	NotLoaded []NotLoadedExtension `json:"not_loaded"`
}

// Unsynced returns the result of a sync of the version minor that was not
// run: nothing changed, and every list is empty. minor is "" when there is no
// PHP to write, and the layer is "" then too.
func Unsynced(minor string) SyncResult {
	return SyncResult{
		Writing: Writing{
			Layer: minor, Changed: []ChangedName{}, Unchanged: []string{},
			Versions: []RegeneratedVersion{}, Notices: []Notice{},
		},
		BuiltIn: []string{}, NeedsPECL: []NeedsPECL{}, NotLoaded: []NotLoadedExtension{},
	}
}

// SyncExtensions turns on, in the layer of req.Version, the extensions of
// req.Names that its PHP does not build in and has a DLL for, except the ones
// of req.Leave, as SetExtensions does: in one change under one lock, names
// the layer already turns on included. A run with a name that has a DLL
// finishes a php.ini that a failed rename left, also when it turns on
// nothing. A name is built into the version when php -n -m lists it, as
// Composer names extensions (ExtensionName). The names that are built in are
// left out, and each name that the version neither builds in nor has a DLL
// for goes to NeedsPECL; neither changes what the sync writes.
//
// A name that the version has a DLL for and whose PHP prints that it could
// not load it (PHP's "Unable to load dynamic library" or "Failed loading
// Zend extension" line) is left out of the layer and of the php.ini, and goes
// to NotLoaded with its line; the rest is written. A name that the layer
// already turned on before, or any other warning of PHP, is not left out: the
// run stops with the *CheckError, and writes nothing.
//
// req.Version must be a minor version that is installed. A PHP that does not
// run is a *PHPError. A php.ini that someone edited by hand stops the run,
// unless req.Force. A failed rename returns the result, with Written false
// for the version, which kept its old php.ini, and the *RenameError.
func (s *Service) SyncExtensions(ctx context.Context, req SyncRequest) (SyncResult, error) {
	// Without a version, target would give the global layer and every PHP.
	if err := home.ValidateMinor(req.Version); err != nil {
		return SyncResult{}, err
	}

	return withLock(ctx, s, func() (SyncResult, error) { return s.syncExtensions(ctx, req) })
}

// syncExtensions is SyncExtensions with the lock held.
func (s *Service) syncExtensions(ctx context.Context, req SyncRequest) (SyncResult, error) {
	path, targets, err := s.target(req.Version)
	if err != nil {
		return SyncResult{}, err
	}

	plan, err := planSync(ctx, targets[0], syncNames(req.Names))
	if err != nil {
		return SyncResult{}, err
	}

	writing, notLoaded, err := s.syncWriting(ctx, req, path, plan.enable)
	writing.Notices = omittedNotices(writing, plan.needsPECL)

	return SyncResult{
		Writing:   writing,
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
// in the layer of req.Version, whose file is at path, and returns the names
// that PHP could not load, which it left out. With no name in withDLL it
// changes nothing and regenerates nothing.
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

	// With nothing to turn on, only a late php.ini is left to write.
	if len(names) == 0 {
		writing, err := s.setExtensions(ctx, turnOn, names)

		return writing, []NotLoadedExtension{}, err
	}

	return s.enableWhatLoads(ctx, turnOn, names)
}
