package phpini

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/joalvm/phpv/internal/platform"
)

// Change is a batch of edits to one layer: the global layer, or the layer
// of one installed version.
type Change struct {
	// Version is the minor version whose layer the change edits, like 8.5,
	// or "" for the global layer.
	Version string
	// Edits are the edits of the layer, made in order.
	Edits []Edit
}

// Edit is one edit of a layer: a SetExtension, a RemoveExtension, a
// SetSetting or a RemoveSetting.
type Edit interface {
	// edit returns text, the content of the layer file at path, with the
	// edit made.
	edit(path string, text []byte) ([]byte, error)
}

// SetExtension turns an extension on or off.
type SetExtension struct {
	// Name is the extension, like gd for php_gd.dll.
	Name string
	// On turns the extension on, and false turns it off.
	On bool
}

func (e SetExtension) edit(path string, text []byte) ([]byte, error) {
	return setExtension(path, text, e.Name, e.On)
}

// RemoveExtension takes an extension out of the layer, so it inherits
// from a weaker layer.
type RemoveExtension struct {
	// Name is the extension, like gd.
	Name string
}

func (e RemoveExtension) edit(path string, text []byte) ([]byte, error) {
	return removeExtension(path, text, e.Name)
}

// SetSetting gives a directive a value.
type SetSetting struct {
	// Directive is the name, like memory_limit.
	Directive string
	// Value is the value as PHP reads it, like 512M.
	Value string
}

func (e SetSetting) edit(path string, text []byte) ([]byte, error) {
	return setSetting(path, text, e.Directive, e.Value)
}

// RemoveSetting takes a directive out of the layer, so it inherits from a
// weaker layer.
type RemoveSetting struct {
	// Directive is the name, like memory_limit.
	Directive string
}

func (e RemoveSetting) edit(path string, text []byte) ([]byte, error) {
	return removeSetting(path, text, e.Directive)
}

// ApplyOptions tunes Apply.
type ApplyOptions struct {
	// Force overwrites a php.ini that was edited by hand, as --force asks.
	Force bool
	// only, when it is not nil, is the versions that Apply regenerates:
	// refresh has already chosen them.
	only []build
}

// ApplyResult is what Apply did in each version that the change affects.
type ApplyResult struct {
	// Versions are the affected versions, sorted as numbers.
	Versions []VersionResult
}

// VersionResult is what Apply did in one version.
type VersionResult struct {
	// Version is the minor version, like 8.5.
	Version string
	// Written reports whether its php.ini now holds the change. It is false
	// for a version that kept its old php.ini when the rename failed.
	Written bool
	// Skipped are the extensions that the global layer turns on and the
	// version lacks.
	Skipped []SkippedExtension
}

// Apply makes change to its layer and regenerates the php.ini of every
// version it affects, as the spec's Writing safely says: every installed
// version for the global layer, or the one version whose layer it is,
// which must be installed. It holds the lock of the phpv folder all along.
// It writes nothing when a php.ini was edited by hand, unless opts.Force,
// and nothing when PHP does not start cleanly with a new php.ini. When a
// rename fails, the other versions still get their php.ini, and Apply
// returns its result with a *RenameError.
func (s *Service) Apply(ctx context.Context, change Change, opts ApplyOptions) (ApplyResult, error) {
	return withLock(ctx, s, func() (ApplyResult, error) { return s.apply(ctx, change, opts) })
}

// withLock runs work while it holds the lock of the phpv folder, and
// returns what work returns. A release that fails joins its error to the
// one of work.
func withLock[T any](ctx context.Context, s *Service, work func() (T, error)) (T, error) {
	lock, err := s.home.Lock(ctx)
	if err != nil {
		var none T

		return none, err
	}

	result, err := work()

	if releaseErr := lock.Release(); releaseErr != nil {
		return result, errors.Join(err, releaseErr)
	}

	return result, err
}

// apply runs the steps of Writing safely that follow the lock. It first
// removes what an interrupted run left, as every command that writes in
// versions does (Set-aside folders); the set-aside folders that a program
// still runs from wait for a later run.
func (s *Service) apply(ctx context.Context, change Change, opts ApplyOptions) (ApplyResult, error) {
	if _, err := s.home.Clean(); err != nil {
		return ApplyResult{}, err
	}

	path, versions, err := s.target(change.Version)
	if err != nil {
		return ApplyResult{}, err
	}

	if opts.only != nil {
		versions = opts.only
	}

	edited, err := editLayer(path, change)
	if err != nil {
		return ApplyResult{}, err
	}

	if !opts.Force {
		if err := checkHandEdits(versions); err != nil {
			return ApplyResult{}, err
		}
	}

	staged, err := s.stage(ctx, versions, edited)
	if err != nil {
		return ApplyResult{}, err
	}

	if err := edited.write(); err != nil {
		return ApplyResult{}, errors.Join(err, removeStaged(staged))
	}

	return commit(staged)
}

// target returns the path of the layer that a change to version edits,
// and the versions it affects: every installed one for the global layer,
// "", and otherwise version alone, which must be installed.
func (s *Service) target(version string) (string, []build, error) {
	installed, err := s.home.Installed()
	if err != nil {
		return "", nil, err
	}

	if version == "" {
		versions, err := s.folders(installed)

		return s.home.GlobalLayerPath(), versions, err
	}

	path, err := s.home.LayerPath(version)
	if err != nil {
		return "", nil, err
	}

	if !slices.Contains(installed, version) {
		return "", nil, &NotInstalledError{Version: version}
	}

	versions, err := s.folders([]string{version})

	return path, versions, err
}

