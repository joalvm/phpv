package versions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/platform"
)

// VCRedistURL is Microsoft's permanent link to the installer of the latest
// VC++ runtime of version 14, for x64: the first link a Service downloads
// it from, the one its hints give, and the one phpv doctor gives.
const VCRedistURL = "https://aka.ms/vc14/vc_redist.x64.exe"

const (
	// vcRedistVS18URL is Microsoft's link to the installer of the runtime
	// of Visual Studio 2026, the next one after VCRedistURL.
	vcRedistVS18URL = "https://aka.ms/vs/18/release/vc_redist.x64.exe"

	// vcRedistVS17URL is Microsoft's link to the installer of the runtime
	// of Visual Studio 2022, which stays at 14.44: it serves only a build
	// that needs 14.40 or less.
	vcRedistVS17URL = "https://aka.ms/vs/17/release/vc_redist.x64.exe"

	// vcRedistName is the file the installer is downloaded to. Windows
	// runs a file as a program by its .exe extension.
	vcRedistName = "vc_redist.x64.exe"

	// vcRedistSigner is the signer whose valid Authenticode signature
	// the installer must carry before phpv runs it.
	vcRedistSigner = "Microsoft Corporation"

	// vcRedistOriginalName is the OriginalFilename that the version
	// resource of the installer carries, in any case. Microsoft signs many
	// other programs, which carry other names.
	vcRedistOriginalName = "VC_redist.x64.exe"
)

// The exit codes of the installer that end well besides 0, the code of a
// runtime installed.
const (
	// exitRestartPending is ERROR_SUCCESS_REBOOT_REQUIRED: the runtime is
	// installed, and the next restart of Windows finishes it.
	exitRestartPending = 3010

	// exitNewerPresent is ERROR_PRODUCT_VERSION: a newer runtime was
	// installed already.
	exitNewerPresent = 1638
)

// vcOutcome is what the offer of the VC++ runtime came to, as the outcome
// of vc_runtime says it in --json.
type vcOutcome string

const (
	// vcNothing is a runtime that serves PHP: phpv offers nothing.
	vcNothing vcOutcome = ""

	vcInstalled vcOutcome = "installed"

	// vcRestartPending is a runtime installed that the next restart of
	// Windows finishes.
	vcRestartPending vcOutcome = "restart_pending"

	// vcNewerPresent is an installer that found a newer runtime.
	vcNewerPresent vcOutcome = "newer_present"

	// vcRefused is a question answered no, or that no one could answer.
	vcRefused vcOutcome = "refused"

	// vcBadSignature is an installer that Microsoft Corporation did not
	// sign, deleted without running it.
	vcBadSignature vcOutcome = "bad_signature"

	// vcNotTheRuntime is a file that Microsoft Corporation signed and whose
	// version resource does not name the installer of the Redistributable,
	// deleted without running it.
	vcNotTheRuntime vcOutcome = "not_the_runtime"

	// vcFailed is an installer that could not be downloaded or held, a UAC
	// prompt refused, or an installer that ended with another code.
	vcFailed vcOutcome = "failed"
)

// vcRuntimeResult is the VC++ runtime that PHP needs and the one Windows
// has, and what the offer to install it came to, as vc_runtime says it in
// --json.
type vcRuntimeResult struct {
	// Needed is the runtime PHP needs, like 14.40.
	Needed string `json:"needed"`

	// Installed is the runtime Windows has, like 14.44, or empty when it
	// has none.
	Installed string `json:"installed"`

	Enough bool `json:"enough"`

	Outcome vcOutcome `json:"outcome"`

	// minor is the version whose need this is, the one the texts name,
	// and needed is Needed as numbers, to compare two needs.
	minor  string
	needed platform.LinkerVersion

	// phpExe is the php.exe that was read, the one of the installed
	// version or the one of its staging folder, which the check after the
	// installer reads again.
	phpExe string

	// link is the URL of the installer, which the warning gives.
	link string

	// kept is why the folder of the installer stays on the disk after its
	// run, as when Windows Installer or an antivirus still holds the file.
	kept error
}

// vcRuntimeOf checks the VC++ runtime that the php.exe of the installed
// minor needs, as The VC++ runtime, steps 1 to 4, says.
func (s *Service) vcRuntimeOf(minor string) (vcRuntimeResult, error) {
	return s.vcRuntimeAt(minor, filepath.Join(s.home.VersionsDir(), minor, "php.exe"))
}

// vcRuntimeAt checks the VC++ runtime that the php.exe at phpExe needs,
// the one of minor, installed or still in its staging folder.
func (s *Service) vcRuntimeAt(minor, phpExe string) (vcRuntimeResult, error) {
	runtime, err := s.checkRuntime(phpExe)
	if err != nil {
		return vcRuntimeResult{}, err
	}

	result := vcRuntimeResult{
		Needed: runtime.Needed.String(),
		Enough: runtime.Enough,
		minor:  minor,
		needed: runtime.Needed,
		phpExe: phpExe,
		link:   s.installerURLs(runtime.Needed)[0],
	}

	if runtime.Installed != (platform.LinkerVersion{}) {
		result.Installed = runtime.Installed.String()
	}

	return result, nil
}

