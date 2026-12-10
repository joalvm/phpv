package phpini

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec"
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
	lock, err := s.home.Lock(ctx)
	if err != nil {
		return ApplyResult{}, err
	}

	result, err := s.apply(ctx, change, opts)

	if releaseErr := lock.Release(); releaseErr != nil {
		return result, errors.Join(err, releaseErr)
	}

	return result, err
}

// apply runs the steps of Writing safely that follow the lock.
func (s *Service) apply(ctx context.Context, change Change, opts ApplyOptions) (ApplyResult, error) {
	path, versions, err := s.target(change.Version)
	if err != nil {
		return ApplyResult{}, err
	}

	old, err := readLayerText(path)
	if err != nil {
		return ApplyResult{}, err
	}

	text, err := change.edit(path, old)
	if err != nil {
		return ApplyResult{}, err
	}

	changed, err := parseLayer(path, text)
	if err != nil {
		return ApplyResult{}, err
	}

	if !opts.Force {
		if err := checkHandEdits(versions); err != nil {
			return ApplyResult{}, err
		}
	}

	staged, err := s.stage(ctx, versions, layers{path: path, changed: changed})
	if err != nil {
		return ApplyResult{}, err
	}

	if !bytes.Equal(text, old) {
		if err := writeLayerText(path, text); err != nil {
			return ApplyResult{}, errors.Join(err, removeStaged(staged))
		}
	}

	return commit(staged)
}

// installedVersion is a version that a change affects: its minor version
// and its folder.
type installedVersion struct {
	minor string
	dir   string
}

// iniPath returns the path of the php.ini of v.
func (v installedVersion) iniPath() string {
	return filepath.Join(v.dir, "php.ini")
}

