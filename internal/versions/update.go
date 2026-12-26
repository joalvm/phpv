package versions

import (
	"context"
	"errors"
	"path/filepath"
	"slices"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
)

// What phpv update did with a version, as phpv update --json prints it.
const (
	// statusCurrent is a version that has the latest patch already.
	statusCurrent = "current"

	// statusUpdated is a version moved to the latest patch.
	statusUpdated = "updated"

	// statusKept is a version that keeps its patch, for the reason that
	// its reason says.
	statusKept = "kept"

	// statusFailed is a version whose update failed, so it keeps its patch:
	// its reason is the code of the error, and its error says what went
	// wrong.
	statusFailed = "failed"
)

// Why a version kept its patch, as phpv update --json says it.
const (
	// reasonVersionInUse is a folder that Windows does not let phpv move
	// while a terminal or a program works in it.
	reasonVersionInUse = "version_in_use"

	// reasonVCRuntimeMissing is a new build that needs a VC++ runtime that
	// Windows still lacks after the offer to install it.
	reasonVCRuntimeMissing = "vc_runtime_missing"
)

// updateOptions says what phpv update updates.
type updateOptions struct {
	// minor is the version to update, like 8.5. Empty updates every
	// installed version.
	minor string

	// force overwrites a php.ini edited by hand.
	force bool

	// steps hears the update: that it looks for patches, each source that a
	// download is tried from, and each version when it ends. An error of
	// steps stops the update.
	steps steps

	// offerRuntime is called when the VC++ runtime of Windows does not
	// serve a staged build, before anything starts it, and at most once
	// per update.
	offerRuntime runtimeOffer
}

// updateResult is what phpv update did, as phpv update --json prints it.
type updateResult struct {
	Versions []versionUpdate `json:"versions"`

	// VCRuntime is the VC++ runtime that the new builds need, the one that
	// Windows serves worst, and what the offer to install it came to.
	VCRuntime vcRuntimeResult `json:"vc_runtime"`

	// Composer is what the update of composer.phar came to.
	Composer composerUpdateResult `json:"composer"`
}

// incomplete reports whether a version kept its old patch or failed, which
// ends phpv update with exit code 1.
func (r updateResult) incomplete() bool {
	return slices.ContainsFunc(r.Versions, func(v versionUpdate) bool { return v.Status == statusKept || v.Status == statusFailed })
}

// versionUpdate is what phpv update did with one version.
type versionUpdate struct {
	Minor string `json:"minor"`

	// From is the patch the version had, empty when phpv cannot read it.
	From string `json:"from"`

	// To is the latest patch. A version kept on its patch did not reach
	// it.
	To string `json:"to"`

	Status string `json:"status"`

	// Reason says why a version kept its patch, or the code of the error
	// that failed its update, and is empty for any other status.
	Reason string `json:"reason"`

	// Error is what failed the update of a version, as phpv update <minor>
	// reports it for the same failure, and nil for any other status.
	Error *console.Failure `json:"error"`

	// Notices are the extensions that the global layer turns on and the
	// new build lacks. Never nil, so JSON prints none as an empty array.
	Notices []notice `json:"notices"`

	// Source is the URL that served the build, and empty for a version
	// that downloaded nothing.
	Source string `json:"source"`

	// AsideLater is the folder of the old patch when a program still uses
	// it, so a later run removes it, and empty otherwise.
	AsideLater string `json:"aside_later"`

	// Repaired reports a damaged version that the update installed over its
	// folder, and Backup is the file that keeps the php.ini it had, edited by
	// hand, that a repair or a forced update replaced, or nil.
	Repaired bool    `json:"repaired"`
	Backup   *string `json:"backup"`

	// heldFolder is the folder of a kept version, which a terminal or a
	// program holds, and runtime the check that the runtime of Windows
	// failed, for a version kept for its VC++ runtime. Only the text
	// output tells them.
	heldFolder string
	runtime    vcRuntimeResult

	// err is the error that failed the update, which the command words with
	// the error table of the run.
	err error
}

// pendingUpdate is a version that phpv update looks at, with the latest
// build of its minor version when that build is newer.
type pendingUpdate struct {
	versionUpdate

	outdated bool
	build    phpbuild.Build

	// damaged reports a version without php.exe, which the update installs
	// again, and unbuilt is why it cannot, for one that nothing publishes.
	damaged bool
	unbuilt error
}

// update moves installed versions to their latest patch, as phpv update,
// steps 1 to 8, says, with the lock of the phpv folder held all along,
// after it cleans what earlier runs left. Before any download it stops on a
// php.ini that is read-only, or edited by hand unless forced. A version whose
// folder Windows does not let phpv move, or whose new build needs a VC++
// runtime that Windows lacks, keeps its patch, and the others go on. So does
// one whose update fails, when no minor version limits the update: it comes
// back as failed, with its error, and a context that ends stops the update.
// opts.steps hears that phpv looks for patches before it asks for them, and
// each version when it ends.
func (s *Service) update(ctx context.Context, opts updateOptions) (result updateResult, err error) {
	if opts.minor != "" {
		if _, err := s.home.VersionPath(opts.minor); err != nil {
			return updateResult{}, err
		}
	}

	lock, err := s.home.Lock(ctx)
	if err != nil {
		return updateResult{}, err
	}

	defer func() { err = errors.Join(err, lock.Release()) }()

	if _, err := s.home.Clean(); err != nil {
		return updateResult{}, err
	}

	pending, err := s.pendingUpdates(ctx, opts)
	if err != nil {
		return updateResult{}, err
	}

	if err := s.checkPHPIni(pending, opts); err != nil {
		return updateResult{}, err
	}

	return s.applyUpdates(ctx, pending, opts)
}

