package project

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// checkCase is a project of one ending of phpv sync --check.
type checkCase struct {
	// machine returns the machine that the project is checked on.
	machine  func(t *testing.T) machine
	manifest string
	args     []string
	code     int
	// ready is what the document says of it.
	ready any
	// says are what phpv sync --check prints, and hidden what it must not.
	says, hidden []string
}

// checkMachine returns a machine whose 8.5 has gd on, intl off, and no DLL of
// anything else, and whose Composer sees that.
func checkMachine(t *testing.T) machine {
	t.Helper()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl"}}})
	m.turnOn(t, "gd")
	composerSees(t, m, loadedInPlatform("gd", "json")...)

	return m
}

// brokenMachine returns a machine whose settings turn on gd, which its 8.5
// turns off, and intl, which its PHP cannot load.
func brokenMachine(t *testing.T) machine {
	t.Helper()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl"}}})
	m.turnOn(t, "gd", "intl")
	m.layerTurnsOff(t, "8.5", "gd")

	dir, err := m.home.VersionPath("8.5")
	if err != nil {
		t.Fatal(err)
	}

	phpexectest.CannotLoad(t, dir, "intl")
	composerSees(t, m, loadedInPlatform()...)

	return m
}

// checkCases returns a case of each ending of phpv sync --check.
func checkCases() map[string]checkCase {
	return map[string]checkCase{
		"everything_is_met": {
			machine:  checkMachine,
			manifest: composerWith("acme/app", "^8.3", "gd", "json"),
			ready:    true,
			says:     []string{"2 of 2 ACTIVE", "The project has everything it asks for."},
			hidden:   []string{"→"},
		},
		"something_is_not_checked": {
			machine: func(t *testing.T) machine {
				t.Helper()

				return newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})
			},
			manifest: `{"name": "acme/app", "require": {"lib-openssl": "^1.1"}}`,
			ready:    nil,
			says: []string{
				"Composer NONE", "Without Composer, phpv could not check lib-openssl ^1.1.",
				"The project has everything that phpv could check.",
			},
		},
		"one_extension_has_no_dll": {
			machine:  checkMachine,
			manifest: composerWith("acme/app", "^8.3", "gd", "redis"),
			code:     1,
			ready:    false,
			says:     []string{"2, 1 missing", "The project lacks 1 extension: redis.", "→ redis comes from PECL."},
		},
		"one_is_off_in_the_named_version": {
			machine:  checkMachine,
			manifest: composerWith("acme/app", "^8.3", "intl"),
			args:     []string{"--php", "8.5"},
			code:     1,
			ready:    false,
			says:     []string{"off", "Turn it on with phpv sync --php 8.5."},
		},
		"one_is_off_in_the_version_and_one_does_not_load": {
			machine:  brokenMachine,
			manifest: composerWith("acme/app", "^8.3", "gd", "intl"),
			code:     1,
			ready:    false,
			says: []string{
				"does not load", "The project lacks 2 extensions: gd and intl.",
				"Turn it on with phpv ext enable gd --php 8.5", "A library that its DLL needs is usually missing.",
			},
			hidden: []string{"phpv sync."},
		},
		"a_version_is_not_met": {
			machine:  checkMachine,
			manifest: `{"name": "acme/app", "require": {"ext-json": "^7.4"}}`,
			code:     1,
			ready:    false,
			says:     []string{"8.5.13, needs ^7.4", "This PHP does not meet 1 requirement of the project: json ^7.4."},
			hidden:   []string{"→", "WARNING"},
		},
		"composer_refuses_what_php_meets": {
			machine:  checkMachine,
			manifest: `{"name": "acme/app", "require": {"php": "^8.1"}, "config": {"platform": {"php": "7.4.33"}}}`,
			code:     1,
			ready:    false,
			says: []string{
				"composer.json tells Composer that php is 7.4.33, and composer.json does not admit it.",
				"ERROR composer install will refuse the project because of PHP ^8.1.",
			},
			hidden: []string{"This PHP does not meet"},
		},
		"composer_refuses_a_conflict_with_the_simulated_php": {
			machine: checkMachine,
			manifest: `{"name": "acme/app", "require": {"php": "*"}, "conflict": {"php": "<8.0"},
				"config": {"platform": {"php": "7.4.33"}}}`,
			code:  1,
			ready: false,
			says:  []string{"ERROR composer install will refuse the project because of PHP."},
		},
		"a_conflict_has_no_row": {
			machine:  checkMachine,
			manifest: `{"name": "acme/app", "conflict": {"ext-gd": "*"}}`,
			code:     1,
			ready:    false,
			says: []string{
				"composer.json conflicts with gd *", "This PHP does not meet 1 requirement of the project: gd.",
			},
		},
	}
}

func TestSyncCheck_EndsAsTheProjectCanRun(t *testing.T) {
	t.Parallel()

	for name, tc := range checkCases() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			m := tc.machine(t)
			dir := projectIn(t, "app", tc.manifest, "")
			args := append([]string{"sync", "--check"}, tc.args...)

			got := m.run(t, english(), dir, args...)
			said := consoletest.Collapsed(got.shown())

			if got.code != tc.code {
				t.Errorf("phpv %v exit code = %d, want %d: %q", args, got.code, tc.code, said)
			}

			assertSays(t, said, tc.says, tc.hidden)

			document := decoded(t, m.run(t, english(), dir, append(args, "--json")...))
			if diff := cmp.Diff(tc.ready, document["ready"]); diff != "" {
				t.Errorf("ready of phpv %v --json (-want +got):\n%s", args, diff)
			}

			if _, found := document["changed"]; found {
				t.Errorf("phpv %v --json = %v, want no field of a change", args, document)
			}
		})
	}
}

// assertSays fails the test when said lacks one of says, or holds one of
// hidden.
func assertSays(t *testing.T, said string, says, hidden []string) {
	t.Helper()

	for _, want := range says {
		if !strings.Contains(said, want) {
			t.Errorf("phpv sync --check showed %q, want %q", said, want)
		}
	}

	for _, unwanted := range hidden {
		if strings.Contains(said, unwanted) {
			t.Errorf("phpv sync --check showed %q, want no %q", said, unwanted)
		}
	}
}
