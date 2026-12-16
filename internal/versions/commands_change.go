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
		if state, named := support[release.Minor]; named {
			release.Support = state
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
