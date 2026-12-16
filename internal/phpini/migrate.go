package phpini

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"slices"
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

	// Force passes the php.ini files that the migration takes, and it is
	// for backups to stop at an edit that someone made in the meantime.
	backups := func() error {
		if err := checkHandEdits(others); err != nil {
			return err
		}

		return writeBackups(s.home, versions)
	}

	applied, err := s.applyThen(ctx, migrationChanges(versions, global), ApplyOptions{Force: true}, backups)
	if failedWithoutWriting(err) {
		return MigrateResult{}, importFailure(err, targets...)
	}

	return MigrateResult{Versions: importedIn(versions, applied), Global: global}, err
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
		text, found, err := b.currentIni()
		if err != nil {
			return nil, nil, err
		}

		if _, _, hashed := cutHashLine(text); found && !hashed {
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
func (s *Service) planMigration(targets []importTarget) ([]versionImport, []ChangedName, error) {
	versions, err := s.diffTargets(targets)
	if err != nil {
		return nil, nil, err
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
func commonEntries(versions []versionImport) []ChangedName {
	common := []ChangedName{}

	for _, entry := range versions[0].diff.imported {
		if !slices.ContainsFunc(versions[1:], func(v versionImport) bool { return !hasEntry(v.diff.imported, entry) }) {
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
func migrationChanges(versions []versionImport, global []ChangedName) []Change {
	return append([]Change{{Edits: importEditsOf(global)}}, importChanges(versions)...)
}
