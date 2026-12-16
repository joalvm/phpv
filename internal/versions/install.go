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

	// Source is the URL that served the build, and empty for a version
	// installed already.
	Source string `json:"source"`

	// Active reports that the version is the active one when install
	// ends.
	Active bool `json:"active"`

	Notices []notice `json:"notices"`

	// VCRuntime is the VC++ runtime that the version needs, and what the
	// offer to install it came to. For a version installed already, the
	// command fills it in, after the install.
	VCRuntime vcRuntimeResult `json:"vc_runtime"`

	// Composer is what the offer to install Composer came to.
	Composer composerInstallResult `json:"composer"`

	// activated reports that this install made the version the active
	// one. Only the text output tells it.
	activated bool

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
// version and the state of current. It calls downloading with the URL of
// the build before it downloads it, and stops on its error. When the
// VC++ runtime that the staged build needs is missing, it calls offer
// before anything starts the build, and returns a *vcRuntimeError when the
// runtime still does not serve it. A version installed already is not
// downloaded again: install reports its patch, and still makes it active
// when no version is.
func (s *Service) install(ctx context.Context, minor string, downloading announcer, offer runtimeOffer) (result installResult, err error) {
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

	result, err = s.put(ctx, minor, downloading, offer)
	if err != nil {
		return installResult{}, err
	}

	done, err := s.activateFirst(minor, dir)
	if err != nil {
		return installResult{}, err
	}

	result.Path = dir
	result.Active, result.activated, result.realCurrent = done.active, done.activated, done.realCurrent

	return result, nil
}

// put puts the latest build of minor in its folder, as phpv install,
// steps 3 to 5, says, or reports the patch of minor when it is installed
// already. The first global layer comes with the first version only: a
// global layer that the user removed later stays removed.
func (s *Service) put(ctx context.Context, minor string, downloading announcer, offer runtimeOffer) (installResult, error) {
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
		return installResult{}, err
	}

	if len(installed) == 0 {
		if _, err := s.ini.EnsureGlobalLayer(); err != nil {
			return installResult{}, err
		}
	}

	tracked, source := trackSource(downloading)

	generated, vc, err := s.putBuild(ctx, minor, build, tracked, offer)
	if err != nil {
		return installResult{}, err
	}

	return installResult{Minor: minor, Patch: build.Version.String(), Source: *source, Notices: noticesOf(generated.Skipped), VCRuntime: vc}, nil
}

// trackSource returns downloading, which also records each URL it is
// called with, and where it records it: after a download that ends well,
// the last URL is the one that served the build.
func trackSource(downloading announcer) (announcer, *string) {
	source := new(string)

	return func(url, failed string) error {
		*source = url

		return downloading(url, failed)
	}, source
}

// putBuild stages build and serves the VC++ runtime that it needs, as
// stageServed does, generates its php.ini from the layers, checked
// against the DLLs of the staged build, and renames its staging folder to
// the folder of minor. It returns what the generation skipped and the
// check of the runtime after the offer. When a step fails, or the runtime
// does not serve the build, it removes the staging folder and the zip:
// nothing is left.
func (s *Service) putBuild(ctx context.Context, minor string, build phpbuild.Build, downloading announcer, offer runtimeOffer) (phpini.GenerateResult, vcRuntimeResult, error) {
	staging, vc, err := s.stageServed(ctx, minor, build, downloading, offer)
	if err != nil {
		return phpini.GenerateResult{}, vcRuntimeResult{}, err
	}

	if !vc.Enough {
		return phpini.GenerateResult{}, vcRuntimeResult{}, errors.Join(&vcRuntimeError{vc: vc}, staging.Discard())
	}

	generated, err := s.ini.Generate(ctx, minor, staging.Dir())
	if err == nil {
		err = staging.Commit()
	}

	if err != nil {
		return phpini.GenerateResult{}, vcRuntimeResult{}, errors.Join(err, staging.Discard())
	}

	return generated, vc, nil
}

// stage downloads build beside the staging folder of minor, checks its
// sum, extracts it into the folder and deletes the zip. When a step
// fails, it removes the staging folder and the zip.
func (s *Service) stage(ctx context.Context, minor string, build phpbuild.Build, downloading announcer) (home.Staging, error) {
	staging, err := s.home.NewStaging(minor)
	if err != nil {
		return home.Staging{}, err
	}

	if err := s.fill(ctx, staging, build, downloading); err != nil {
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
func (s *Service) fill(ctx context.Context, staging home.Staging, build phpbuild.Build, downloading announcer) error {
	build, err := phpbuild.Checksum(ctx, s.client, build)
	if err != nil {
		return err
	}

	var previous string

	trying := func(url string, _ error) error {
		err := downloading(url, previous)
		previous = url

		return err
	}

	if _, err := s.client.FileFrom(ctx, build.SourceURLs(s.sources.Mirrors), staging.ZipPath(), build.SHA256, trying); err != nil {
		return &downloadError{url: build.URL, err: err}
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

// activateFirst makes minor, installed in dir, the active version when no
// version is, as phpv install, step 7, says: when current is missing or
// points at no installed version. A current that is a folder with something
// in it stays as it is, as phpv use leaves it, and minor stays inactive.
func (s *Service) activateFirst(minor, dir string) (activation, error) {
	current, err := s.activeVersion()
	if err == nil {
		return activation{active: current == minor}, nil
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
