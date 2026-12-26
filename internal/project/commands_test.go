package project

import (
	"os"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/versions"
)

// laravelLike is a project that asks for gd, intl and curl, which the builds
// have as DLLs, for ctype and json, which PHP builds in, and for redis, which
// no build has.
func laravelLike() string {
	return composerWith("acme/shop-api", "^8.2", "gd", "intl", "curl", "json", "ctype", "redis")
}

// laravelBuilds are two builds that have the DLLs that laravelLike asks for.
func laravelBuilds() map[string]build {
	return map[string]build{
		"8.4": {patch: "8.4.9", dlls: []string{"gd", "intl", "curl"}},
		"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl", "curl"}},
	}
}

// show returns what phpv sync with args prints in the working folder of a
// project that holds manifest, on the machine, as a look shows it.
func show(t *testing.T, m machine, l consoletest.Look, manifest string, args ...string) string {
	t.Helper()

	return m.run(t, l, projectIn(t, "shop", manifest, ""), args...).shown()
}

func TestSync_ShowsWhatItTurnedOnWhatNeedsPECLAndWhatPHPCannotLoad(t *testing.T) {
	t.Parallel()

	consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, l consoletest.Look) string {
		t.Helper()

		builds := laravelBuilds()
		builds["8.4"] = build{patch: "8.4.9", dlls: []string{"gd", "intl", "curl"}, cannotLoad: []string{"gd"}}

		m := newMachine(t, "8.5", builds)
		m.turnOn(t, "curl")

		return show(t, m, l, laravelLike(), "sync")
	})
}

func TestSync_English(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		manifest string
		// on are the extensions that the global layer turns on before the
		// run, and onIn those that the layer of a version does.
		on   []string
		onIn map[string][]string
		// builds are the PHP builds of the machine, laravelBuilds when nil.
		builds map[string]build
		args   []string
	}{
		{
			name:     "every_extension_the_project_asks_for_is_on",
			manifest: composerWith("acme/shop-api", "^8.2", "gd", "intl"),
			on:       []string{"gd", "intl"},
			args:     []string{"sync"},
		},
		{
			name:     "the_first_run_for_one_php",
			manifest: composerWith("acme/shop-api", "^8.2", "gd", "intl"),
			args:     []string{"sync", "--php", "8.4"},
		},
		{
			name:     "nothing_to_turn_on",
			manifest: composerWith("acme/shop-api", "^8.2", "redis"),
			args:     []string{"sync"},
		},
		{
			name:     "nothing_to_turn_on_for_one_php",
			manifest: composerWith("acme/shop-api", "^8.2", "gd", "redis"),
			onIn:     map[string][]string{"8.4": {"gd"}},
			args:     []string{"sync", "--php", "8.4"},
		},
		{
			name:     "a_project_that_asks_for_no_extension",
			manifest: composerWith("acme/shop-api", "^8.2"),
			args:     []string{"sync"},
		},
		{
			name:     "one_php_lacks_the_dll_that_the_other_has",
			manifest: composerWith("acme/shop-api", "^8.2", "gd", "intl"),
			builds: map[string]build{
				"8.4": {patch: "8.4.9", dlls: []string{"gd"}},
				"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl"}},
			},
			args: []string{"sync"},
		},
		{
			name:     "the_active_php_lacks_the_dll_that_the_other_has",
			manifest: composerWith("acme/shop-api", "^8.2", "gd", "intl"),
			builds: map[string]build{
				"8.4": {patch: "8.4.9", dlls: []string{"gd", "intl"}},
				"8.5": {patch: "8.5.13", dlls: []string{"gd"}},
			},
			args: []string{"sync"},
		},
		{
			name:     "nothing_to_turn_on_for_a_project_made_for_an_installed_php",
			manifest: `{"name": "acme/shop-api", "require": {"php": "^8.2", "ext-gd": "*"}, "config": {"platform": {"php": "8.4.1"}}}`,
			on:       []string{"gd"},
			args:     []string{"sync"},
		},
		{
			name:     "nothing_to_turn_on_for_a_project_made_for_a_php_that_is_not_installed",
			manifest: `{"name": "acme/shop-api", "require": {"php": "^8.2", "ext-gd": "*"}, "config": {"platform": {"php": "8.3.10"}}}`,
			on:       []string{"gd"},
			args:     []string{"sync"},
		},
		{
			name:     "a_dry_run",
			manifest: laravelLike(),
			args:     []string{"sync", "--dry-run"},
		},
		{
			name:     "a_dry_run_with_nothing_to_turn_on",
			manifest: composerWith("acme/shop-api", "^8.2", "redis"),
			args:     []string{"sync", "--dry-run"},
		},
		{
			name:     "a_dry_run_for_one_php",
			manifest: laravelLike(),
			args:     []string{"sync", "--dry-run", "--php", "8.4"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			builds := tc.builds
			if builds == nil {
				builds = laravelBuilds()
			}

			m := newMachine(t, "8.5", builds)
			if len(tc.on) > 0 {
				m.turnOn(t, tc.on...)
			}

			for minor, names := range tc.onIn {
				m.turnOnIn(t, minor, names...)
			}

			consoletest.Golden(t, show(t, m, english(), tc.manifest, tc.args...))
		})
	}
}

