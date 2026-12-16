package phpini

import (
	"path/filepath"
	"testing"
)

// syncScene returns a scene whose project asks for the extensions that
// composer names, on a machine with the builds, after it ran the commands of
// before.
func syncScene(t *testing.T, builds map[string]syncBuild, composer string, before ...[]string) scene {
	t.Helper()

	h, s := newSyncService(t, builds)

	for _, args := range before {
		if got := runCommand(t, "en", s, args...); got.code != 0 {
			t.Fatalf("phpv %v = %+v, want exit 0", args, got)
		}
	}

	project := t.TempDir()
	writeFile(t, filepath.Join(project, "composer.json"), []byte(composer))

	return scene{service: s.WithClock(steppingClock()), project: project, names: map[string]string{h.Root(): "<home>"}}
}

// laravelLike asks for gd, intl and curl, which the builds have as DLLs, for
// ctype and json, which PHP builds in, and for redis, which no build has.
const laravelLike = `{"require": {"php": "^8.2", "ext-gd": "*", "ext-intl": "*", "ext-curl": "*", "ext-json": "*", "ext-ctype": "*", "ext-redis": "*"}}`

// laravelBuilds are two builds that have the DLLs that laravelLike asks for.
func laravelBuilds() map[string]syncBuild {
	return map[string]syncBuild{
		"8.4": {dlls: []string{"gd", "intl", "curl"}},
		"8.5": {dlls: []string{"gd", "intl", "curl"}},
	}
}

func TestExtSync_ShowsWhatItTurnedOnWhatNeedsPECLAndWhatPHPCannotLoad(t *testing.T) {
	t.Parallel()

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		builds := laravelBuilds()
		builds["8.4"] = syncBuild{dlls: []string{"gd", "intl", "curl"}, cannotLoad: []string{"gd"}}

		return syncScene(t, builds, laravelLike, []string{"ext", "enable", "curl"})
	}, "ext", "sync")
}

func TestExtSync_English(t *testing.T) {
	t.Parallel()

	cases := map[string]struct {
		composer string
		before   [][]string
		args     []string
	}{
		"every_extension_the_project_asks_for_is_on": {
			composer: `{"require": {"ext-gd": "*", "ext-intl": "*"}}`,
			before:   [][]string{{"ext", "enable", "gd", "intl"}},
			args:     []string{"ext", "sync"},
		},
		"the_first_run_for_one_php": {
			composer: `{"require": {"ext-gd": "*", "ext-intl": "*"}}`,
			args:     []string{"ext", "sync", "--php", "8.4"},
		},
		"nothing_to_turn_on": {
			composer: `{"require": {"ext-redis": "*"}}`,
			args:     []string{"ext", "sync"},
		},
		"a_project_that_asks_for_no_extension": {
			composer: `{"require": {"php": "^8.2"}}`,
			args:     []string{"ext", "sync"},
		},
		"a_dry_run": {
			composer: laravelLike,
			args:     []string{"ext", "sync", "--dry-run"},
		},
	}

	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assertEnglish(t, func(t *testing.T) scene {
				t.Helper()

				return syncScene(t, laravelBuilds(), tc.composer, tc.before...)
			}, tc.args...)
		})
	}
}
