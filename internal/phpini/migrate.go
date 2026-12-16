package phpini

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"

	"github.com/joalvm/phpv/internal/home"
)

// powerShellMark starts the comment line that the PowerShell phpv writes
// before the block it appends to a php.ini.
const powerShellMark = "; phpv:"

// PowerShellBlock reports whether text, the content of a php.ini, is one
// that the PowerShell phpv left: it has no phpv-hash line, and a line that
// starts with the comment "; phpv:", which opens the block that the
// PowerShell phpv appended.
func PowerShellBlock(text []byte) bool {
	if _, _, hashed := cutHashLine(text); hashed {
		return false
	}

	for line := range bytes.Lines(text) {
		if bytes.HasPrefix(line, []byte(powerShellMark)) {
			return true
		}
	}

	return false
}

// MigrateResult is what Migrate did: the versions whose php.ini it
// imported, as Import reports them, and the names that went to the global
// layer. Both lists are empty, never nil, so each prints as [].
type MigrateResult struct {
	// Versions are the versions whose php.ini had no phpv-hash line, sorted
	// as numbers. Each holds, in Imported, what stayed in the layer of the
	// version, and the rest went to the global layer.
	Versions []ImportedVersion `json:"versions"`
	// Global are the names that went to the global layer.
	Global []ChangedName `json:"global"`
}

// migratedVersion is what Migrate does in one version whose php.ini has no
// phpv-hash line.
type migratedVersion struct {
	target importTarget
	// diff is what its php.ini says beyond the layers, with the entries
	// that go to the global layer taken out of imported.
	diff iniDiff
	// backup is the file that keeps its php.ini, once writeBackups wrote
	// it.
	backup string
}

// Migrate moves the php.ini files of a PowerShell phpv installation into
// layers, as steps 1 to 3 of the spec's Migration say, under the lock of
// the phpv folder. It imports, as Import does and without writing yet,
// every installed version whose php.ini has no phpv-hash line. While
// config\global.toml does not exist, what every imported version has with
// the same value goes to the global layer, and the rest stays in each
// version layer; when the file exists, every value stays in its version
// layer. Then it backs up each imported php.ini and regenerates every
// installed version, from one change of every layer, over the php.ini files
// that have no phpv-hash line.
//
// PHP must start cleanly with every new php.ini before Migrate writes
// anything: one that does not stops it with an *ImportCheckError, or with
// the *CheckError of a version that it does not import, and no layer, no
// php.ini and no backup changes. A php.ini that phpv generated and someone
// edited stops it with an *EditedError that names it, as ApplyChanges does, and a
// failed rename returns the result with a *RenameError. Without a php.ini
// that lacks the phpv-hash line, Migrate changes nothing and returns empty
// lists, so a second run migrates nothing.
func (s *Service) Migrate(ctx context.Context) (MigrateResult, error) {
	return withLock(ctx, s, func() (MigrateResult, error) { return s.migrate(ctx) })
}

// migrate is Migrate with the lock held.
func (s *Service) migrate(ctx context.Context) (MigrateResult, error) {
	if _, err := s.home.Clean(); err != nil {
		return MigrateResult{}, err
	}

	targets, others, err := s.migrationTargets()
	if err != nil {
		return MigrateResult{}, err
	}

	if len(targets) == 0 {
		return MigrateResult{Versions: []ImportedVersion{}, Global: []ChangedName{}}, nil
	}

	// A php.ini that phpv generated and someone edited is no part of the
	// migration, and Force must not overwrite it.
	if err := checkHandEdits(others); err != nil {
		return MigrateResult{}, err
	}

	versions, global, err := s.planMigration(targets)
	if err != nil {
		return MigrateResult{}, err
	}

	backups := func() error { return writeBackups(s.home, versions) }

	applied, err := s.applyThen(ctx, migrationChanges(versions, global), ApplyOptions{Force: true}, backups)
	if failedWithoutWriting(err) {
		return MigrateResult{}, importFailure(err, targets...)
	}

	return migrateResult(versions, global, applied), err
}

