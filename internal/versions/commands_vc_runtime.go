package versions

import "context"

// offerVCRuntime checks the VC++ runtime that the versions of minors
// need, as The VC++ runtime says. When Windows lacks it, offerVCRuntime
// says which runtime PHP needs and which one Windows has, asks to install
// it and installs it on yes, tells what came of it, and warns, with the
// download link, while PHP still lacks it. Everything it says goes to
// stderr; with --json, the result carries it instead.
func (c commands) offerVCRuntime(ctx context.Context, s *Service, minors []string) (vcRuntimeResult, error) {
	vc, err := s.checkVCRuntime(minors)
	if err != nil {
		return vcRuntimeResult{}, err
	}

	if vc.Enough {
		return vc, nil
	}

	if err := c.out.Warn(c.vcNeedText(vc)); err != nil {
		return vcRuntimeResult{}, err
	}

	vc, err = c.askVCRuntime(ctx, s, vc)
	if err != nil {
		return vcRuntimeResult{}, err
	}

	if vc.Enough {
		return vc, nil
	}

	return vc, c.out.Warn(c.texts.Text("versions.vc_warning", vc.minor, vc.link))
}

// vcNeedText returns the line that says which runtime PHP needs and which
// one Windows has.
func (c commands) vcNeedText(vc vcRuntimeResult) string {
	if vc.Installed == "" {
		return c.texts.Text("versions.vc_missing", vc.minor, vc.Needed)
	}

	return c.texts.Text("versions.vc_old", vc.minor, vc.Needed, vc.Installed)
}

// askVCRuntime asks to install the runtime that the version of vc lacks
// and, on yes, installs it and tells what came of it.
func (c commands) askVCRuntime(ctx context.Context, s *Service, vc vcRuntimeResult) (vcRuntimeResult, error) {
	yes, err := c.out.Ask(c.texts.Text("versions.vc_question"))
	if err != nil {
		return vcRuntimeResult{}, err
	}

	if !yes {
		vc.Outcome = vcRefused

		return vc, nil
	}

	vc, err = s.installVCRuntime(ctx, vc, c.announceDownload)
	if err != nil {
		return vcRuntimeResult{}, err
	}

	return vc, c.out.Warn(c.outcomeText(vc.Outcome))
}

// outcomeText returns the line that tells what came of the installer.
func (c commands) outcomeText(outcome vcOutcome) string {
	switch outcome {
	case vcInstalled:
		return c.texts.Text("versions.vc_installed")
	case vcRestartPending:
		return c.texts.Text("versions.vc_restart")
	case vcNewerPresent:
		return c.texts.Text("versions.vc_newer")
	case vcBadSignature:
		return c.texts.Text("versions.vc_bad_signature")
	case vcFailed, vcNothing, vcRefused:
	}

	// installVCRuntime ends with one of the outcomes above, or failed.
	return c.texts.Text("versions.vc_failed")
}
