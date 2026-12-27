//go:build e2e && windows

// The real end-to-end test of the global packages runs the real Composer with
// the newest PHP against packagist.org, like the screen does, and runs in
// e2e-real.yml with the other real tests:
//
//	go test -tags e2e -count=1 -run Global ./internal/app

package app_test

import (
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/home"
)

// globalSample is a package with one command, php-parse, no dependency, and a
// major version 4 behind the newest one that the newest PHP runs too.
const globalSample = "nikic/php-parser"

// TestRealPHP_ComposerGlobalPackagesAsTheScreenChangesThem does not call
// t.Parallel, as the other real tests that share the folder of cached zips.
func TestRealPHP_ComposerGlobalPackagesAsTheScreenChangesThem(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv ñandú")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	patch := installReal(t, phpv, root, newestMinor(t, phpv), true)
	runJSON(t, phpv, "install", "composer")

	required := realComposer(root)("global", "require", globalSample+":^4.0", "--no-ansi")
	if required.code != 0 {
		t.Fatalf("composer global require = exit %d, stderr %q", required.code, required.stderr)
	}

	client := download.New(download.Options{UserAgent: "phpv-e2e"})
	service := composer.New(home.New(root, home.Options{}), client, "")

	updateRealSample(t, service)
	assertRealFloor(t, service, patch)
	refuseRealName(t, service, filepath.Join(root, "composer", "composer.json"))
	removeRealSample(t, service)
	findRealSample(t, service)
}

// newestMinor returns the newest minor version that phpv can install.
func newestMinor(t *testing.T, phpv func(args ...string) run) string {
	t.Helper()

	entries, _ := runJSON(t, phpv, "list", "--remote")["versions"].([]any)

	minors := make([]string, 0, len(entries))
	for _, entry := range entries {
		fields, _ := entry.(map[string]any)
		if minor, ok := fields["minor"].(string); ok {
			minors = append(minors, minor)
		}
	}

	if len(minors) == 0 {
		t.Fatalf("phpv list --remote --json lists no version")
	}

	return slices.MaxFunc(minors, compareMinors)
}

// compareMinors compares two minor versions, like 8.10 and 8.9.
func compareMinors(a, b string) int {
	majorA, minorA, _ := strings.Cut(a, ".")
	majorB, minorB, _ := strings.Cut(b, ".")

	if d := number(majorA) - number(majorB); d != 0 {
		return d
	}

	return number(minorA) - number(minorB)
}

// number returns the number that text writes, or 0.
func number(text string) int {
	n, _ := strconv.Atoi(text)

	return n
}

// behindRealSample checks that Composer says that globalSample has a newer
// major version than composer.json asks, and returns its state.
func behindRealSample(t *testing.T, service *composer.Service) composer.GlobalState {
	t.Helper()

	states, err := service.GlobalStates(t.Context())
	if err != nil || len(states) != 1 {
		t.Fatalf("GlobalStates() = %+v, %v, want %s alone", states, err, globalSample)
	}

	state := states[0]
	major, _, _ := strings.Cut(strings.TrimPrefix(state.Latest, "v"), ".")

	if state.Name != globalSample || !state.Behind || state.Allowed || number(major) < 5 {
		t.Fatalf("GlobalStates() = %+v, want %s behind a major version that composer.json does not ask for", state, globalSample)
	}

	return state
}

// updateRealSample updates globalSample to its newest major version.
func updateRealSample(t *testing.T, service *composer.Service) {
	t.Helper()

	state := behindRealSample(t, service)

	from, to, err := service.UpdateGlobal(t.Context(), state, nil)
	if err != nil || !strings.HasPrefix(from, "4.") || to != strings.TrimPrefix(state.Latest, "v") {
		t.Fatalf("UpdateGlobal() = %q, %q, %v, want from 4 to %s", from, to, err, state.Latest)
	}

	installed, err := service.GlobalInstalled()
	if err != nil || len(installed) != 1 || !slices.Equal(installed[0].Commands, []string{"php-parse"}) {
		t.Errorf("GlobalInstalled() = %+v, %v, want the command php-parse", installed, err)
	}
}

// assertRealFloor checks that the global packages ask for a PHP that patch is.
func assertRealFloor(t *testing.T, service *composer.Service, patch string) {
	t.Helper()

	floor, found, err := service.GlobalFloor()
	if err != nil || !found {
		t.Fatalf("GlobalFloor() = %v, %t, %v, want a minimum", floor, found, err)
	}

	constraint, err := composer.ParseConstraint(">=" + floor.String())
	if err != nil {
		t.Fatalf("ParseConstraint of the floor %s: %v", floor, err)
	}

	version, err := composer.ParsePackageVersion(patch)
	if err != nil {
		t.Fatalf("ParsePackageVersion(%q): %v", patch, err)
	}

	if meets, known := constraint.AllowsPackage(version); !meets || !known {
		t.Errorf("GlobalFloor() = %s, which PHP %s does not meet", floor, patch)
	}
}

// refuseRealName checks that adding a package that packagist.org does not have
// fails with a reason that names it, and leaves the composer.json at manifest.
func refuseRealName(t *testing.T, service *composer.Service, manifest string) {
	t.Helper()

	const missing = "phpv-e2e/no-such-package"

	before := readText(t, manifest)

	_, _, err := service.AddGlobal(t.Context(), missing, nil)
	if err == nil || !strings.Contains(err.Error(), missing) {
		t.Errorf("AddGlobal(%q) error = %v, want one that names it", missing, err)
	}

	if after := readText(t, manifest); after != before {
		t.Errorf("composer.json changed to %q, want %q", after, before)
	}
}

// removeRealSample removes globalSample, which leaves no global package.
func removeRealSample(t *testing.T, service *composer.Service) {
	t.Helper()

	if err := service.RemoveGlobal(t.Context(), globalSample, nil); err != nil {
		t.Fatalf("RemoveGlobal(%q) error = %v", globalSample, err)
	}

	if installed, err := service.GlobalInstalled(); err != nil || len(installed) != 0 {
		t.Errorf("GlobalInstalled() = %+v, %v, want none", installed, err)
	}
}

// findRealSample checks that packagist.org finds globalSample with its
// downloads.
func findRealSample(t *testing.T, service *composer.Service) {
	t.Helper()

	found, err := service.SearchPackages(t.Context(), globalSample)
	if err != nil {
		t.Fatalf("SearchPackages(%q) error = %v", globalSample, err)
	}

	i := slices.IndexFunc(found, func(p composer.FoundPackage) bool { return p.Name == globalSample })
	if i < 0 || found[i].Downloads <= 0 {
		t.Errorf("SearchPackages(%q) = %+v, want it with its downloads", globalSample, found)
	}
}
