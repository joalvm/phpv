package composer

import (
	"context"
	"fmt"
)

// Status is what the full screen shows of Composer: whether composer.phar is
// there, which release it is, and the release that an update would bring.
type Status struct {
	// Installed reports a composer.phar in the phpv folder.
	Installed bool

	// Version is the release that composer.phar is, like 2.10.1, or ""
	// when phpv cannot read it.
	Version string

	// Latest is the release that an update goes to, or that an install brings
	// when there is no composer.phar, like 2.11.4, or "" when getcomposer.org
	// cannot be read.
	Latest string

	// Behind reports that Version is older than Latest, so an update
	// replaces composer.phar. A version that cannot be read is not behind:
	// nothing says that it is old.
	Behind bool
}

// Status reads composer.phar as the screen needs it, with the lock of the phpv
// folder left alone, since it changes nothing. It runs the active PHP once, as
// Update does. A getcomposer.org that cannot be read leaves Latest empty and is
// no error, so the screen shows what it knows. A PHP that outlives its wait and
// a context that ends are errors, and the status says then whether Composer is
// there.
func (s *Service) Status(ctx context.Context) (Status, error) {
	there, err := s.Present()
	if err != nil {
		return Status{}, err
	}

	status := Status{Installed: there}

	var installed version

	if there {
		if installed, err = s.installed(ctx); err != nil {
			return status, err
		}
	}

	if installed.known() {
		status.Version = installed.String()
	}

	found, err := s.releases(ctx)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return Status{}, fmt.Errorf("read the releases of Composer: %w", ctxErr)
		}

		return status, nil
	}

	target := choose(found, installed)
	status.Latest = target.version.String()
	status.Behind = installed.known() && installed.compare(target.version) < 0

	return status, nil
}