func TestSync_ShowsAnExtensionThatTheLayerOfTheVersionTurnsOff(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", laravelBuilds())
	m.turnOn(t, "curl")

	off := phpini.ExtensionRequest{Version: "8.5", Names: []string{"curl"}, State: phpini.ExtensionOff}
	if _, err := m.ini.SetExtensions(t.Context(), off); err != nil {
		t.Fatalf("turn curl off in the layer of 8.5: %v", err)
	}

	manifest := composerWith("acme/shop-api", "^8.2", "curl")
	consoletest.Golden(t, show(t, m, english(), manifest, "sync", "--dry-run")+show(t, m, english(), manifest, "sync"))
}

func TestSync_ADryRunAndARunTurnOnWhatTheTableMarksAndNothingElse(t *testing.T) {
	t.Parallel()

	// opcache has a DLL in 8.4 alone, and the layer of 8.5 turns curl off.
	m := newMachine(t, "8.5", map[string]build{
		"8.4": {patch: "8.4.9", dlls: []string{"curl", "gd"}, zends: []string{"opcache"}},
		"8.5": {patch: "8.5.13", dlls: []string{"curl", "gd"}, builtIn: []string{"Zend OPcache"}},
	})

	m.layerTurnsOff(t, "8.5", "curl")

	manifest := composerWith("acme/shop-api", "^8.2", "curl", "gd", "zend-opcache")

	if got, want := show(t, m, english(), manifest, "sync", "--dry-run"), "Nothing changed. phpv sync turns on gd."; !strings.Contains(got, want) {
		t.Errorf("phpv sync --dry-run printed:\n%s\nwant %q", got, want)
	}

	got := consoletest.Collapsed(show(t, m, english(), manifest, "sync"))
	for _, want := range []string{
		"INFO Turning on 1 extension in the global configuration.",
		"→ Turn it on with phpv ext enable curl --php 8.5",
		"DONE 1 extension turned on. The project only lacks curl.",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("phpv sync printed %q, want it to hold %q", got, want)
		}
	}

	if on, want := globalOn(t, m), []string{"gd"}; !cmp.Equal(on, want) {
		t.Errorf("the global layer after phpv sync turns on %v, want %v", on, want)
	}
}

func TestSync_SaysThatPHPLacksWhatComposerInstallIsToldThatItHas(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})
	manifest := `{"name": "acme/shop-api", "require": {"php": "^8.2", "ext-pcntl": "*"}, "config": {"platform": {"ext-pcntl": "8.0"}}}`

	got := consoletest.Collapsed(show(t, m, english(), manifest, "sync"))
	want := "Extensions it asks for none WARNING composer.json tells Composer that ext-pcntl is 8.0, which does meet it." +
		" What runs later uses PHP 8.5.13. INFO Nothing to turn on. The project only lacks pcntl."
	if !strings.HasSuffix(strings.TrimSpace(got), want) {
		t.Errorf("phpv sync printed %q, want it to end with %q", got, want)
	}
}

