package versions

import (
	"context"
	"errors"
	"path/filepath"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpbuild"
)

// announcer is called before each URL that a build or an installer is
// downloaded from, with the URL and the URL that failed before it, empty
// for the first, and stops the download on its error. A command hands one
// to install and update, as the source of its steps, because the Service
// never prints.
type announcer func(url, failed string) error

// runtimeOffer offers to install the VC++ runtime that the php.exe of vc
// needs and Windows lacks, and returns the check after the offer, which
// says whether the offer came to anything. A command hands one to install
// and update, because the offer talks to the user and the Service never
// prints.
type runtimeOffer func(ctx context.Context, vc vcRuntimeResult) (vcRuntimeResult, error)

// stageServed stages build, as stage does, and checks the VC++ runtime
// that its php.exe needs before anything starts it, as phpv install, step
// 4.4, says. When Windows lacks the runtime, it calls offer, and returns
// the check after it. A runtime that still does not serve the build is for
// the caller to act on, and the staging folder stays for the caller to
// remove. When the runtime serves the build, it tells st so. When a step
// fails, it removes the staging folder and the zip.
func (s *Service) stageServed(ctx context.Context, minor string, build phpbuild.Build, st steps, offer runtimeOffer) (home.Staging, vcRuntimeResult, error) {
	staging, err := s.stage(ctx, minor, build, st)
	if err != nil {
		return home.Staging{}, vcRuntimeResult{}, err
	}

	vc, err := s.vcRuntimeAt(minor, filepath.Join(staging.Dir(), "php.exe"))
	if err == nil && !vc.Enough {
		vc, err = offer(ctx, vc)
	}

	if err == nil && vc.Enough {
		err = st.served(vc)
	}

	if err != nil {
		return home.Staging{}, vcRuntimeResult{}, errors.Join(err, staging.Discard())
	}

	return staging, vc, nil
}

// updateRuntime holds what an update asks of the VC++ runtime across its
// versions: the offer is made once, whatever the number of versions that
// need it, and the update tells what it came to.
type updateRuntime struct {
	offer runtimeOffer

	// asked reports that the offer was made, and answer is what it came
	// to.
	asked  bool
	answer vcRuntimeResult

	// worst is the check that the runtime serves worst of the versions
	// staged, and seen reports that there is one.
	worst vcRuntimeResult
	seen  bool
}

// offerOnce makes the offer the first time it is called. Later, it makes
// none: the version keeps the check it has, which the runtime does not
// serve, so a no is never asked twice.
func (u *updateRuntime) offerOnce(ctx context.Context, vc vcRuntimeResult) (vcRuntimeResult, error) {
	if u.asked {
		return vc, nil
	}

	answer, err := u.offer(ctx, vc)
	if err != nil {
		return vcRuntimeResult{}, err
	}

	u.asked, u.answer = true, answer

	return answer, nil
}

// note records the check of a staged version, after its offer.
func (u *updateRuntime) note(vc vcRuntimeResult) {
	if !u.seen || servedWorse(vc, u.worst) {
		u.worst, u.seen = vc, true
	}
}

// result returns the VC++ runtime of the update, as phpv update --json
// says it: what the offer came to when phpv made one, otherwise the check
// of the version that the runtime serves worst, and a runtime that serves
// every version when none was staged, since an update that moves nothing
// starts nothing.
func (u *updateRuntime) result() vcRuntimeResult {
	switch {
	case u.asked:
		return u.answer
	case u.seen:
		return u.worst
	default:
		return vcRuntimeResult{Enough: true}
	}
}
