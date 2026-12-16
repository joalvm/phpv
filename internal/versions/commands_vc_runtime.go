package versions

import "context"

// proposeVCRuntime returns the offer that install and update make when
// the runtime of Windows does not serve a staged build: it says which
// runtime PHP needs and which one Windows has, asks to install it and
// installs it on yes, and tells what came of it, except for the runtime
// installed, which the step of install says, and the restart that Windows
// asks for, which ends the report. With --json, the result carries it
// instead.
func (c commands) proposeVCRuntime(s *Service) runtimeOffer {
	return func(ctx context.Context, vc vcRuntimeResult) (vcRuntimeResult, error) {
		if err := c.warnRuntimeNeeded(vc); err != nil {
			return vcRuntimeResult{}, err
		}

		return c.askVCRuntime(ctx, s, vc)
	}
}

// offerVCRuntime checks the VC++ runtime that the php.exe of the
// installed minor needs, as The VC++ runtime, step 8, says, for a version
// installed already. When Windows lacks it, offerVCRuntime makes the offer
// of proposeVCRuntime, prints the step of the runtime installed, and warns,
// with the download link, while PHP still lacks it.
func (c commands) offerVCRuntime(ctx context.Context, s *Service, minor string) (vcRuntimeResult, error) {
	vc, err := s.vcRuntimeOf(minor)
	if err != nil {
		return vcRuntimeResult{}, err
	}

	if vc.Enough {
		return vc, nil
	}

	vc, err = c.proposeVCRuntime(s)(ctx, vc)
	if err != nil {
		return vcRuntimeResult{}, err
	}

	if vc.Enough {
		return vc, c.runtimeStep(vc)
	}

	if err := c.out.Warning("versions.vc_warning", vc.minor); err != nil {
		return vcRuntimeResult{}, err
	}

	return vc, c.out.Next("versions.vc_warning_next", vc.link)
}

// warnRuntimeNeeded says which runtime PHP needs and which one Windows has.
func (c commands) warnRuntimeNeeded(vc vcRuntimeResult) error {
	if vc.Installed == "" {
		return c.out.Warning("versions.vc_missing", vc.minor, vc.Needed)
	}

	return c.out.Warning("versions.vc_old", vc.minor, vc.Needed, vc.Installed)
}

// askVCRuntime asks to install the runtime that the version of vc lacks
// and, on yes, installs it and tells what came of it. --verbose tells why
// the installer stays on the disk, when it does.
func (c commands) askVCRuntime(ctx context.Context, s *Service, vc vcRuntimeResult) (vcRuntimeResult, error) {
	yes, err := c.out.Ask("versions.vc_question")
	if err != nil {
		return vcRuntimeResult{}, err
	}

	if !yes {
		vc.Outcome = vcRefused

		return vc, nil
	}

	vc, err = s.installVCRuntime(ctx, vc, c.announceSource)
	if err != nil {
		return vcRuntimeResult{}, err
	}

	if vc.kept != nil {
		c.out.Trace("could not delete the installer of the VC++ runtime: %v", vc.kept)
	}

	return vc, c.warnOutcome(vc.Outcome)
}

// warnOutcome tells what came of the installer when it did not install the
// runtime. The runtime installed is a step, and the restart that Windows
// asks for ends the report: warnRestart says it.
func (c commands) warnOutcome(outcome vcOutcome) error {
	switch outcome {
	case vcNewerPresent:
		return c.out.Warning("versions.vc_newer")
	case vcBadSignature:
		return c.out.Warning("versions.vc_bad_signature")
	case vcNotTheRuntime:
		return c.out.Warning("versions.vc_not_the_runtime")
	case vcFailed:
		return c.out.Warning("versions.vc_failed")
	case vcNothing, vcInstalled, vcRestartPending, vcRefused:
	}

	return nil
}

// warnRestart says that Windows asks for a restart to finish installing the
// VC++ runtime, when the offer came to that.
func (c commands) warnRestart(vc vcRuntimeResult) error {
	if vc.Outcome != vcRestartPending {
		return nil
	}

	return c.out.Warning("versions.vc_restart")
}
