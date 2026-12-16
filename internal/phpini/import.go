package phpini

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	"github.com/joalvm/phpv/internal/home"
)

// ImportRequest asks to move the hand edits of php.ini into layers.
type ImportRequest struct {
	// Version is the minor version whose php.ini is imported, which must
	// be installed, or "" for every installed version whose php.ini was
	// edited by hand. A version whose php.ini nobody edited imports
	// nothing: it is only regenerated, when its php.ini is stale or
	// missing.
	Version string
}

// ImportResult is what Import did in each version it took, and the
// document that phpv ini import prints.
type ImportResult struct {
	// Versions are the versions it took, sorted as numbers, and none when
	// no php.ini has hand edits.
	Versions []ImportedVersion `json:"versions"`
}

// ImportedVersion is what Import did in one version.
type ImportedVersion struct {
	// Version is the minor version, like 8.5.
	Version string `json:"version"`
	// Imported are the entries that moved into the layer of the version,
	// as ChangedName says them: on or off for an extension, the value for
	// a setting.
	Imported []ChangedName `json:"imported"`
	// LeftOut are the entries that stayed out, with the reason.
	LeftOut []LeftOut `json:"left_out"`
	// Backup is the path of the file that keeps the old php.ini, or nil
	// when the php.ini has no hand edits, which are the only php.ini that
	// Import backs up.
	Backup *string `json:"backup"`
	// Written is false for a version whose php.ini was left as it was: a
	// rename that failed, or a php.ini with no hand edits that already
	// matches the layers. It is true for a php.ini with hand edits that
	// was replaced, and for one with none that was regenerated because it
	// differed from the layers or was missing.
	Written bool `json:"written"`
	// Took is how long PHP took to start cleanly with the new php.ini, when
	// it was written. The document does not hold it.
	Took time.Duration `json:"-"`
}

// importTarget is a version that Import takes, with its php.ini.
type importTarget struct {
	build build
	// text is its php.ini.
	text []byte
	// edited reports whether the php.ini was edited by hand. A php.ini
	// that phpv did not generate counts as edited, and a missing one does
	// not.
	edited bool
}

// importItem is what Import does in one version, prepared in memory. A
// version whose php.ini nobody edited has no diff, no layer and no write.
type importItem struct {
	target importTarget
	diff   iniDiff
	// layer is the layer of the version with the imports made, and
	// writes reports whether Import replaces the php.ini and writes the
	// layer.
	layer  editedLayer
	writes bool
	// backup is the file that keeps the old php.ini, once writeImports
	// wrote it.
	backup string
}

// Import moves the hand edits of a php.ini into the layer of its version,
// as the spec's Import says, and regenerates the php.ini from the layers.
// It takes the version of req or, without one, every installed version
// whose php.ini was edited by hand. Each target is read against the
// php.ini that phpv renders from the layers as they are now: what differs
// and a layer can hold goes into the version layer, and what a layer
// cannot hold stays out, named in the result with its reason.
//
// A php.ini that was edited is backed up and regenerated even with no
// difference, so its hash is right again. One that nobody edited has
// nothing to import: a stale one is not read as an edit, and no layer
// changes because of it. When req names its version, Import regenerates
// it from the layers if its php.ini differs from what they render now or
// is missing, as a command that changes nothing does, and starts no PHP
// for a php.ini that matches.
//
// Under the lock of the phpv folder, a layer or a php.ini that Import would
// replace and that is read-only stops it with a *home.ReadOnlyError, and
// PHP must start cleanly with every new php.ini: one that does not stops it
// with an *ImportCheckError. Both come before Import writes anything, so no
// version changes, no backup included. Then it backs up each old php.ini,
// writes the layers, and renames the new php.ini files over the old ones; a
// failed rename returns the result with a *RenameError, as ApplyChanges
// does.
func (s *Service) Import(ctx context.Context, req ImportRequest) (ImportResult, error) {
	return withLock(ctx, s, func() (ImportResult, error) { return s.importEdits(ctx, req) })
}