// pendingUpdates returns each version that phpv update looks at, the one of
// opts or every installed one, with the latest build of each from the index,
// read once. opts.steps hears of it before the index is asked for.
func (s *Service) pendingUpdates(ctx context.Context, opts updateOptions) ([]pendingUpdate, error) {
	minors, damaged, err := s.updateTargets(opts.minor)
	if err != nil {
		return nil, err
	}

	if err := opts.steps.looking(); err != nil {
		return nil, err
	}

	index, err := s.fetchIndex(ctx)
	if err != nil {
		return nil, err
	}

	pending := make([]pendingUpdate, 0, len(minors))

	for _, minor := range minors {
		var update pendingUpdate

		if _, broken := damaged[minor]; broken {
			update, err = s.pendingRepair(ctx, index, minor)
		} else {
			update, err = s.pendingUpdate(index, minor)
		}

		if err != nil {
			return nil, err
		}

		pending = append(pending, update)
	}

	return pending, nil
}

// updateTargets returns the versions that phpv update looks at, oldest
// first: minor, which phpv must hold, or every installed or damaged version,
// of which there must be one. It returns the damaged versions too.
func (s *Service) updateTargets(minor string) ([]string, map[string]home.DamagedVersion, error) {
	held, damaged, err := s.heldVersions()
	if err != nil {
		return nil, nil, err
	}

	switch {
	case minor != "" && !slices.Contains(held, minor):
		return nil, nil, &notInstalledError{minor: minor}
	case minor != "":
		return []string{minor}, damaged, nil
	case len(held) == 0:
		return nil, nil, errNoVersions
	default:
		return held, damaged, nil
	}
}

// pendingUpdate returns minor with its patch and the latest build of the
// index. A version that nothing publishes has nothing newer, and one
// whose patch cannot be read can only get better.
func (s *Service) pendingUpdate(index phpbuild.Index, minor string) (pendingUpdate, error) {
	from := s.patch(minor)

	build, err := index.Find(minor)
	if _, unpublished := errors.AsType[*phpbuild.NoBuildError](err); unpublished {
		return pendingUpdate{versionUpdate: currentVersion(minor, from, from)}, nil
	}

	if err != nil {
		return pendingUpdate{}, err
	}

	update := currentVersion(minor, from, build.Version.String())
	if from != "" && !isOlder(from, build.Version) {
		return pendingUpdate{versionUpdate: update}, nil
	}

	return pendingUpdate{versionUpdate: update, outdated: true, build: build}, nil
}

// currentVersion returns minor, at the patch from, as up to date with the
// latest patch to, until phpv update moves it.
func currentVersion(minor, from, to string) versionUpdate {
	return versionUpdate{Minor: minor, From: from, To: to, Status: statusCurrent, Notices: []notice{}}
}

// checkPHPIni returns what stops an update at the php.ini of the outdated
// versions of pending, as phpv update, step 3, says: a *phpini.EditedError
// that names each one edited by hand, unless opts.force, and otherwise a
// *home.ReadOnlyError for one that is read-only. The php.ini of a damaged
// version does not stop: its repair keeps it.
func (s *Service) checkPHPIni(pending []pendingUpdate, opts updateOptions) error {
	var minors []string

	for _, update := range pending {
		if update.outdated && !update.damaged {
			minors = append(minors, update.Minor)
		}
	}

	if !opts.force {
		if err := s.ini.CheckHandEdits(minors); err != nil {
			return err
		}
	}

	return s.ini.CheckReadOnly(minors)
}

// applyUpdates moves each outdated version of pending to its build, one after
// the other, and returns what happened to every version, in the same order. A
// version whose update fails keeps its patch and the others go on, unless
// opts names one version, or ctx ended: then the error is the error of the
// update. opts.steps hears each version as it ends.
func (s *Service) applyUpdates(ctx context.Context, pending []pendingUpdate, opts updateOptions) (updateResult, error) {
	result := updateResult{Versions: make([]versionUpdate, len(pending))}
	runtimes := &updateRuntime{offer: opts.offerRuntime}

	for i, update := range pending {
		done, err := s.applyUpdate(ctx, update, opts, runtimes)
		if err != nil {
			return updateResult{}, err
		}

		result.Versions[i] = done

		if err := opts.steps.ended(done); err != nil {
			return updateResult{}, err
		}
	}

	result.VCRuntime = runtimes.result()

	return result, nil
}