func TestSync_WarnsWhyThePHPDoesNotMeetTheProject(t *testing.T) {
	t.Parallel()

	oldPackage := `{"packages": [{"name": "acme/old", "require": {"php": "<8.5"}}, {"name": "acme/older", "require": {"php": "<8.4"}}]}`

	tests := []struct {
		name     string
		manifest string
		lock     string
		want     string
	}{
		{
			name:     "a_php_newer_than_the_project_admits",
			manifest: composerWith("acme/shop-api", ">=8.1 <8.5"),
			want:     "PHP 8.5 is newer than the project admits.",
		},
		{
			name:     "a_php_older_than_the_project_asks_for",
			manifest: composerWith("acme/shop-api", "^8.6"),
			want:     "PHP 8.5 is older than the project asks for.",
		},
		{
			name:     "a_php_that_the_project_does_not_admit",
			manifest: composerWith("acme/shop-api", "^7.4 || ^8.6"),
			want:     "The project does not admit PHP 8.5.",
		},
		{
			name:     "a_php_that_only_a_package_refuses",
			manifest: composerWith("acme/shop-api", "^8.3"),
			lock:     oldPackage,
			want:     "acme/old asks for PHP <8.5, and PHP 8.5 does not meet it. 1 more package does not admit it either.",
		},
		{
			name:     "a_php_that_a_package_conflicts_with",
			manifest: composerWith("acme/shop-api", "^8.3"),
			lock:     `{"packages": [{"name": "acme/old", "require": {"php": ">=8.1"}, "conflict": {"php": ">=8.5"}}]}`,
			want:     "acme/old conflicts with PHP >=8.5, and PHP 8.5 meets it.",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, "8.5", laravelBuilds())
			dir := projectIn(t, "shop", tc.manifest, tc.lock)

			got := consoletest.Collapsed(m.run(t, english(), dir, "sync").shown())
			if want := "WARNING " + tc.want; !strings.Contains(got, want) {
				t.Errorf("phpv sync printed %q, want it to hold the warning %q", got, want)
			}

			next := "→ Run phpv sync in a terminal to choose a PHP that meets it, or with --yes to let phpv choose"
			if end := "DONE The project has every extension it asks for."; !strings.Contains(got, next) || !strings.Contains(got, end) {
				t.Errorf("phpv sync printed %q, want it to say %q, and to end with %q", got, next, end)
			}

			if strings.Contains(got, "CUMPLE") || !strings.Contains(got, "DOES NOT MEET") {
				t.Errorf("phpv sync printed %q, want the state DOES NOT MEET of the active PHP", got)
			}
		})
	}
}

func TestSync_SaysNothingAboutAPHPThatItCannotJudge(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		manifest string
		patch    string
	}{
		{name: "a_constraint_it_cannot_read", manifest: composerWith("acme/shop-api", "this is no constraint"), patch: "8.5.13"},
		{name: "a_project_that_says_nothing_about_php", manifest: composerWith("acme/shop-api", ""), patch: "8.5.13"},
		{name: "a_php_whose_patch_it_cannot_read", manifest: composerWith("acme/shop-api", "^8.3"), patch: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, "8.5", map[string]build{"8.5": {patch: tc.patch}})

			consoletest.Golden(t, show(t, m, english(), tc.manifest, "sync"))
		})
	}
}

func TestExtSync_IsPhpvSyncUnderItsOldNameAndHiddenFromEveryHelp(t *testing.T) {
	t.Parallel()

	for _, args := range [][]string{{"sync"}, {"sync", "--php", "8.4"}, {"sync", "--dry-run"}} {
		old := append([]string{"ext"}, args...)

		sync := newMachine(t, "8.5", laravelBuilds())
		alias := newMachine(t, "8.5", laravelBuilds())

		want := sync.run(t, english(), projectIn(t, "shop", laravelLike(), ""), args...)
		got := alias.run(t, english(), projectIn(t, "shop", laravelLike(), ""), old...)

		if got != want {
			t.Errorf("phpv %v = %+v, want what phpv %v prints: %+v", old, got, args, want)
		}
	}

	translator, err := i18n.New(i18n.English)
	if err != nil {
		t.Fatal(err)
	}

	if alias := ExtSync(translator, nil, nil, versions.Changer{}, nil); !alias.Hidden {
		t.Error("ExtSync() is listed by the help of its group, want it hidden")
	}
}