// importEdits is Import with the lock held.
func (s *Service) importEdits(ctx context.Context, req ImportRequest) (ImportResult, error) {
	if _, err := s.home.Clean(); err != nil {
		return ImportResult{}, err
	}

	global, err := ReadLayer(s.home.GlobalLayerPath())
	if err != nil {
		return ImportResult{}, err
	}

	items, err := s.prepareImports(req.Version, global)
	if err != nil {
		return ImportResult{}, err
	}

	if err := checkImportsWritable(items); err != nil {
		return ImportResult{}, err
	}

	staged, err := s.stageImports(ctx, items, global)
	if err != nil {
		return ImportResult{}, err
	}

	if err := writeImports(s.home, items); err != nil {
		return ImportResult{}, errors.Join(err, removeStaged(staged))
	}

	applied, err := s.commit(staged)
	result := importResult(items, applied)

	if err != nil {
		return result, err
	}

	return s.regenerateUnedited(ctx, items, result)
}

// checkImportsWritable returns the *home.ReadOnlyError of the first file
// that items would replace and that is read-only, as checkReadOnly does:
// the layers that change, then each php.ini that Import writes.
func checkImportsWritable(items []importItem) error {
	var (
		layers   editedLayers
		versions []build
	)

	for _, item := range items {
		if item.writes {
			layers = append(layers, item.layer)
			versions = append(versions, item.target.build)
		}
	}

	return checkReadOnly(layers.changedPaths(), versions)
}

// regenerateUnedited regenerates, from the layers, each of items whose
// php.ini nobody edited, when it differs from them or is missing, and notes
// in result whether it did. An error that wrote nothing returns no result.
func (s *Service) regenerateUnedited(ctx context.Context, items []importItem, result ImportResult) (ImportResult, error) {
	for i, item := range items {
		if item.target.edited {
			continue
		}

		minor := item.target.build.minor

		applied, err := s.refresh(ctx, minor, false)
		if failedWithoutWriting(err) {
			return ImportResult{}, err
		}

		result.Versions[i].Written, result.Versions[i].Took = writtenIn(applied, minor)

		if err != nil {
			return result, err
		}
	}

	return result, nil
}

// prepareImports prepares the import of each target of version.
func (s *Service) prepareImports(version string, global Layer) ([]importItem, error) {
	targets, err := s.importTargets(version)
	if err != nil {
		return nil, err
	}

	items := make([]importItem, 0, len(targets))

	for _, target := range targets {
		item, err := s.prepareImport(target, global)
		if err != nil {
			return nil, err
		}

		items = append(items, item)
	}

	return items, nil
}

// importTargets returns the versions that Import takes: version, which
// must be installed, or else every installed version whose php.ini was
// edited by hand.
func (s *Service) importTargets(version string) ([]importTarget, error) {
	_, builds, err := s.target(version)
	if err != nil {
		return nil, err
	}

	var targets []importTarget

	for _, b := range builds {
		text, err := os.ReadFile(b.iniPath())
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("read the php.ini of %s: %w", b.minor, err)
		}

		target := importTarget{build: b, text: text, edited: err == nil && Edited(text)}

		if version != "" || target.edited {
			targets = append(targets, target)
		}
	}

	return targets, nil
}

// prepareImport reads the php.ini of target against the one that phpv renders
// now from the layers, and makes the imports to the layer of its version
// in memory. A php.ini that nobody edited has nothing to import, and its
// layer stays as it is.
func (s *Service) prepareImport(target importTarget, global Layer) (importItem, error) {
	if !target.edited {
		return importItem{target: target, diff: iniDiff{imported: []ChangedName{}, leftOut: []LeftOut{}}}, nil
	}

	minor := target.build.minor

	layerPath, err := s.home.LayerPath(minor)
	if err != nil {
		return importItem{}, err
	}

	diff, err := s.diffTarget(target, global, layerPath)
	if err != nil {
		return importItem{}, err
	}

	layer, err := editLayer(layerPath, Change{Version: minor, Edits: importEditsOf(diff.imported)})
	if err != nil {
		return importItem{}, err
	}

	return importItem{target: target, diff: diff, layer: layer, writes: true}, nil
}