// applyUpdate moves update to its build when it is outdated, and returns
// what happened to it. The error of a version that fails is the version
// failed, unless opts names one version or ctx ended.
func (s *Service) applyUpdate(ctx context.Context, update pendingUpdate, opts updateOptions, runtimes *updateRuntime) (versionUpdate, error) {
	if !update.outdated {
		return update.versionUpdate, nil
	}

	done, err := s.updateVersion(ctx, update, opts, runtimes)
	if err == nil {
		return done, nil
	}

	if opts.minor != "" || ctx.Err() != nil || errors.Is(err, download.ErrInterrupted) {
		return versionUpdate{}, err
	}

	return failedUpdate(update.versionUpdate, err), nil
}

// failedUpdate returns update as a version that keeps its patch because err
// failed its update.
func failedUpdate(update versionUpdate, err error) versionUpdate {
	update.Status, update.err = statusFailed, err

	return update
}

// updateVersion moves an outdated version to its build, as phpv update,
// steps 5 to 8, says. When the VC++ runtime does not serve the staged
// build after the offer, or when Windows does not let phpv set the old
// folder aside, it removes the staging folder and the version keeps its
// patch.
func (s *Service) updateVersion(ctx context.Context, update pendingUpdate, opts updateOptions, runtimes *updateRuntime) (versionUpdate, error) {
	if update.unbuilt != nil {
		return versionUpdate{}, update.unbuilt
	}

	done := update.versionUpdate

	tracked := &tracking{steps: opts.steps}

	staging, vc, err := s.stageServed(ctx, update.Minor, update.build, tracked, runtimes.offerOnce)
	if err != nil {
		return versionUpdate{}, err
	}

	done.Source = tracked.url

	runtimes.note(vc)

	if !vc.Enough {
		if err := staging.Discard(); err != nil {
			return versionUpdate{}, err
		}

		done.Status, done.Reason, done.runtime = statusKept, reasonVCRuntimeMissing, vc

		return done, nil
	}

	placed, err := s.swap(ctx, update, staging, opts)
	if err != nil {
		if discardErr := staging.Discard(); discardErr != nil {
			return versionUpdate{}, errors.Join(err, discardErr)
		}

		inUse, ok := errors.AsType[*home.InUseError](err)
		if !ok {
			return versionUpdate{}, err
		}

		done.Status, done.Reason, done.heldFolder = statusKept, reasonVersionInUse, inUse.Path

		return done, nil
	}

	done.Status, done.Notices = statusUpdated, noticesOf(placed.generated.Skipped)
	done.Repaired, done.Backup, done.AsideLater = placed.repaired, placed.backup, placed.asideLater

	return done, nil
}

// swap prepares the staged build of update, with the DLLs that the old
// build had and the new one lacks, the backups of the old php.ini files and
// a php.ini from the layers, sets the old folder aside, renames the staging
// folder into its place and removes the old folder. When the rename fails,
// it puts the old folder back, so the version never goes missing. A damaged
// version is repaired instead, as phpv install does.
//
// The download and the VC++ question leave time to edit the php.ini by hand
// or to protect it, so swap looks at it again right before the old folder
// goes: an edit stops it, without the force of opts, which keeps a backup of
// it instead, and a read-only file stops it always.
func (s *Service) swap(ctx context.Context, update pendingUpdate, staging home.Staging, opts updateOptions) (placedBuild, error) {
	if update.damaged {
		return s.place(ctx, opts.steps, update.Minor, staging)
	}

	minor := update.Minor
	dir := filepath.Join(s.home.VersionsDir(), minor)

	if err := copyMissingFiles(filepath.Join(dir, "ext"), filepath.Join(staging.Dir(), "ext"), isDLL); err != nil {
		return placedBuild{}, err
	}

	if err := copyMissingFiles(dir, staging.Dir(), phpini.IsBackup); err != nil {
		return placedBuild{}, err
	}

	generated, err := s.generate(ctx, opts.steps, minor, staging.Dir())
	if err != nil {
		return placedBuild{}, err
	}

	if err := s.checkPHPIni([]pendingUpdate{update}, opts); err != nil {
		return placedBuild{}, err
	}

	backup, err := s.keepForced(dir, staging.Dir(), opts)
	if err != nil {
		return placedBuild{}, err
	}

	aside, err := s.home.SetAsidePrevious(minor)
	if err != nil {
		return placedBuild{}, err
	}

	if err := staging.Commit(); err != nil {
		return placedBuild{}, errors.Join(err, s.home.Rename(aside.Path(), dir))
	}

	placed := placedBuild{generated: generated, backup: backup}
	if !aside.Remove() {
		placed.asideLater = aside.Path()
	}

	return placed, nil
}

// keepForced keeps the php.ini of the folder dir that a forced update
// overwrites, when it was edited by hand, in the folder staging of the new
// build, which takes the place of dir. It returns the path that the backup has
// then, or nil when there was nothing to keep.
func (s *Service) keepForced(dir, staging string, opts updateOptions) (*string, error) {
	if !opts.force {
		return nil, nil
	}

	kept, err := s.ini.KeepIni(dir, staging)
	if err != nil || kept == "" {
		return nil, err
	}

	path := filepath.Join(dir, kept)

	return &path, nil
}
