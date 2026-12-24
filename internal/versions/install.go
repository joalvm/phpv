package versions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
)

// noticeMissingDLL is the code of the notice of an extension that the
// global layer turns on and a build lacks.
const noticeMissingDLL = "missing_dll"

// installResult is what phpv install did, as phpv install --json prints
// it.
type installResult struct {
	Minor string `json:"minor"`

	// Patch is the patch installed now or, for a version installed
	// already, the product version of its php.exe, empty when phpv cannot
	// read it.
	Patch string `json:"patch"`

	// Path is the folder of the version.
	Path string `json:"path"`

	AlreadyInstalled bool `json:"already_installed"`

	// Repaired reports a version that was damaged and was installed over its
	// folder, and Backup is the file that keeps the php.ini it had, or nil.
	Repaired bool    `json:"repaired"`
	Backup   *string `json:"backup"`

	// Source is the URL that served the build, and empty for a version
	// installed already.
	Source string `json:"source"`

	// Active reports that the version is the active one when the command
	// ends, after the question whether to use it from now on.
	Active bool `json:"active"`

	// Activated reports that this run made the version the active one: the
	// first version installed, or the one that the user chose to use from
	// now on.
	Activated bool `json:"activated"`

	Notices []notice `json:"notices"`

	// VCRuntime is the VC++ runtime that the version needs, and what the
	// offer to install it came to. For a version installed already, the
	// command fills it in, after the install.
	VCRuntime vcRuntimeResult `json:"vc_runtime"`

	// Composer is what the offer to install Composer came to.
	Composer composerInstallResult `json:"composer"`

	// offerUse reports that this run installed the version while another one
	// is active, so the command asks whether to use it from now on.
	offerUse bool

	// realCurrent is the current folder when it is a real folder, which
	// install leaves as it is, with the version inactive. Only the text
	// output tells it.
	realCurrent string
}

// activation is what phpv install, step 7, did with current.
type activation struct {
	// active reports that the version is the active one then.
	active bool

	// activated reports that this install made it so.
	activated bool

	// other reports that another version is the active one.
	other bool

	// realCurrent is current when it is a folder that holds something.
	realCurrent string
}

// notice is something a command tells the user that stops nothing, like
// an extension that the global layer turns on and a build lacks.
type notice struct {
	// Code says what the notice is about, like missing_dll.
	Code string `json:"code"`

	// Extension is the extension the notice is about.
	Extension string `json:"extension"`
}

// install installs the latest patch of minor, as phpv install, steps 1
// to 5 and 7, says, with the lock of the phpv folder held all along, after
// it cleans what earlier runs left. Before it takes the lock or asks a
// source for anything, it returns the *platform.JunctionUnsupportedError of
// a phpv folder on a volume that cannot hold junctions, whatever the
// version and the state of current. It tells st each step, in the order it
// happens, and stops on the error of a step. When the VC++ runtime that the
// staged build needs is missing, it calls offer before anything starts the
// build, and returns a *vcRuntimeError when the runtime still does not serve
// it. A version installed already is not downloaded again: install reports
// its patch, and still makes it active when no version is. When another
// version is active and this run installed the version, the result says so,
// so the command can ask whether to use it from now on.
func (s *Service) install(ctx context.Context, minor string, st steps, offer runtimeOffer) (result installResult, err error) {
	dir, err := s.home.VersionPath(minor)
	if err != nil {
		return installResult{}, err
	}

	if err := s.checkVolume(s.home.Root()); err != nil {
		return installResult{}, err
	}

	lock, err := s.home.Lock(ctx)
	if err != nil {
		return installResult{}, err
	}

	defer func() { err = errors.Join(err, lock.Release()) }()

	if _, err := s.home.Clean(); err != nil {
		return installResult{}, err
	}

	result, err = s.put(ctx, minor, st, offer)
	if err != nil {
		return installResult{}, err
	}

	done, err := s.activateFirst(minor, dir)
	if err != nil {
		return installResult{}, err
	}

	result.Path = dir
	result.Active, result.Activated, result.realCurrent = done.active, done.activated, done.realCurrent
	result.offerUse = done.other && !result.AlreadyInstalled && !result.Repaired

	return result, nil
}

// put puts the latest build of minor in its folder, as phpv install,
// steps 3 to 5, says, or reports the patch of minor when it is installed
// already. The first global layer comes with the first version only: a
// global layer that the user removed later stays removed.
func (s *Service) put(ctx context.Context, minor string, st steps, offer runtimeOffer) (installResult, error) {
	installed, err := s.home.Installed()
	if err != nil {
		return installResult{}, err
	}

	if slices.Contains(installed, minor) {
		return installResult{Minor: minor, Patch: s.patch(minor), AlreadyInstalled: true, Notices: []notice{}}, nil
	}

	index, err := s.fetchIndex(ctx)
	if err != nil {
		return installResult{}, err
	}

	build, err := index.Find(minor)
	if err != nil {
		return installResult{}, s.notPublished(ctx, err)
	}

	if err := st.installing(build.Version.String()); err != nil {
		return installResult{}, err
	}

	if len(installed) == 0 {
		if _, err := s.ini.EnsureGlobalLayer(); err != nil {
			return installResult{}, err
		}
	}

	tracked := &tracking{steps: st}

	placed, vc, err := s.putBuild(ctx, minor, build, tracked, offer)
	if err != nil {
		return installResult{}, err
	}

	return installResult{Minor: minor, Patch: build.Version.String(), Repaired: placed.repaired, Backup: placed.backup, Source: tracked.url, Notices: noticesOf(placed.generated.Skipped), VCRuntime: vc}, nil
}

