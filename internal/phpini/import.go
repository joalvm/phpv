package phpini

import (
	"bytes"
	"context"
	"errors"
	"os"
	"time"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/home"
)

// ImportRequest asks to move the hand edits of php.ini into layers.
type ImportRequest struct {
	// Version is the minor version whose php.ini is imported, which must
	// be installed, or "" for every installed version whose php.ini was
	// edited by hand or is late (see Service.Stale). A version whose php.ini
	// nobody edited imports nothing: it is only regenerated, when its php.ini
	// is stale or missing.
	Version string
}

// ImportResult is what Import did in each version it took, and the
// document that phpv ini import prints.
type ImportResult struct {
	// Versions are the versions it took, sorted as numbers, and none when
	// no php.ini has hand edits or is late.
	Versions []ImportedVersion `json:"versions"`
	// Looked are the minor versions whose php.ini it looked at, oldest
	// first: the version that the request names, or every installed one.
	// Versions holds none for one that had nothing to take. The document
	// does not hold it.
	Looked []string `json:"-"`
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
	// Error is why the version kept its old php.ini after a failed rename,
	// as RegeneratedVersion.Error says, and nil for any other version.
	Error *console.Failure `json:"error"`
	// Took is how long PHP took to start cleanly with the new php.ini, when
	// it was written. The document does not hold it.
	Took time.Duration `json:"-"`
}

// importTarget is a version that Import takes, with its php.ini.
type importTarget struct {
	build build
	// text is its php.ini, and nil when it has none.
	text []byte
	// edited reports whether the php.ini was edited by hand. A php.ini
	// that phpv did not generate counts as edited, and a missing one does
	// not.
	edited bool
}

// versionImport is what Import or Migrate does in one version.
type versionImport struct {
	target importTarget
	// diff is what its php.ini says beyond the layers. Migrate takes out of
	// imported the entries that go to the global layer.
	diff iniDiff
	// backup is the file that keeps its php.ini, once writeBackups wrote
	// it, or nil for a php.ini with no hand edits, which needs none.
	backup *string
}

// Import moves the hand edits of a php.ini into the layer of its version,
// as the spec's Import says, and regenerates the php.ini from the layers.
// It takes the version of req or, without one, every installed version
// whose php.ini was edited by hand or is late. Each target is read against the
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
	targets, looked, err := s.importTargets(req.Version)
	if err != nil || len(targets) == 0 {
		return ImportResult{Versions: []ImportedVersion{}, Looked: looked}, err
	}

	versions, err := s.diffTargets(targets)
	if err != nil {
		return ImportResult{}, err
	}

	// Force passes the hand edits that the import takes, and writeBackups
	// stops at any other.
	applied, err := s.applyThen(ctx, importChanges(versions), ApplyOptions{Force: true},
		func() error { return writeBackups(s.home, versions) })
	if failedWithoutWriting(err) {
		return ImportResult{}, importFailure(err, targets...)
	}

	return ImportResult{Versions: importedIn(versions, applied), Looked: looked}, err
}

// importTargets returns the versions that Import takes: version, which
// must be installed, or else every installed version whose php.ini was
// edited by hand or is late. It returns too the minor versions whose php.ini
// it looked at.
func (s *Service) importTargets(version string) ([]importTarget, []string, error) {
	_, builds, err := s.target(version)
	if err != nil {
		return nil, nil, err
	}

	var targets []importTarget

	looked := make([]string, 0, len(builds))

	for _, b := range builds {
		target, taken, err := s.importTargetOf(b, version)
		if err != nil {
			return nil, nil, err
		}

		looked = append(looked, b.minor)

		if taken {
			targets = append(targets, target)
		}
	}

	return targets, looked, nil
}

// importTargetOf returns b with its php.ini, and whether Import takes it:
// when version names it, or when its php.ini was edited by hand or is late.
func (s *Service) importTargetOf(b build, version string) (importTarget, bool, error) {
	text, found, err := b.currentIni()
	if err != nil {
		return importTarget{}, false, err
	}

	target := importTarget{build: b, text: text, edited: found && Edited(text)}
	if version != "" || target.edited {
		return target, true, nil
	}

	late, err := s.isStale(b)

	return target, late, err
}

// diffTargets reads each of targets against the php.ini that phpv renders
// now from the layers. A php.ini that nobody edited has nothing to import.
func (s *Service) diffTargets(targets []importTarget) ([]versionImport, error) {
	versions := make([]versionImport, 0, len(targets))

	for _, target := range targets {
		diff := iniDiff{imported: []ChangedName{}, leftOut: []LeftOut{}}

		if target.edited {
			var err error
			if diff, err = s.diffTarget(target); err != nil {
				return nil, err
			}
		}

		versions = append(versions, versionImport{target: target, diff: diff})
	}

	return versions, nil
}

// diffTarget returns what the php.ini of target says beyond the one that
// phpv renders now from the layers.
func (s *Service) diffTarget(target importTarget) (iniDiff, error) {
	global, version, err := s.readLayers(target.build.minor)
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

// importChanges returns the change of the layer of each of versions.
func importChanges(versions []versionImport) []Change {
	changes := make([]Change, 0, len(versions))

	for _, v := range versions {
		changes = append(changes, Change{Version: v.target.build.minor, Edits: importEditsOf(v.diff.imported)})
	}

	return changes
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

// writeBackups keeps the php.ini of each of versions that has hand edits in a
// backup beside it, and notes the backup in the version. It stops with an
// *EditedError at a php.ini that is not the one that the import read: what
// someone wrote while PHP checked the new ones is in no layer. When it stops,
// it removes the backups it wrote, so it leaves nothing behind.
func writeBackups(h home.Home, versions []versionImport) error {
	if err := checkUnchanged(versions); err != nil {
		return err
	}

	var written []string

	for i, v := range versions {
		if !v.target.edited {
			continue
		}

		kept, err := keepIni(h, v.target.build, v.target.text)
		if err != nil {
			return errors.Join(err, removeFiles(written))
		}

		if kept.created {
			written = append(written, kept.path)
		}

		versions[i].backup = &kept.path
	}

	return nil
}

// checkUnchanged returns an *EditedError that names each of versions whose
// php.ini is no longer the text that the import read.
func checkUnchanged(versions []versionImport) error {
	var edited []EditedFile

	for _, v := range versions {
		text, _, err := v.target.build.currentIni()
		if err != nil {
			return err
		}

		if !bytes.Equal(text, v.target.text) {
			edited = append(edited, EditedFile{Version: v.target.build.minor, Path: v.target.build.iniPath()})
		}
	}

	if len(edited) > 0 {
		return &EditedError{Files: edited}
	}

	return nil
}

// removeFiles removes each of paths, and joins the errors.
func removeFiles(paths []string) error {
	var errs []error

	for _, path := range paths {
		errs = append(errs, os.Remove(path))
	}

	return errors.Join(errs...)
}

// importedIn tells what an import did in each of versions, once the writes
// gave applied.
func importedIn(versions []versionImport, applied ApplyResult) []ImportedVersion {
	imported := make([]ImportedVersion, 0, len(versions))

	for _, v := range versions {
		minor := v.target.build.minor
		written, took := writtenIn(applied, minor)

		imported = append(imported, ImportedVersion{
			Version:  minor,
			Imported: v.diff.imported,
			LeftOut:  v.diff.leftOut,
			Backup:   v.backup,
			Written:  written,
			Took:     took,
		})
	}

	return imported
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
