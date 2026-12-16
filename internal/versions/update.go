package versions

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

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
	Error *updateFailure `json:"error"`

	// Notices are the extensions that the global layer turns on and the
	// new build lacks. Never nil, so JSON prints none as an empty array.
	Notices []notice `json:"notices"`

	// Source is the URL that served the build, and empty for a version
	// that downloaded nothing.
	Source string `json:"source"`

	// AsideLater is the folder of the old patch when a program still uses
	// it, so a later run removes it, and empty otherwise.
	AsideLater string `json:"aside_later"`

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

// updateFailure is the error of a version whose update failed, worded as
// phpv update <minor> words it.
type updateFailure struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Hint    string `json:"hint"`
}

// pendingUpdate is a version that phpv update looks at, with the latest
// build of its minor version when that build is newer.
type pendingUpdate struct {
	versionUpdate

	outdated bool
	build    phpbuild.Build
}

// update moves installed versions to their latest patch, as phpv update,
// steps 1 to 8, says, with the lock of the phpv folder held all along,
// after it cleans what earlier runs left. Before any download it stops on
// a php.ini edited by hand, unless forced. A version whose folder Windows
// does not let phpv move, or whose new build needs a VC++ runtime that
// Windows lacks, keeps its patch, and the others go on. So does one whose
// update fails, when no minor version limits the update: it comes back as
// failed, with its error, and a context that ends stops the update. The
// versions update newest first, and opts.steps hears each one when it ends,
// but the result keeps them in ascending order.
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

	pending, err := s.pendingUpdates(ctx, opts.minor)
	if err != nil {
		return updateResult{}, err
	}

	if !opts.force {
		if err := s.checkHandEdits(pending); err != nil {
			return updateResult{}, err
		}
	}

	if err := opts.steps.looking(); err != nil {
		return updateResult{}, err
	}

	return s.applyUpdates(ctx, pending, opts)
}

// pendingUpdates returns each version that phpv update looks at, minor or
// every installed one, with the latest build of each from the index,
// read once.
func (s *Service) pendingUpdates(ctx context.Context, minor string) ([]pendingUpdate, error) {
	minors, err := s.updateTargets(minor)
	if err != nil {
		return nil, err
	}

	index, err := s.fetchIndex(ctx)
	if err != nil {
		return nil, err
	}

	pending := make([]pendingUpdate, 0, len(minors))

	for _, minor := range minors {
		update, err := s.pendingUpdate(index, minor)
		if err != nil {
			return nil, err
		}

		pending = append(pending, update)
	}

	return pending, nil
}

// updateTargets returns the versions that phpv update looks at: minor,
// which must be installed, or every installed version, of which there
// must be one.
func (s *Service) updateTargets(minor string) ([]string, error) {
	installed, err := s.home.Installed()
	if err != nil {
		return nil, err
	}

	switch {
	case minor != "" && !slices.Contains(installed, minor):
		return nil, &notInstalledError{minor: minor}
	case minor != "":
		return []string{minor}, nil
	case len(installed) == 0:
		return nil, errNoVersions
	default:
		return installed, nil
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

// checkHandEdits returns a *phpini.EditedError that names each outdated
// version of pending whose php.ini was edited by hand, as phpv update,
// step 3, says. A version without a php.ini has no edit to lose.
func (s *Service) checkHandEdits(pending []pendingUpdate) error {
	var edited []phpini.EditedFile

	for _, update := range pending {
		if !update.outdated {
			continue
		}

		path := filepath.Join(s.home.VersionsDir(), update.Minor, "php.ini")

		text, err := os.ReadFile(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			return fmt.Errorf("read the php.ini of %s: %w", update.Minor, err)
		}

		if phpini.Edited(text) {
			edited = append(edited, phpini.EditedFile{Version: update.Minor, Path: path})
		}
	}

	if len(edited) > 0 {
		return &phpini.EditedError{Files: edited}
	}

	return nil
}

// applyUpdates moves each outdated version of pending to its build, newest
// first, and returns what happened to every version, in the order of
// pending. A version whose update fails keeps its patch and the others go
// on, unless opts names one version, or ctx ended: then the error is the
// error of the update. opts.steps hears each version as it ends.
func (s *Service) applyUpdates(ctx context.Context, pending []pendingUpdate, opts updateOptions) (updateResult, error) {
	result := updateResult{Versions: make([]versionUpdate, len(pending))}
	runtimes := &updateRuntime{offer: opts.offerRuntime}

	for i := len(pending) - 1; i >= 0; i-- {
		done, err := s.applyUpdate(ctx, pending[i], opts, runtimes)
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

	done, err := s.updateVersion(ctx, update, opts.steps, runtimes)
	if err == nil {
		return done, nil
	}

	if opts.minor != "" || ctx.Err() != nil {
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
func (s *Service) updateVersion(ctx context.Context, update pendingUpdate, st steps, runtimes *updateRuntime) (versionUpdate, error) {
	done := update.versionUpdate

	tracked := &tracking{steps: st}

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

	aside, skipped, err := s.swap(ctx, update.Minor, staging, st)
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

	done.Status, done.Notices = statusUpdated, noticesOf(skipped)
	if !aside.Remove() {
		done.AsideLater = aside.Path()
	}

	return done, nil
}

// swap prepares the staged build of minor, with the DLLs that the old
// build had and the new one lacks and a php.ini from the layers, sets the
// old folder aside and renames the staging folder into its place. It
// returns the set-aside folder and the extensions that the global layer
// turns on and the new build lacks. When the rename fails, it puts the old
// folder back, so the version never goes missing.
func (s *Service) swap(ctx context.Context, minor string, staging home.Staging, st steps) (home.Aside, []phpini.SkippedExtension, error) {
	dir := filepath.Join(s.home.VersionsDir(), minor)

	if err := copyMissingDLLs(filepath.Join(dir, "ext"), filepath.Join(staging.Dir(), "ext")); err != nil {
		return home.Aside{}, nil, err
	}

	generated, err := s.generate(ctx, st, minor, staging.Dir())
	if err != nil {
		return home.Aside{}, nil, err
	}

	aside, err := s.home.SetAsidePrevious(minor)
	if err != nil {
		return home.Aside{}, nil, err
	}

	if err := staging.Commit(); err != nil {
		return home.Aside{}, nil, errors.Join(err, s.home.Rename(aside.Path(), dir))
	}

	return aside, generated.Skipped, nil
}

// copyMissingDLLs copies into newExt each DLL of oldExt that newExt
// lacks, like a php_xdebug.dll added by hand, so a new patch keeps what
// the old one loaded. A missing oldExt has no DLL to keep.
func copyMissingDLLs(oldExt, newExt string) error {
	entries, err := os.ReadDir(oldExt)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	if err != nil {
		return fmt.Errorf("list the DLLs of %s: %w", oldExt, err)
	}

	for _, entry := range entries {
		if !entry.Type().IsRegular() || !strings.EqualFold(filepath.Ext(entry.Name()), ".dll") {
			continue
		}

		if err := copyMissing(filepath.Join(oldExt, entry.Name()), filepath.Join(newExt, entry.Name())); err != nil {
			return fmt.Errorf("keep %s: %w", entry.Name(), err)
		}
	}

	return nil
}

// copyMissing copies the file at from to to, unless a file is at to
// already, whatever the case of its name on Windows.
func copyMissing(from, to string) error {
	content, err := os.ReadFile(from)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(to), 0o750); err != nil {
		return err
	}

	file, err := os.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, fs.ErrExist) {
		return nil
	}

	if err != nil {
		return err
	}

	_, err = file.Write(content)

	return errors.Join(err, file.Close())
}