// diffTarget returns what the php.ini of target says beyond the one that
// phpv renders now from global and the layer of its version at layerPath.
func (s *Service) diffTarget(target importTarget, global Layer, layerPath string) (iniDiff, error) {
	version, err := ReadLayer(layerPath)
	if err != nil {
		return iniDiff{}, err
	}

	dlls, err := readDLLs(target.build.extDir())
	if err != nil {
		return iniDiff{}, err
	}

	base, merged, err := target.build.mergeLayersOver(dlls, global, version)
	if err != nil {
		return iniDiff{}, err
	}

	diff := diffIni(readIni(target.text), readIni(render(base, merged)), dlls)

	for i, entry := range diff.imported {
		if entry.Kind == KindSetting {
			diff.imported[i].Old = version.setting(entry.Name)
		}
	}

	return diff, nil
}

// importEditsOf returns the edits that put imported into a layer.
func importEditsOf(imported []ChangedName) []Edit {
	edits := make([]Edit, 0, len(imported))

	for _, entry := range imported {
		if entry.Kind == KindExtension {
			edits = append(edits, SetExtension{Name: entry.Name, On: *entry.Value == string(ExtensionOn)})

			continue
		}

		edits = append(edits, SetSetting{Directive: entry.Name, Value: *entry.Value})
	}

	return edits
}

// stageImports writes the new php.ini of each item that writes into a
// temporary file of its folder, and checks that PHP starts cleanly with
// it. On the first failure it removes every temporary file it wrote.
func (s *Service) stageImports(ctx context.Context, items []importItem, global Layer) ([]stagedIni, error) {
	var staged []stagedIni

	for _, item := range items {
		if !item.writes {
			continue
		}

		next, err := s.stageVersion(ctx, item.target.build, global, editedLayers{item.layer})
		if err != nil {
			return nil, errors.Join(importFailure(err, item.target), removeStaged(staged))
		}

		staged = append(staged, next)
	}

	return staged, nil
}

// importFailure returns err, a failure of a change that imports the php.ini
// of targets, as the *ImportCheckError of the first version whose startup
// check failed, when that version is one of them.
func importFailure(err error, targets ...importTarget) error {
	check, ok := errors.AsType[*CheckError](err)
	if !ok {
		return err
	}

	for _, target := range targets {
		if target.build.minor == check.Version {
			return &ImportCheckError{Path: target.build.iniPath(), Check: check}
		}
	}

	return err
}

// writeImports backs up the old php.ini of each item that writes, and notes
// the backup in the item, then writes the layers.
func writeImports(h home.Home, items []importItem) error {
	for i, item := range items {
		if item.writes {
			kept, err := keepIni(h, item.target.build, item.target.text)
			if err != nil {
				return err
			}

			items[i].backup = kept.path
		}
	}

	for _, item := range items {
		if item.writes {
			if err := item.layer.write(h); err != nil {
				return err
			}
		}
	}

	return nil
}

// importResult tells what Import did in each of items, once commit gave
// applied.
func importResult(items []importItem, applied ApplyResult) ImportResult {
	result := ImportResult{Versions: make([]ImportedVersion, 0, len(items))}

	for _, item := range items {
		version := ImportedVersion{
			Version:  item.target.build.minor,
			Imported: item.diff.imported,
			LeftOut:  item.diff.leftOut,
		}

		if item.writes {
			version.Backup = new(item.backup)
			version.Written, version.Took = writtenIn(applied, version.Version)
		}

		result.Versions = append(result.Versions, version)
	}

	return result
}

// writtenIn reports whether applied says the php.ini of minor was written,
// and how long PHP took to start cleanly with it.
func writtenIn(applied ApplyResult, minor string) (bool, time.Duration) {
	for _, version := range applied.Versions {
		if version.Version == minor {
			return version.Written, version.Took
		}
	}

	return false, 0
}