// vcRedistURLs returns Microsoft's links to the installer of a runtime of
// needed or newer, in the order phpv tries them, as The VC++ runtime,
// step 6, says.
func vcRedistURLs(needed platform.LinkerVersion) []string {
	urls := []string{VCRedistURL, vcRedistVS18URL}
	if needed.Major < 14 || needed.Major == 14 && needed.Minor <= 40 {
		urls = append(urls, vcRedistVS17URL)
	}

	return urls
}

// installerURLs returns the links that the installer of the runtime that
// needed asks for is downloaded from: those of Options.VCRuntimeURLs when
// it has any, and Microsoft's otherwise.
func (s *Service) installerURLs(needed platform.LinkerVersion) []string {
	if len(s.vcRuntimeURLs) > 0 {
		return s.vcRuntimeURLs
	}

	return vcRedistURLs(needed)
}

// servedWorse reports whether the runtime serves the version of a worse
// than that of b.
func servedWorse(a, b vcRuntimeResult) bool {
	if a.Enough != b.Enough {
		return !a.Enough
	}

	if a.needed.Major != b.needed.Major {
		return a.needed.Major > b.needed.Major
	}

	return a.needed.Minor > b.needed.Minor
}

// installVCRuntime installs the VC++ runtime that the version of vc
// lacks, as The VC++ runtime, steps 6 to 8, says: it downloads the
// installer into a folder of its own, runs it as administrator only when
// Microsoft Corporation signed the file that it holds and the file names
// itself the installer of the Redistributable, deletes the folder, and
// checks the runtime again on the php.exe that vc read. It
// calls downloading before each link of the installer, and stops on its
// error. What goes wrong with the installer is the outcome, never an
// error: what a runtime that is still lacking means is for the caller to
// say. A folder that Windows does not let it delete is no error either: the
// runtime is there, and the result tells why the folder stays.
func (s *Service) installVCRuntime(ctx context.Context, vc vcRuntimeResult, downloading announcer) (vcRuntimeResult, error) {
	dir, err := os.MkdirTemp("", "phpv-vc-runtime-")
	if err != nil {
		return vcRuntimeResult{}, fmt.Errorf("create a folder for the installer of the VC++ runtime: %w", err)
	}

	outcome, err := s.runVCInstaller(ctx, s.installerURLs(vc.needed), filepath.Join(dir, vcRedistName), downloading)

	kept := s.home.RemoveAll(dir)
	if err != nil {
		return vcRuntimeResult{}, errors.Join(err, kept)
	}

	after, err := s.vcRuntimeAt(vc.minor, vc.phpExe)
	if err != nil {
		return vcRuntimeResult{}, err
	}

	after.Outcome, after.kept = outcome, kept

	return after, nil
}

// runVCInstaller downloads the installer to path from the first of urls
// that gives it whole, checks its signature and its name while it holds the
// file, runs it as administrator with no restart, and returns what came of
// it. Microsoft publishes no checksum of the installer: its signature
// stands for one, and a file that downloaded whole and is refused ends the
// offer, with no other link. The only errors are that of downloading and
// download.ErrInterrupted.
func (s *Service) runVCInstaller(ctx context.Context, urls []string, path string, downloading announcer) (vcOutcome, error) {
	var previous string

	var stopped error

	trying := func(url string, _ error) error {
		if err := downloading(url, previous); err != nil {
			stopped = err

			return err
		}

		previous = url

		return nil
	}

	_, downloadErr := s.client.FileFrom(ctx, urls, path, "", trying)
	if stopped != nil {
		return "", stopped
	}

	if errors.Is(downloadErr, download.ErrInterrupted) {
		return "", downloadErr
	}

	if downloadErr != nil {
		return vcFailed, nil //nolint:nilerr // a download that fails everywhere is the outcome failed, not an error.
	}

	return s.runSigned(path), nil
}

// runSigned holds the installer at path, checks its signature and its
// original file name, runs it as administrator with no restart, releases
// it, and returns what came of it. The hold lasts from before the first
// check until the run ends, so the file that runs is the file that was
// checked: Windows refuses to write, delete or rename it meanwhile. An
// installer that cannot be held is neither checked nor run.
func (s *Service) runSigned(path string) vcOutcome {
	held, err := s.holdFile(path)
	if err != nil {
		return vcFailed
	}

	// A release that fails changes no outcome: the installer has run or been
	// refused already, and the folder that holds it is deleted next.
	defer func() { _ = held.Close() }()

	if err := s.verifySignature(path, vcRedistSigner); err != nil {
		return vcBadSignature
	}

	if name, err := s.originalName(path); err != nil || !strings.EqualFold(name, vcRedistOriginalName) {
		return vcNotTheRuntime
	}

	code, err := s.runElevated(path, []string{"/install", "/passive", "/norestart"})
	if err != nil {
		return vcFailed
	}

	return installerOutcome(code)
}

// installerOutcome returns what an exit code of the installer means.
func installerOutcome(code int) vcOutcome {
	switch code {
	case 0:
		return vcInstalled
	case exitRestartPending:
		return vcRestartPending
	case exitNewerPresent:
		return vcNewerPresent
	default:
		return vcFailed
	}
}