func TestSync_NothingThatTheProjectWritesAsAnEscapeSequenceReachesTheOutput(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", laravelBuilds())

	manifest := `{"name": "acme/\u001b[31mred", "require": {"php": "^8.3\u001b]0;pwned\u0007", "ext-gd": "*", "ext-gd\u001b[2J": "*"}}`
	lock := `{"packages": [{"name": "evil/\u001b[2Jpackage", "require": {"php": "<7\u001b[2J"}}]}`

	// The folder has a character that reverses the text, which a terminal
	// may not show, and the name of the project is the name of its folder.
	got := m.run(t, english(), projectIn(t, "app\u202e", manifest, lock), "sync").shown()

	for _, bad := range []string{"\x1b", "\x07", "\u202e", "pwned", "evil/"} {
		if strings.Contains(got, bad) {
			t.Errorf("phpv sync printed %q, want nothing of the project that a terminal would take for a command", got)

			break
		}
	}

	if !strings.Contains(got, "SYNC  app\n") {
		t.Errorf("phpv sync printed %q, want the name of the folder, app, as the project", got)
	}
}

func TestAskerNames_SaysTheProjectAsItsOwnAndKeepsEveryPackageName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		by   []string
		want []string
	}{
		{name: "the_project_and_a_package", by: []string{"composer.json", "laravel/framework"}, want: []string{"your composer.json", "laravel/framework"}},
		{name: "nobody", by: nil, want: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tt.want, AskerNames("your composer.json", tt.by)); diff != "" {
				t.Errorf("AskerNames(%v) (-want +got):\n%s", tt.by, diff)
			}
		})
	}
}

func TestSync_ReachesAVersionThatAnInterruptedUpdateSetAside(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.4", laravelBuilds())

	aside, err := m.home.SetAsidePrevious("8.5")
	if err != nil {
		t.Fatalf("SetAsidePrevious(8.5) error = %v", err)
	}

	manifest := composerWith("acme/shop-api", "^8.2", "curl")
	dir := projectIn(t, "shop-api", manifest, "")

	if got := m.run(t, english(), dir, "sync", "--dry-run", "--php", "8.5"); got.code == 0 {
		t.Errorf("phpv sync --dry-run --php 8.5 ended with 0, want it to find no 8.5:\n%s", got.shown())
	}

	if _, err := os.Stat(aside.Path()); err != nil {
		t.Errorf("stat %s after a dry run = %v, want it where it was", aside.Path(), err)
	}

	if got := m.run(t, english(), dir, "sync", "--php", "8.5"); got.code != 0 {
		t.Errorf("phpv sync --php 8.5 ended with %d, want 0:\n%s", got.code, got.shown())
	}
}

func TestSync_SaysEachMissingDLLInOneWarning(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.4", map[string]build{
		"8.4": {patch: "8.4.9", dlls: []string{"gd", "intl"}},
		"8.5": {patch: "8.5.13"},
	})
	m.turnOn(t, "intl")

	got := m.run(t, english(), projectIn(t, "shop", composerWith("acme/shop", "^8.2", "gd", "redis"), ""), "sync", "--yes")
	said := consoletest.Collapsed(consoletest.Shown(got.stdout))

	// gd and redis need PECL, and only intl, which the project does not ask
	// for, is a skip of its own.
	for warning, count := range map[string]int{"gd does not come": 1, "redis does not come": 1, "skips intl": 1, "skips gd": 0} {
		if strings.Count(said, warning) != count {
			t.Errorf("phpv sync showed:\n%s\nwant %q %d times", said, warning, count)
		}
	}
}