// migrationTargets returns the installed versions whose php.ini has no
// phpv-hash line, with their php.ini, and the other installed versions.
func (s *Service) migrationTargets() ([]importTarget, []build, error) {
	_, builds, err := s.target("")
	if err != nil {
		return nil, nil, err
	}

	var (
		targets []importTarget
		others  []build
	)

	for _, b := range builds {
		text, err := os.ReadFile(b.iniPath())
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return nil, nil, fmt.Errorf("read the php.ini of %s: %w", b.minor, err)
		}

		if _, _, hashed := cutHashLine(text); err == nil && !hashed {
			targets = append(targets, importTarget{build: b, text: text, edited: true})

			continue
		}

		others = append(others, b)
	}

	return targets, others, nil
}

// planMigration reads each of targets against the php.ini that phpv renders
// now from the layers, and splits what they say between the global layer
// and the layer of each version. The global layer takes what every target
// has with the same value, but only while it does not exist yet.
func (s *Service) planMigration(targets []importTarget) ([]migratedVersion, []ChangedName, error) {
	global, err := ReadLayer(s.home.GlobalLayerPath())
	if err != nil {
		return nil, nil, err
	}

	versions := make([]migratedVersion, 0, len(targets))

	for _, target := range targets {
		layerPath, err := s.home.LayerPath(target.build.minor)
		if err != nil {
			return nil, nil, err
		}

		diff, err := s.diffTarget(target, global, layerPath)
		if err != nil {
			return nil, nil, err
		}

		versions = append(versions, migratedVersion{target: target, diff: diff})
	}

	_, err = os.Stat(s.home.GlobalLayerPath())
	if err == nil || !errors.Is(err, fs.ErrNotExist) {
		return versions, []ChangedName{}, err
	}

	common := commonEntries(versions)
	for i := range versions {
		versions[i].diff.imported = slices.DeleteFunc(versions[i].diff.imported, func(entry ChangedName) bool {
			return hasEntry(common, entry)
		})
	}

	return versions, common, nil
}

// commonEntries returns the entries that every one of versions imports
// with the same value, in the order of the first.
func commonEntries(versions []migratedVersion) []ChangedName {
	common := []ChangedName{}

	for _, entry := range versions[0].diff.imported {
		if !slices.ContainsFunc(versions[1:], func(v migratedVersion) bool { return !hasEntry(v.diff.imported, entry) }) {
			common = append(common, entry)
		}
	}

	return common
}

// hasEntry reports whether entries holds want: the same kind and name, with
// the same value.
func hasEntry(entries []ChangedName, want ChangedName) bool {
	return slices.ContainsFunc(entries, func(entry ChangedName) bool {
		return entry.Kind == want.Kind && entry.Name == want.Name && *entry.Value == *want.Value
	})
}

// migrationChanges returns the change of every layer: the global layer
// takes global, even when that is nothing, so it reaches every installed
// version, and each version layer takes what stayed in it.
func migrationChanges(versions []migratedVersion, global []ChangedName) []Change {
	changes := []Change{{Edits: importEditsOf(global)}}

	for _, v := range versions {
		changes = append(changes, Change{Version: v.target.build.minor, Edits: importEditsOf(v.diff.imported)})
	}

	return changes
}

// writeBackups keeps the php.ini of each of versions in a backup beside it,
// and notes the backup in the version. When one backup cannot be written, it
// removes the ones it wrote, so a migration that stops leaves nothing
// behind.
func writeBackups(h home.Home, versions []migratedVersion) error {
	var written []string

	for i, v := range versions {
		kept, err := keepIni(h, v.target.build, v.target.text)
		if err != nil {
			return errors.Join(err, removeFiles(written))
		}

		if kept.created {
			written = append(written, kept.path)
		}

		versions[i].backup = kept.path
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

// migrateResult tells what Migrate did in each of versions and in the
// global layer, once the writes gave applied.
func migrateResult(versions []migratedVersion, global []ChangedName, applied ApplyResult) MigrateResult {
	result := MigrateResult{Versions: make([]ImportedVersion, 0, len(versions)), Global: global}

	for _, v := range versions {
		minor := v.target.build.minor
		written, took := writtenIn(applied, minor)

		result.Versions = append(result.Versions, ImportedVersion{
			Version:  minor,
			Imported: v.diff.imported,
			LeftOut:  v.diff.leftOut,
			Backup:   new(v.backup),
			Written:  written,
			Took:     took,
		})
	}

	return result
}
