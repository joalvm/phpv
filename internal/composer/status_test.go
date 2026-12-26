package composer

import (
	"context"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/composer/composertest"
)

func TestStatus_TellsWhatTheScreenShowsOfComposer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		installed string
		lines     []string
		want      Status
	}{
		{name: "the_newest_release", installed: "2.11.4", want: Status{Installed: true, Version: "2.11.4", Latest: "2.11.4"}},
		{name: "an_older_release_of_the_newest_line", installed: "2.11.3", want: Status{Installed: true, Version: "2.11.3", Latest: "2.11.4", Behind: true}},
		{name: "a_line_that_stable_dropped", installed: "2.10.1", want: Status{Installed: true, Version: "2.10.1", Latest: "2.11.4", Behind: true}},
		{name: "the_lts_line_stays_on_it", installed: "2.2.30", want: Status{Installed: true, Version: "2.2.30", Latest: "2.2.34", Behind: true}},
		{name: "the_newest_of_the_lts_line", installed: "2.2.34", want: Status{Installed: true, Version: "2.2.34", Latest: "2.2.34"}},
		{name: "a_release_newer_than_stable", installed: "2.13.1", want: Status{Installed: true, Version: "2.13.1", Latest: "2.11.4"}},
		{name: "a_version_that_cannot_be_read", lines: []string{theUsersPhar}, want: Status{Installed: true, Latest: "2.11.4"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			server := composertest.NewServer(t, stableReleases()...)
			h := newHome(t)

			linkPHP(t, h, "")

			lines := tc.lines
			if lines == nil {
				lines = versionLines(tc.installed)
			}

			writeScriptPhar(t, h, lines...)

			got, err := newService(h, server.URL).Status(t.Context())
			if err != nil {
				t.Fatalf("Status() error = %v", err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("Status() (-want +got):\n%s", diff)
			}
		})
	}
}

func TestStatus_WithoutComposerPharTellsTheReleaseThatAnInstallBrings(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)

	got, err := newService(newHome(t), server.URL).Status(t.Context())
	if err != nil || got != (Status{Latest: "2.11.4"}) {
		t.Errorf("Status() = %+v, %v, want only the latest release 2.11.4", got, err)
	}

	got, err = newService(newHome(t), unreachable).Status(t.Context())
	if err != nil || got != (Status{}) {
		t.Errorf("Status() with getcomposer.org down = %+v, %v, want the zero Status", got, err)
	}
}

// unreachable is a getcomposer.org that nothing listens at.
const unreachable = "http://127.0.0.1:1"

func TestStatus_TheLatestReleaseIsUnknownWhenGetcomposerOrgCannotBeRead(t *testing.T) {
	t.Parallel()

	h := newHome(t)

	linkPHP(t, h, "")
	writeScriptPhar(t, h, versionLines("2.10.1")...)

	got, err := newService(h, unreachable).Status(t.Context())
	if err != nil {
		t.Fatalf("Status() with getcomposer.org down: error = %v, want none", err)
	}

	if want := (Status{Installed: true, Version: "2.10.1"}); got != want {
		t.Errorf("Status() with getcomposer.org down = %+v, want %+v", got, want)
	}
}

func TestStatus_AContextThatEndsIsItsError(t *testing.T) {
	t.Parallel()

	server := composertest.NewServer(t, stableReleases()...)
	h := newHome(t)

	linkPHP(t, h, "")
	writeScriptPhar(t, h, versionLines("2.10.1")...)

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	if _, err := newService(h, server.URL).Status(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("Status() with a context that ended: error = %v, want one that wraps context.Canceled", err)
	}
}
