// Package versions manages the versions of PHP in the phpv folder: it
// installs the builds that downloads.php.net publishes, each with a
// php.ini generated from the layers, lists the installed versions with
// their patch and the published ones, tells the active version, and
// switches it. It also offers the VC++ runtime that a version needs, and
// offers and updates Composer with the versions. Its use cases never print:
// commands.go turns their results and errors into what the user reads.
package versions

import (
	"cmp"
	"io"
	"time"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/platform"
)

// defaultMaxBuildSize is the bound that a zero Options.MaxBuildSize stands
// for, 2 GiB.
const defaultMaxBuildSize = 2 << 30

// Options holds what a Service takes from the system, so a test can
// stand in for it.
type Options struct {
	// ProductVersion reads the product version of an executable, like
	// 8.5.13 for a php.exe, as platform.ReadProductVersion does.
	ProductVersion func(path string) (string, error)

	// CheckVCRuntime compares the VC++ runtime that a php.exe needs with
	// the one Windows has, as platform.CheckSystemVCRuntime does.
	CheckVCRuntime func(phpExe string) (platform.VCRuntime, error)

	// CheckJunctionVolume returns a *platform.JunctionUnsupportedError when
	// the volume of a folder cannot hold the junction that phpv use
	// switches, as platform.CheckJunctionVolume does. Nil means that
	// function.
	CheckJunctionVolume func(dir string) error

	// HoldFile keeps the file at path from being written, deleted or renamed
	// until the Closer it returns is closed, as platform.HoldFile does.
	HoldFile func(path string) (io.Closer, error)

	// VerifySignature checks that signer made the valid Authenticode
	// signature of the file at path, as platform.VerifySignature does.
	VerifySignature func(path, signer string) error

	// OriginalFilename returns the OriginalFilename string of the version
	// resource of the file at path, as platform.ReadOriginalFilename does.
	OriginalFilename func(path string) (string, error)

	// RunElevated runs a program with args as administrator, waits until
	// it ends, and returns its exit code, as platform.RunElevated does.
	RunElevated func(path string, args []string) (int, error)

	// Client downloads the index of the PHP builds, the builds and the
	// installer of the VC++ runtime.
	Client *download.Client

	// Sources says where the index and the builds come from. An empty
	// Downloads means phpbuild.DefaultSources.
	Sources phpbuild.Sources

	// VCRuntimeURLs are the links of the installer of the VC++ runtime, in
	// the order they are tried. Empty means Microsoft's, as vcRedistURLs
	// gives them.
	VCRuntimeURLs []string

	// Getenv reads the environment of phpv, where phpv use looks for the php
	// that a terminal runs. Nil is an environment with no PATH.
	Getenv func(string) string

	// Composer installs and updates the composer.phar that phpv install
	// offers and phpv update updates.
	Composer *composer.Service

	// PHPWait is how long a run of PHP that the Service starts may take,
	// like the check of a new php.ini. Zero means the default of phpexec.
	PHPWait time.Duration

	// MaxBuildSize bounds what the zip of a build may unpack to, in bytes,
	// whatever sizes the zip declares. Zero means 2 GiB.
	MaxBuildSize int64

	// Now is the clock that measures how long a step takes. Nil means
	// time.Now.
	Now func() time.Time
}

// Service runs the use cases of the version commands in one phpv folder.
type Service struct {
	home            home.Home
	ini             *phpini.Service
	productVersion  func(path string) (string, error)
	checkRuntime    func(phpExe string) (platform.VCRuntime, error)
	checkVolume     func(dir string) error
	holdFile        func(path string) (io.Closer, error)
	verifySignature func(path, signer string) error
	originalName    func(path string) (string, error)
	runElevated     func(path string, args []string) (int, error)
	client          *download.Client
	sources         phpbuild.Sources
	vcRuntimeURLs   []string
	getenv          func(string) string
	composer        *composer.Service
	maxBuildSize    int64
	now             func() time.Time
}

// New returns the Service of the phpv folder of h.
func New(h home.Home, opts Options) *Service {
	checkVolume := opts.CheckJunctionVolume
	if checkVolume == nil {
		checkVolume = platform.CheckJunctionVolume
	}

	getenv := opts.Getenv
	if getenv == nil {
		getenv = func(string) string { return "" }
	}

	now := opts.Now
	if now == nil {
		now = time.Now
	}

	return &Service{
		home:            h,
		ini:             phpini.New(h).WithPHPWait(opts.PHPWait),
		productVersion:  opts.ProductVersion,
		checkRuntime:    opts.CheckVCRuntime,
		checkVolume:     checkVolume,
		holdFile:        opts.HoldFile,
		verifySignature: opts.VerifySignature,
		originalName:    opts.OriginalFilename,
		runElevated:     opts.RunElevated,
		client:          opts.Client,
		sources:         sourcesOr(opts.Sources),
		vcRuntimeURLs:   opts.VCRuntimeURLs,
		getenv:          getenv,
		composer:        opts.Composer,
		maxBuildSize:    cmp.Or(opts.MaxBuildSize, defaultMaxBuildSize),
		now:             now,
	}
}

// sourcesOr returns src, or the sources of the release when src names no
// base URL of the builds.
func sourcesOr(src phpbuild.Sources) phpbuild.Sources {
	if src.Downloads == "" {
		return phpbuild.DefaultSources()
	}

	return src
}