// folders returns each of minors with its folder.
func (s *Service) folders(minors []string) ([]build, error) {
	versions := make([]build, 0, len(minors))

	for _, minor := range minors {
		dir, err := s.home.VersionPath(minor)
		if err != nil {
			return nil, err
		}

		versions = append(versions, build{minor: minor, dir: dir})
	}

	return versions, nil
}

// edit returns text, the content of the layer file at path, with each edit
// of c made in order.
func (c Change) edit(path string, text []byte) ([]byte, error) {
	for _, e := range c.Edits {
		edited, err := e.edit(path, text)
		if err != nil {
			return nil, err
		}

		text = edited
	}

	return text, nil
}

// checkHandEdits returns an *EditedError that names each of versions whose
// php.ini was edited by hand (Writing safely, step 3). A version without a
// php.ini has no edit to lose.
func checkHandEdits(versions []build) error {
	var edited []EditedFile

	for _, v := range versions {
		text, err := os.ReadFile(v.iniPath())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			return fmt.Errorf("read the php.ini of %s: %w", v.minor, err)
		}

		if Edited(text) {
			edited = append(edited, EditedFile{Version: v.minor, Path: v.iniPath()})
		}
	}

	if len(edited) > 0 {
		return &EditedError{Files: edited}
	}

	return nil
}

// editedLayer is the layer file that a change edits, with the change made
// in memory (Writing safely, step 2).
type editedLayer struct {
	// path is the layer file.
	path string
	// old is its text before the change, and text its text after it.
	old, text []byte
	// layer is what text says.
	layer Layer
}

// editLayer reads the layer file at path, makes each edit of change to its
// text, and reads the result as a layer, all in memory.
func editLayer(path string, change Change) (editedLayer, error) {
	old, err := readLayerText(path)
	if err != nil {
		return editedLayer{}, err
	}

	text, err := change.edit(path, old)
	if err != nil {
		return editedLayer{}, err
	}

	layer, err := parseLayer(path, text)
	if err != nil {
		return editedLayer{}, err
	}

	return editedLayer{path: path, old: old, text: text, layer: layer}, nil
}

// read returns the layer of the file at path: for the file that the change
// edits, the layer as the edits leave it, and for every other file, the
// layer as the file holds it.
func (e editedLayer) read(path string) (Layer, error) {
	if path == e.path {
		return e.layer, nil
	}

	return ReadLayer(path)
}

// write writes the text of e as its layer file in one step, unless the
// edits left the text as it was.
func (e editedLayer) write() error {
	if bytes.Equal(e.text, e.old) {
		return nil
	}

	return writeLayerText(e.path, e.text)
}

// stagedIni is the new php.ini of one version, in a temporary file of its
// folder that PHP started cleanly with.
type stagedIni struct {
	build   build
	temp    string
	skipped []SkippedExtension
}

// stage writes the new php.ini of each of versions into a temporary file
// of its folder, and checks that PHP starts cleanly with it (Writing
// safely, steps 4 and 5). On the first failure it removes every temporary
// file it wrote.
func (s *Service) stage(ctx context.Context, versions []build, edited editedLayer) ([]stagedIni, error) {
	global, err := edited.read(s.home.GlobalLayerPath())
	if err != nil {
		return nil, err
	}

	var staged []stagedIni

	for _, v := range versions {
		next, err := s.stageVersion(ctx, v, global, edited)
		if err != nil {
			return nil, errors.Join(err, removeStaged(staged))
		}

		staged = append(staged, next)
	}

	return staged, nil
}

// stageVersion writes the new php.ini of b into a temporary file of its
// folder, and checks that PHP starts cleanly with it.
func (s *Service) stageVersion(ctx context.Context, b build, global Layer, edited editedLayer) (stagedIni, error) {
	layerPath, err := s.home.LayerPath(b.minor)
	if err != nil {
		return stagedIni{}, err
	}

	version, err := edited.read(layerPath)
	if err != nil {
		return stagedIni{}, err
	}

	base, merged, err := b.mergeLayers(global, version)
	if err != nil {
		return stagedIni{}, err
	}

	temp, err := b.stageIni(ctx, render(base, merged))
	if err != nil {
		return stagedIni{}, err
	}

	return stagedIni{build: b, temp: temp, skipped: merged.skipped}, nil
}

// removeStaged removes the temporary file of each of staged.
func removeStaged(staged []stagedIni) error {
	var errs []error

	for _, next := range staged {
		errs = append(errs, os.Remove(next.temp))
	}

	return errors.Join(errs...)
}

// commit renames each staged php.ini over the old one (Writing safely,
// steps 6 and 7). A rename that fails leaves its version the old php.ini,
// and the next versions still get theirs.
func commit(staged []stagedIni) (ApplyResult, error) {
	var (
		result ApplyResult
		kept   []string
		errs   []error
	)

	for _, next := range staged {
		err := platform.Rename(next.temp, next.build.iniPath())
		if err != nil {
			kept = append(kept, next.build.minor)
			errs = append(errs, err, os.Remove(next.temp))
		}

		result.Versions = append(result.Versions, VersionResult{
			Version: next.build.minor, Written: err == nil, Skipped: next.skipped,
		})
	}

	if len(kept) > 0 {
		return result, &RenameError{Versions: kept, Err: errors.Join(errs...)}
	}

	return result, nil
}