// notPublished returns err, the error of a minor version with no build, as the
// *notPublishedError that names the versions to choose from. Any other error
// comes back as it is.
func (s *Service) notPublished(ctx context.Context, err error) error {
	noBuild, ok := errors.AsType[*phpbuild.NoBuildError](err)
	if !ok {
		return err
	}

	found := &notPublishedError{minor: noBuild.Minor, err: err}

	if len(noBuild.Published) == 0 {
		return found
	}

	// The support only shortens the list, so without it the list is whole.
	support, supportErr := phpbuild.FetchSupport(ctx, s.client, s.sources)

	for _, minor := range slices.Backward(noBuild.Published) {
		if supportErr == nil && support[minor].State == phpbuild.SupportEOL {
			found.ended++
		} else {
			found.published = append(found.published, minor)
		}
	}

	return found
}

// putBuild stages build and serves the VC++ runtime that it needs, as
// stageServed does, generates its php.ini from the layers, checked
// against the DLLs of the staged build, and renames its staging folder to
// the folder of minor. It returns what the generation skipped and the
// check of the runtime after the offer. When a step fails, or the runtime
// does not serve the build, it removes the staging folder and the zip:
// nothing is left.
func (s *Service) putBuild(ctx context.Context, minor string, build phpbuild.Build, st steps, offer runtimeOffer) (placedBuild, vcRuntimeResult, error) {
	staging, vc, err := s.stageServed(ctx, minor, build, st, offer)
	if err != nil {
		return placedBuild{}, vcRuntimeResult{}, err
	}

	if !vc.Enough {
		return placedBuild{}, vcRuntimeResult{}, errors.Join(&vcRuntimeError{vc: vc}, staging.Discard())
	}

	placed, err := s.place(ctx, st, minor, staging)
	if err != nil {
		return placedBuild{}, vcRuntimeResult{}, errors.Join(err, staging.Discard())
	}

	return placed, vc, nil
}

// stage downloads build beside the staging folder of minor, checks its
// sum, extracts it into the folder and deletes the zip. When a step
// fails, it removes the staging folder and the zip.
func (s *Service) stage(ctx context.Context, minor string, build phpbuild.Build, st steps) (home.Staging, error) {
	staging, err := s.home.NewStaging(minor)
	if err != nil {
		return home.Staging{}, err
	}

	if err := s.fill(ctx, staging, build, st); err != nil {
		return home.Staging{}, errors.Join(err, staging.Discard())
	}

	return staging, nil
}

// fill downloads build into the zip of staging and extracts it into its
// folder. A build that the index has no sum for gets it first, as
// phpbuild.Checksum says, and a sum that phpv cannot read is a
// *phpbuild.ChecksumSourceError, before any download. The zip comes from
// the first source of the build that gives it whole, as Download sources
// says. A download that fails everywhere is a *downloadError of the
// build, which wraps a *download.SourcesError. A zip that unpacks to more
// than the bound of the Service is a *buildTooLargeError.
func (s *Service) fill(ctx context.Context, staging home.Staging, build phpbuild.Build, st steps) error {
	build, err := phpbuild.Checksum(ctx, s.client, build)
	if err != nil {
		return err
	}

	if err := s.download(ctx, staging, build, st); err != nil {
		return err
	}

	if err := unzip(staging.ZipPath(), staging.Dir(), s.maxBuildSize); err != nil {
		// The zip in versions goes away with the staging folder, so the error
		// names the file that the PHP project publishes.
		if tooLarge, ok := errors.AsType[*buildTooLargeError](err); ok {
			tooLarge.zip = build.File
		}

		return err
	}

	if err := os.Remove(staging.ZipPath()); err != nil {
		return fmt.Errorf("remove the zip %s: %w", staging.ZipPath(), err)
	}

	return nil
}

// download downloads the zip of build into staging, from the first source that
// gives it whole, and tells st each source it tries, and then the end of the
// download and the SHA-256 that was checked. A download that fails everywhere
// is a *downloadError of the build, which wraps a *download.SourcesError.
func (s *Service) download(ctx context.Context, staging home.Staging, build phpbuild.Build, st steps) error {
	var previous string

	trying := func(url string, _ error) error {
		err := st.source(url, previous)
		previous = url

		return err
	}

	started := s.now()

	if _, err := s.client.FileFrom(ctx, build.SourceURLs(s.sources.Mirrors), staging.ZipPath(), build.SHA256, trying); err != nil {
		return s.refused(st, started, &downloadError{url: build.URL, err: err})
	}

	return s.fetched(st, staging.ZipPath(), started, build)
}

// activateFirst makes minor, installed in dir, the active version when no
// version is, as phpv install, step 7, says: when current is missing or
// points at no installed version. A current that is a folder with something
// in it stays as it is, as phpv use leaves it, and minor stays inactive.
func (s *Service) activateFirst(minor, dir string) (activation, error) {
	current, err := s.activeVersion()
	if err == nil {
		return activation{active: current == minor, other: current != minor}, nil
	}

	if _, isFolder := errors.AsType[*platform.NotJunctionError](err); !isFolder && !errors.Is(err, errNoActiveVersion) {
		return activation{}, err
	}

	err = platform.SetJunction(s.home.CurrentPath(), dir)
	if realFolder, stays := errors.AsType[*platform.NotJunctionError](err); stays {
		return activation{realCurrent: realFolder.Path}, nil
	}

	if err != nil {
		return activation{}, err
	}

	return activation{active: true, activated: true}, nil
}

// noticesOf returns the notice of each extension of skipped, never nil,
// so JSON prints no notice as an empty array.
func noticesOf(skipped []phpini.SkippedExtension) []notice {
	notices := make([]notice, 0, len(skipped))

	for _, extension := range skipped {
		notices = append(notices, notice{Code: noticeMissingDLL, Extension: extension.Extension})
	}

	return notices
}
