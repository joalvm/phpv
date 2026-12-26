package versions

import (
	"context"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
)

// placedBuild is what putting a staged build in the place of its version did.
type placedBuild struct {
	generated phpini.GenerateResult

	// repaired reports that the version was damaged.
	repaired bool

	// backup is the file that keeps the php.ini that a damaged version had,
	// or that a forced update replaced, or nil when it had nothing to keep.
	backup *string

	// asideLater is the folder that the build took the place of when a
	// program still uses it, so a later run removes it, and empty otherwise.
	asideLater string
}

// damagedVersions returns the damaged versions by their minor version.
func (s *Service) damagedVersions() (map[string]home.DamagedVersion, error) {
	damaged, err := s.home.Damaged()
	if err != nil {
		return nil, err
	}

	byMinor := make(map[string]home.DamagedVersion, len(damaged))
	for _, version := range damaged {
		byMinor[version.Minor] = version
	}

	return byMinor, nil
}

// place generates the php.ini of the build in staging and puts the build in
// the folder of minor, which has none, or is damaged.
func (s *Service) place(ctx context.Context, st steps, minor string, staging home.Staging) (placedBuild, error) {
	damaged, err := s.damagedVersions()
	if err != nil {
		return placedBuild{}, err
	}

	if broken, ok := damaged[minor]; ok {
		return s.repair(ctx, st, broken, staging)
	}

	generated, err := s.generate(ctx, st, minor, staging.Dir())
	if err != nil {
		return placedBuild{}, err
	}

	return placedBuild{generated: generated}, staging.Commit()
}

// repair puts the build in staging in the place of damaged, with what the
// user had there: the DLLs of ext that the build lacks, the copies of its
// php.ini, and one more copy when its php.ini holds what phpv cannot write
// again. When a step fails, the damaged folder stays as it was.
func (s *Service) repair(ctx context.Context, st steps, damaged home.DamagedVersion, staging home.Staging) (placedBuild, error) {
	kept, err := s.carry(damaged.Path, staging.Dir())
	if err != nil {
		return placedBuild{}, err
	}

	generated, err := s.generate(ctx, st, damaged.Minor, staging.Dir())
	if err != nil {
		return placedBuild{}, err
	}

	dir, err := s.home.VersionPath(damaged.Minor)
	if err != nil {
		return placedBuild{}, err
	}

	asideLater, err := s.replace(damaged.Minor, dir, staging)
	if err != nil {
		return placedBuild{}, err
	}

	placed := placedBuild{generated: generated, repaired: true, asideLater: asideLater}

	if kept != "" {
		path := filepath.Join(dir, kept)
		placed.backup = &path
	}

	return placed, nil
}

// carry copies from the folder from to the folder to of a new build what
// the user added or changed there, and returns the name of the file that now
// keeps the php.ini of from, or "".
func (s *Service) carry(from, to string) (string, error) {
	if err := copyMissingFiles(filepath.Join(from, "ext"), filepath.Join(to, "ext"), isDLL); err != nil {
		return "", err
	}

	if err := copyMissingFiles(from, to, phpini.IsBackup); err != nil {
		return "", err
	}

	return s.ini.KeepIni(from, to)
}

// replace secures the build of staging, so a run that is cut short loses
// nothing, sets the folder dir of minor aside, puts the build there, and
// removes what it set aside. It returns that folder when a program still uses
// it. A version without a folder has nothing to set aside: what it had is in
// a .prev- folder, which the next run removes once the build is in place.
func (s *Service) replace(minor, dir string, staging home.Staging) (string, error) {
	secured, err := staging.Secure()
	if err != nil {
		return "", err
	}

	aside, err := s.home.SetAside(minor)
	if errors.Is(err, fs.ErrNotExist) {
		if err := secured.Commit(); err != nil {
			return "", errors.Join(err, secured.Discard())
		}

		return "", nil
	}

	if err != nil {
		return "", errors.Join(err, secured.Discard())
	}

	if err := secured.Commit(); err != nil {
		return "", errors.Join(err, s.putBack(aside, dir, secured))
	}

	if !aside.Remove() {
		return aside.Path(), nil
	}

	return "", nil
}

// putBack returns the damaged folder of aside to dir, and discards the build
// of secured. When the damaged folder cannot go back, the build stays: the
// next run puts it in place.
func (s *Service) putBack(aside home.Aside, dir string, secured home.Staging) error {
	if err := s.home.Rename(aside.Path(), dir); err != nil {
		return err
	}

	return secured.Discard()
}

// pendingRepair returns the damaged version minor with the latest build of
// the index, which phpv update installs over it. One that nothing publishes
// fails with the error of phpv install.
func (s *Service) pendingRepair(ctx context.Context, index phpbuild.Index, minor string) (pendingUpdate, error) {
	update := pendingUpdate{versionUpdate: currentVersion(minor, "", ""), outdated: true, damaged: true}

	build, err := index.Find(minor)
	if _, unpublished := errors.AsType[*phpbuild.NoBuildError](err); unpublished {
		update.unbuilt = s.notPublished(ctx, err)

		return update, nil
	}

	if err != nil {
		return pendingUpdate{}, err
	}

	update.To, update.build = build.Version.String(), build

	return update, nil
}
