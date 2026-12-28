package phpini

import (
	"context"
	"errors"
	"os"
	"slices"
	"time"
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
// TurnExtension, a SetSetting or a RemoveSetting.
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

// TurnExtension asks for an extension to be on or off, and leaves to phpv
// what the layer holds for that, as phpv ext enable and disable do: the
// global layer gets the state, and a version layer holds a key only when the
// global layer gives something else, the global layer being the one that the
// same ApplyChanges leaves.
type TurnExtension struct {
	// Name is the extension, like gd.
	Name string
	// On asks for the extension to be on, and false for it to be off.
	On bool
}

func (e TurnExtension) edit(path string, text []byte) ([]byte, error) {
	return e.turn(path, text, "", Layer{})
}

// turn returns text, the content of the layer file at path, with e made in the
// layer of version, or in the global layer when version is "". global is what
// gives a version what its own layer leaves unsaid.
func (e TurnExtension) turn(path string, text []byte, version string, global Layer) ([]byte, error) {
	layer, err := parseLayer(path, text)
	if err != nil {
		return nil, err
	}

	state := ExtensionOff
	if e.On {
		state = ExtensionOn
	}

	edit, needed := extensionEdit(layer, global, ExtensionRequest{Version: version, State: state}, e.Name)
	if !needed {
		return text, nil
	}

	return edit.edit(path, text)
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

// ApplyOptions tunes ApplyChanges.
type ApplyOptions struct {
	// Force overwrites a php.ini that was edited by hand, as --force asks,
	// and keeps a copy of it.
	Force bool
	// LeaveNotLoaded keeps out of the changes each extension that they turn
	// on and PHP prints that it could not load, and applies the rest, as phpv
	// sync does.
	LeaveNotLoaded bool
}

// ApplyResult is what ApplyChanges did in each version that the change affects.
type ApplyResult struct {
	// Versions are the affected versions, sorted as numbers.
	Versions []VersionResult
	// NotLoaded are the extensions that LeaveNotLoaded kept out, sorted by
	// name.
	NotLoaded []NotLoadedExtension
}

// VersionResult is what ApplyChanges did in one version.
type VersionResult struct {
	// Version is the minor version, like 8.5.
	Version string
	// Written reports whether its php.ini now holds the change. It is false
	// for a version that kept its old php.ini when the rename failed.
	Written bool
	// Skipped are the extensions that the global layer turns on and the
	// version lacks.
	Skipped []SkippedExtension
	// Took is how long PHP took to start cleanly with its new php.ini.
	Took time.Duration
	// Backup is the file that keeps the php.ini that the change replaced,
	// when that one was edited by hand, and "" otherwise.
	Backup string
	// BackupName is Backup as a path from the phpv folder, as phpv prints it.
	BackupName string
}

// ApplyChanges makes every change to its layer and regenerates the php.ini
// of every version they affect, once, as the spec's Writing safely says.
// The affected versions are, for a change to the global layer, every
// installed version, and for a change to a version's layer, that version,
// which must be installed. Changes to one layer join into one edit of it,
// made in the order given. It holds the lock of the phpv folder all along.
//
// With opts.Force, each php.ini edited by hand that it replaces is kept in a
// backup beside it (see keepEdited). With opts.LeaveNotLoaded, an extension
// that the changes turn on and PHP cannot load stays out of them, and the
// result names it.
//
// It writes nothing, no layer and no php.ini, when a layer breaks a rule,
// when a php.ini was edited by hand, unless opts.Force, when a layer file
// or a php.ini that it would replace is read-only, which opts.Force does
// not pass (a *home.ReadOnlyError), when PHP does not start cleanly with a
// new php.ini, in any one version, and when a backup cannot be saved. When a
// rename
// fails, the other versions still get their php.ini, and ApplyChanges
// returns its result with a *RenameError. When a layer cannot be written
// after PHP started cleanly with every new php.ini, no php.ini is written,
// but the layers written before it stay: running the same changes again
// finishes the job.
//
// A layer that the edits leave as it is gets what a run of the command
// that changes nothing gets (see refresh): only the versions it reaches
// whose php.ini is missing, or does not match the layers, are regenerated.
// So a call with no change, or with changes that leave every layer as it
// is, finishes the job of an earlier run that stopped at a rename, and
// starts no PHP when each php.ini matches.
func (s *Service) ApplyChanges(ctx context.Context, changes []Change, opts ApplyOptions) (ApplyResult, error) {
	return withLock(ctx, s, func() (ApplyResult, error) { return s.applyLoading(ctx, changes, opts) })
}

// withLock is holding for a command that writes: as soon as it has the lock,
// it removes what an interrupted run left, so work decides with every
// version that can come back (see Set-aside folders). A set-aside folder that
// a program still runs from waits for a later run.
func withLock[T any](ctx context.Context, s *Service, work func() (T, error)) (T, error) {
	return holding(ctx, s, func() (T, error) {
		if _, err := s.home.Clean(); err != nil {
			var none T

			return none, err
		}

		return work()
	})
}

// holding runs work while it holds the lock of the phpv folder, and returns
// what work returns. A release that fails joins its error to the one of
// work. It moves nothing.
func holding[T any](ctx context.Context, s *Service, work func() (T, error)) (T, error) {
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

// target returns the path of the layer that a change to version edits,
// and the versions it affects: every installed one for the global layer,
// "", and otherwise version alone, which must be installed: a damaged one is
// a *home.DamagedError.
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
		if err := s.home.CheckDamaged(version); err != nil {
			return "", nil, err
		}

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

		versions = append(versions, build{minor: minor, dir: dir, wait: s.phpWait})
	}

	return versions, nil
}

// edit returns text, the content of the layer file at path, with each edit
// of c made in order. global is what a TurnExtension in the layer of a version
// compares with.
func (c Change) edit(path string, text []byte, global Layer) ([]byte, error) {
	for _, e := range c.Edits {
		var (
			edited []byte
			err    error
		)

		if turn, ok := e.(TurnExtension); ok {
			edited, err = turn.turn(path, text, c.Version, global)
		} else {
			edited, err = e.edit(path, text)
		}

		if err != nil {
			return nil, err
		}

		text = edited
	}

	return text, nil
}

// CheckHandEdits returns an *EditedError that names each of minors, installed
// versions, whose php.ini was edited by hand, for a command that replaces the
// folder of a version.
func (s *Service) CheckHandEdits(minors []string) error {
	versions, err := s.folders(minors)
	if err != nil {
		return err
	}

	return checkHandEdits(versions)
}

// CheckReadOnly returns the *home.ReadOnlyError of the first php.ini of
// minors, installed versions, that is read-only, for a command that replaces
// the folder of a version.
func (s *Service) CheckReadOnly(minors []string) error {
	versions, err := s.folders(minors)
	if err != nil {
		return err
	}

	return checkReadOnly(nil, versions)
}

// checkHandEdits returns an *EditedError that names each of versions whose
// php.ini was edited by hand (Writing safely, step 3). A version without a
// php.ini has no edit to lose.
func checkHandEdits(versions []build) error {
	var edited []EditedFile

	for _, v := range versions {
		text, found, err := v.currentIni()
		if err != nil {
			return err
		}

		if found && Edited(text) {
			edited = append(edited, EditedFile{Version: v.minor, Path: v.iniPath()})
		}
	}

	if len(edited) > 0 {
		return &EditedError{Files: edited}
	}

	return nil
}

// stagedIni is the new php.ini of one version, in a temporary file of its
// folder that PHP started cleanly with.
type stagedIni struct {
	build   build
	temp    string
	skipped []SkippedExtension
	// took is how long PHP took to start cleanly with it.
	took time.Duration
}

// stage writes the new php.ini of each of versions into a temporary file
// of its folder, and checks that PHP starts cleanly with it (Writing
// safely, steps 4 and 5). A version whose PHP complains does not stop the
// checks of the others, so the error holds every version that failed, as
// checkFailures; any other failure stops at once. On a failure it removes
// every temporary file it wrote.
func (s *Service) stage(ctx context.Context, versions []build, edited editedLayers) ([]stagedIni, error) {
	global, err := edited.read(s.home.GlobalLayerPath())
	if err != nil {
		return nil, err
	}

	var (
		staged   []stagedIni
		failures checkFailures
	)

	for _, v := range versions {
		next, err := s.stageVersion(ctx, v, global, edited)
		if _, complained := errors.AsType[*CheckError](err); complained {
			failures = append(failures, err)

			continue
		}

		if err != nil {
			return nil, errors.Join(err, removeStaged(staged))
		}

		staged = append(staged, next)
	}

	if len(failures) > 0 {
		return nil, errors.Join(failures, removeStaged(staged))
	}

	return staged, nil
}

// stageVersion writes the new php.ini of b into a temporary file of its
// folder, and checks that PHP starts cleanly with it.
func (s *Service) stageVersion(ctx context.Context, b build, global Layer, edited editedLayers) (stagedIni, error) {
	text, skipped, err := s.renderVersion(b, global, edited)
	if err != nil {
		return stagedIni{}, err
	}

	if skipped, err = b.withoutBuiltIn(ctx, skipped); err != nil {
		return stagedIni{}, err
	}

	start := s.now()

	temp, err := b.stageIni(ctx, text)
	if err != nil {
		return stagedIni{}, err
	}

	return stagedIni{build: b, temp: temp, skipped: skipped, took: s.now().Sub(start)}, nil
}

// renderVersion returns the text of the new php.ini of b, from global and
// the layer of its version as edited leaves it, and the extensions that b
// skips.
func (s *Service) renderVersion(b build, global Layer, edited editedLayers) ([]byte, []SkippedExtension, error) {
	layerPath, err := s.home.LayerPath(b.minor)
	if err != nil {
		return nil, nil, err
	}

	version, err := edited.read(layerPath)
	if err != nil {
		return nil, nil, err
	}

	base, merged, err := b.mergeLayers(global, version)
	if err != nil {
		return nil, nil, err
	}

	return render(base, merged), merged.skipped, nil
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
// steps 6 and 7), giving a php.ini that a program holds the busy wait of
// the phpv folder. A rename that fails leaves its version the old php.ini,
// and the next versions still get theirs.
func (s *Service) commit(staged []stagedIni) (ApplyResult, error) {
	var (
		result ApplyResult
		kept   []string
		errs   []error
	)

	for _, next := range staged {
		err := s.home.Rename(next.temp, next.build.iniPath())
		if err != nil {
			kept = append(kept, next.build.minor)
			errs = append(errs, err, os.Remove(next.temp))
		}

		result.Versions = append(result.Versions, VersionResult{
			Version: next.build.minor, Written: err == nil, Skipped: next.skipped, Took: next.took,
		})
	}

	if len(kept) > 0 {
		return result, &RenameError{Versions: kept, Err: errors.Join(errs...)}
	}

	return result, nil
}
