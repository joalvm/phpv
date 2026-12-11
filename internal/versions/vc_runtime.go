package versions

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/joalvm/phpv/internal/platform"
)

// VCRedistURL is Microsoft's permanent link to the installer of the latest
// VC++ runtime of version 14, for x64: the URL that a Service takes when
// Options.VCRuntimeURL is empty, and that phpv doctor gives too.
const VCRedistURL = "https://aka.ms/vc14/vc_redist.x64.exe"

const (
	// vcRedistName is the file the installer is downloaded to. Windows
	// runs a file as a program by its .exe extension.
	vcRedistName = "vc_redist.x64.exe"

	// vcRedistSigner is the signer whose valid Authenticode signature
	// the installer must carry before phpv runs it.
	vcRedistSigner = "Microsoft Corporation"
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

	// vcFailed is an installer that could not be downloaded, a UAC prompt
	// refused, or an installer that ended with another code.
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

	// link is the URL of the installer, which the warning gives.
	link string
}

// checkVCRuntime compares the VC++ runtime that the php.exe of each
// version of minors needs with the one Windows has, as The VC++ runtime,
// steps 1 to 4, says. It returns the check of the version that the
// runtime serves worst: one it does not serve before one it does, and
// then the one that needs the newest runtime.
func (s *Service) checkVCRuntime(minors []string) (vcRuntimeResult, error) {
	var worst vcRuntimeResult

	for i, minor := range minors {
		check, err := s.vcRuntimeOf(minor)
		if err != nil {
			return vcRuntimeResult{}, err
		}

		if i == 0 || servedWorse(check, worst) {
			worst = check
		}
	}

	return worst, nil
}

// vcRuntimeOf checks the VC++ runtime that the php.exe of minor needs.
func (s *Service) vcRuntimeOf(minor string) (vcRuntimeResult, error) {
	runtime, err := s.checkRuntime(filepath.Join(s.home.VersionsDir(), minor, "php.exe"))
	if err != nil {
		return vcRuntimeResult{}, err
	}

	result := vcRuntimeResult{
		Needed: runtime.Needed.String(),
		Enough: runtime.Enough,
		minor:  minor,
		needed: runtime.Needed,
		link:   s.vcRuntimeURL,
	}

	if runtime.Installed != (platform.LinkerVersion{}) {
		result.Installed = runtime.Installed.String()
	}

	return result, nil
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
// Microsoft Corporation signed it, deletes the folder, and checks the
// runtime again. It calls downloading with the URL of the installer
// first, and stops on its error. What goes wrong with the installer is
// the outcome, never an error: the version is installed either way.
func (s *Service) installVCRuntime(ctx context.Context, vc vcRuntimeResult, downloading func(url string) error) (vcRuntimeResult, error) {
	if err := downloading(s.vcRuntimeURL); err != nil {
		return vcRuntimeResult{}, err
	}

	dir, err := os.MkdirTemp("", "phpv-vc-runtime-")
	if err != nil {
		return vcRuntimeResult{}, fmt.Errorf("create a folder for the installer of the VC++ runtime: %w", err)
	}

	outcome := s.runVCInstaller(ctx, filepath.Join(dir, vcRedistName))

	if err := os.RemoveAll(dir); err != nil {
		return vcRuntimeResult{}, fmt.Errorf("delete the installer of the VC++ runtime: %w", err)
	}

	after, err := s.vcRuntimeOf(vc.minor)
	if err != nil {
		return vcRuntimeResult{}, err
	}

	after.Outcome = outcome

	return after, nil
}

// runVCInstaller downloads the installer to path, checks its signature,
// runs it as administrator with no restart, and returns what came of it.
// Microsoft publishes no checksum of the installer: its signature stands
// for one.
func (s *Service) runVCInstaller(ctx context.Context, path string) vcOutcome {
	if err := s.client.File(ctx, s.vcRuntimeURL, path, ""); err != nil {
		return vcFailed
	}

	if err := s.verifySignature(path, vcRedistSigner); err != nil {
		return vcBadSignature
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