// target returns the path of the layer that a change to version edits,
// and the versions it affects: every installed one for the global layer,
// "", and otherwise version alone, which must be installed.
func (s *Service) target(version string) (string, []installedVersion, error) {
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
func (s *Service) folders(minors []string) ([]installedVersion, error) {
	versions := make([]installedVersion, 0, len(minors))

	for _, minor := range minors {
		dir, err := s.home.VersionPath(minor)
		if err != nil {
			return nil, err
		}

		versions = append(versions, installedVersion{minor: minor, dir: dir})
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

// checkHandEdits returns an *EditedError for the first of versions whose
// php.ini was edited by hand (Writing safely, step 3). A version without
// a php.ini has no edit to lose.
func checkHandEdits(versions []installedVersion) error {
	for _, v := range versions {
		text, err := os.ReadFile(v.iniPath())
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			return fmt.Errorf("read the php.ini of %s: %w", v.minor, err)
		}

		if Edited(text) {
			return &EditedError{Version: v.minor, Path: v.iniPath()}
		}
	}

	return nil
}

// layers gives the layers that one change merges: the layer it edits as
// the edits leave it, and every other one as its file holds it.
type layers struct {
	// path is the layer file that the change edits, and changed is its
	// layer after the change.
	path    string
	changed Layer
}

// read returns the layer of the file at path.
func (l layers) read(path string) (Layer, error) {
	if path == l.path {
		return l.changed, nil
	}

	return ReadLayer(path)
}

// stagedIni is the new php.ini of one version, in a temporary file of its
// folder that PHP started cleanly with.
type stagedIni struct {
	version installedVersion
	temp    string
	skipped []SkippedExtension
}

// stage writes the new php.ini of each of versions into a temporary file
// of its folder, and checks that PHP starts cleanly with it (Writing
// safely, steps 4 and 5). On the first failure it removes every temporary
// file it wrote.
func (s *Service) stage(ctx context.Context, versions []installedVersion, l layers) ([]stagedIni, error) {
	global, err := l.read(s.home.GlobalLayerPath())
	if err != nil {
		return nil, err
	}

	var staged []stagedIni

	for _, v := range versions {
		next, err := s.stageVersion(ctx, v, global, l)
		if err != nil {
			return nil, errors.Join(err, removeStaged(staged))
		}

		staged = append(staged, next)
	}

	return staged, nil
}

// stageVersion writes the new php.ini of v into a temporary file of its
// folder, and checks that PHP starts cleanly with it.
func (s *Service) stageVersion(ctx context.Context, v installedVersion, global Layer, l layers) (stagedIni, error) {
	layerPath, err := s.home.LayerPath(v.minor)
	if err != nil {
		return stagedIni{}, err
	}

	version, err := l.read(layerPath)
	if err != nil {
		return stagedIni{}, err
	}

	text, skipped, err := renderVersion(v, global, version)
	if err != nil {
		return stagedIni{}, err
	}

	temp, err := writeTemp(v.dir, text)
	if err != nil {
		return stagedIni{}, err
	}

	if err := checkStartup(ctx, v, temp); err != nil {
		return stagedIni{}, errors.Join(err, os.Remove(temp))
	}

	return stagedIni{version: v, temp: temp, skipped: skipped}, nil
}

// renderVersion returns the php.ini that the layers give v, with the
// extensions that its ext folder holds, and the extensions it skips.
func renderVersion(v installedVersion, global, version Layer) ([]byte, []SkippedExtension, error) {
	ext := filepath.Join(v.dir, "ext")

	dlls, err := readDLLs(ext)
	if err != nil {
		return nil, nil, err
	}

	merged, err := merge(v.minor, global, version, dlls)
	if err != nil {
		return nil, nil, err
	}

	base, err := os.ReadFile(filepath.Join(v.dir, "php.ini-development"))
	if err != nil {
		return nil, nil, fmt.Errorf("read the base php.ini of %s: %w", v.minor, err)
	}

	return render(base, ext, merged), merged.skipped, nil
}

// writeTemp writes text into a new file of dir whose name starts with
// .tmp-, synced to disk, so a rename over php.ini never leaves it empty
// after a crash, and home.Clean removes the file when a run stops before
// its rename. It returns the path of the file.
func writeTemp(dir string, text []byte) (string, error) {
	file, err := os.CreateTemp(dir, ".tmp-php.ini-*")
	if err != nil {
		return "", fmt.Errorf("create a temporary php.ini in %s: %w", dir, err)
	}

	if err := errors.Join(writeSynced(file, text), file.Close()); err != nil {
		return "", fmt.Errorf("write %s: %w", file.Name(), errors.Join(err, os.Remove(file.Name())))
	}

	return file.Name(), nil
}

// writeSynced writes text to file and syncs it to disk.
func writeSynced(file *os.File, text []byte) error {
	if _, err := file.Write(text); err != nil {
		return err
	}

	return file.Sync()
}

// checkStartup checks that PHP of v starts cleanly with the php.ini at
// ini. A PHP that complains gives a *CheckError; one that does not run at
// all gives the error of the run.
func checkStartup(ctx context.Context, v installedVersion, ini string) error {
	err := phpexec.New(filepath.Join(v.dir, "php.exe")).CheckStartup(ctx, ini)
	if startup, ok := errors.AsType[*phpexec.StartupError](err); ok {
		return &CheckError{Version: v.minor, Err: startup}
	}

	if err != nil {
		return fmt.Errorf("check the php.ini of %s: %w", v.minor, err)
	}

	return nil
}

// removeStaged removes the temporary file of each of staged.
func removeStaged(staged []stagedIni) error {
	var errs []error

	for _, next := range staged {
		errs = append(errs, os.Remove(next.temp))
	}

	return errors.Join(errs...)
}

// writeLayerText writes text as the layer file at path in one step, and
// creates the config folder for a first layer.
func writeLayerText(path string, text []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("create the folder of %s: %w", path, err)
	}

	return home.WriteFile(path, text)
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
		err := os.Rename(next.temp, next.version.iniPath())
		if err != nil {
			kept = append(kept, next.version.minor)
			errs = append(errs, err, os.Remove(next.temp))
		}

		result.Versions = append(result.Versions, VersionResult{
			Version: next.version.minor, Written: err == nil, Skipped: next.skipped,
		})
	}

	if len(kept) > 0 {
		return result, &RenameError{Versions: kept, Err: errors.Join(errs...)}
	}

	return result, nil
}
