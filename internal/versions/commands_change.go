package versions

import (
	"context"
	"fmt"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpbuild"
)

// Release is the newest build that downloads.php.net publishes of a minor
// version.
type Release struct {
	// Minor is the minor version, like 8.5.
	Minor string

	// Patch is the version of its newest build, like 8.5.13.
	Patch phpbuild.Version

	// Support is how far the PHP project supports the minor version, or
	// phpbuild.SupportUnknown when it does not say.
	Support phpbuild.Support
}

// Changer changes the PHP of the machine for a command of another feature,
// which asks the user which one: it runs the use cases of phpv install,
// phpv update and phpv use, and prints what those commands print as they go
// and as they end, without what only a command of its own prints: the offer of
// Composer, the question whether to use the version from now on, the line that
// says that it is done, and the document.
type Changer struct {
	c commands
}

// NewChanger returns the Changer that prints through out with the texts of
// texts. service builds the Service when a change runs, not before. table maps
// every error that phpv reports, as for Commands.
func NewChanger(texts *i18n.Translator, out *console.Console, service func() (*Service, error), table console.Table) Changer {
	return Changer{c: commands{texts: texts, out: out, service: service, table: table}}
}

// Releases returns the newest build of every minor version that
// downloads.php.net publishes, newest first. An index that cannot be read is
// the error. The support document that cannot be read is not: the releases
// come with their support unknown.
func (ch Changer) Releases(ctx context.Context) ([]Release, error) {
	s, err := ch.c.service()
	if err != nil {
		return nil, err
	}

	index, err := s.fetchIndex(ctx)
	if err != nil {
		return nil, err
	}

	support, err := phpbuild.FetchSupport(ctx, s.client, s.sources)
	if err != nil {
		support = nil
	}

	builds := index.Latest()
	releases := make([]Release, 0, len(builds))

	for i := len(builds) - 1; i >= 0; i-- {
		version := builds[i].Version
		release := Release{Minor: fmt.Sprintf("%d.%d", version.Major, version.Minor), Patch: version, Support: phpbuild.SupportUnknown}
		if period, named := support[release.Minor]; named {
			release.Support = period.State
		}

		releases = append(releases, release)
	}

	return releases, nil
}

// Install installs minor, as phpv install does, and prints its steps and its
// warnings. It does not make minor the active version unless it is the first
// one: Use does.
func (ch Changer) Install(ctx context.Context, minor string) error {
	s, err := ch.c.service()
	if err != nil {
		return err
	}

	result, err := s.install(ctx, minor, installSteps{c: ch.c}, ch.c.proposeVCRuntime(s))
	if err != nil {
		return err
	}

	return ch.c.warnInstalled(result)
}

// Update updates minor, an installed version, to its newest patch, as phpv
// update does, and prints its line and its warnings. A version that keeps its
// patch, or whose update failed, ends with console.ErrIncomplete after its
// warning.
func (ch Changer) Update(ctx context.Context, minor string) error {
	s, err := ch.c.service()
	if err != nil {
		return err
	}

	result, err := s.update(ctx, updateOptions{minor: minor, steps: updateSteps{c: ch.c}, offerRuntime: ch.c.proposeVCRuntime(s)})
	if err != nil {
		return err
	}

	for _, update := range result.Versions {
		if err := ch.c.warnUpdated(update); err != nil {
			return err
		}
	}

	if err := ch.c.warnRestart(result.VCRuntime); err != nil {
		return err
	}

	if result.incomplete() {
		return console.ErrIncomplete
	}

	return nil
}

// Use makes minor, an installed version, the active one, as phpv use does, and
// warns when php in the PATH is another one.
func (ch Changer) Use(ctx context.Context, minor string) error {
	s, err := ch.c.service()
	if err != nil {
		return err
	}

	result, err := s.use(ctx, minor)
	if err != nil {
		return err
	}

	return ch.c.warnPath(result)
}

// with builds the Service and runs work with it.
func (ch Changer) with(work func(s *Service) error) error {
	s, err := ch.c.service()
	if err != nil {
		return err
	}

	return work(s)
}

// Add installs minor as phpv install does, and prints what it prints: the
// steps, the warnings, DONE and the question whether to use the version from
// now on, with its answer. It does not offer Composer: the full screen has a
// row for it.
func (ch Changer) Add(ctx context.Context, minor string) error {
	return ch.with(func(s *Service) error {
		_, err := ch.c.installVersion(ctx, s, minor)

		return err
	})
}

// Activate makes minor, an installed version, the active one, as phpv use
// does, and prints what it prints.
func (ch Changer) Activate(ctx context.Context, minor string) error {
	return ch.with(func(s *Service) error {
		result, err := s.use(ctx, minor)
		if err != nil {
			return err
		}

		return ch.c.used(result)
	})
}

// UpdateAll updates every installed version and Composer, as phpv update
// does, and prints what it prints. A version that keeps its patch, or whose
// update failed, ends with console.ErrIncomplete after its warning.
func (ch Changer) UpdateAll(ctx context.Context) error {
	return ch.updateAll(ctx, updateOptions{})
}

// OverwriteAll is UpdateAll as phpv update --force does it: each php.ini
// edited by hand is written again, and a copy of it is kept, which the report
// names.
func (ch Changer) OverwriteAll(ctx context.Context) error {
	return ch.updateAll(ctx, updateOptions{force: true})
}

// updateAll runs phpv update over every version with opts.
func (ch Changer) updateAll(ctx context.Context, opts updateOptions) error {
	return ch.with(func(s *Service) error {
		opts.steps, opts.offerRuntime = updateSteps{c: ch.c}, ch.c.proposeVCRuntime(s)

		return ch.c.updateVersions(ctx, s, opts)
	})
}

// Remove removes minor, as phpv uninstall does, and prints what it prints.
func (ch Changer) Remove(ctx context.Context, minor string) error {
	return ch.with(func(s *Service) error {
		result, err := s.uninstall(ctx, minor)
		if err != nil {
			return err
		}

		return ch.c.uninstalled(result)
	})
}

// Composer installs composer.phar when it is missing, as phpv install does
// when the user accepts its offer, and updates it otherwise, as phpv update
// does. It prints what they print, with DONE at the end.
func (ch Changer) Composer(ctx context.Context) error {
	return ch.with(func(s *Service) error {
		present, err := s.composer.Present()
		if err != nil {
			return ch.c.warnComposerFailed(err, tryInstallingComposer)
		}

		if !present {
			_, err = ch.c.installComposer(ctx, s)

			return err
		}

		var result updateResult

		result.Composer, err = ch.c.updateComposer(ctx, s, "")
		if err != nil {
			return err
		}

		return ch.c.updated(result)
	})
}

// RemoveComposer removes Composer, its launcher and its global packages, as
// phpv uninstall composer does, and prints what it prints.
func (ch Changer) RemoveComposer(ctx context.Context) error {
	return ch.with(func(s *Service) error { return ch.c.uninstallComposerAlone(ctx, s) })
}
