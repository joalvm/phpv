package composer

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec"
)

// outdatedLines returns the script of a Composer that prints document.
func outdatedLines(document string) []string {
	var lines []string

	for line := range strings.Lines(document) {
		lines = append(lines, "stdout "+strings.TrimRight(line, "\n"))
	}

	return lines
}

// entry is a package as composer global outdated lists it, with the latest
// version as JSON holds it.
func entry(name, latest, status string) string {
	return `{"name":"` + name + `","version":"1.0.0","latest":"` + latest + `","latest-status":"` + status + `"}`
}

func TestGlobalStates_TellsWhatEachPackageOfTheFileCanBecome(t *testing.T) {
	t.Parallel()

	const manifest = `{"require": {
		"a/current": "^1.0", "a/safe": "^1.0", "a/major": "^1.0", "a/wide": "^1.0 || ^2.0", "a/cool": "^1.0",
		"a/odd": "^1.0", "a/dirty": "^1.0", "a/branch": "dev-main", "a/pre": "^2.0", "a/star": "*", "A/Upper": "^1.0",
		"a/missing": "^1.0", "a/number": 1, "a/empty": "^1.0", "a/accent": "^1.0", "php": ">=8.2"
	}}`

	document := `{"installed": [` + strings.Join([]string{
		entry("a/not-in-the-file", "2.0.0", "update-possible"),
		entry("a/star", "3.0.0-RC1", "update-possible"),
		entry("a/current", "v1.0.0", "up-to-date"),
		entry("a/safe", "1.1.0", "semver-safe-update"),
		entry("a/major", "v2.0.0", "update-possible"),
		entry("a/wide", "2.0.0", "update-possible"),
		entry("a/cool", "1.2.0", "cooldown"),
		entry("a/odd", "1.2.0", "very-old"),
		entry("a/dirty", `1.2.0\u001b[31m`, "update-possible"),
		entry("a/branch", "1.2.0", "update-possible"),
		entry("a/pre", "3.0.0-RC1", "update-possible"),
		entry("a/upper", "1.3.0", "semver-safe-update"),
		entry("a/number", "1.3.0", "semver-safe-update"),
		entry("a/empty", "", "up-to-date"),
		entry("a/accent", "1.0.0-año", "up-to-date"),
		entry("a/safe", "9.0.0", "update-possible"),
	}, ",") + "]}"

	want := []GlobalState{
		{Name: "a/current", Asked: "^1.0", Latest: "1.0.0", Allowed: true},
		{Name: "a/safe", Asked: "^1.0", Latest: "1.1.0", Behind: true, Allowed: true},
		{Name: "a/major", Asked: "^1.0", Latest: "2.0.0", Behind: true},
		{Name: "a/wide", Asked: "^1.0 || ^2.0", Latest: "2.0.0", Behind: true, Allowed: true},
		{Name: "a/cool", Asked: "^1.0", Latest: "1.2.0", Allowed: true},
		{Name: "a/branch", Asked: "dev-main", Latest: "1.2.0", Behind: true},
		{Name: "a/pre", Asked: "^2.0", Latest: "3.0.0-RC1", Behind: true},
		{Name: "a/star", Asked: "*", Latest: "3.0.0-RC1", Behind: true, Allowed: true},
		{Name: "A/Upper", Asked: "^1.0", Latest: "1.3.0", Behind: true, Allowed: true},
		{Name: "a/number", Latest: "1.3.0", Behind: true},
	}

	// PHP may print warnings before the document and after it.
	lines := append([]string{"stdout PHP Warning:  Module \"x\" is already loaded in Unknown on line 0", "stderr a message of Composer"},
		append(outdatedLines(document), "stdout PHP Deprecated:  something")...)
	s, h := scripted(t, lines...)

	writeGlobalManifest(t, h, manifest)

	got, err := s.GlobalStates(t.Context())
	if err != nil {
		t.Fatalf("GlobalStates() error = %v, want none", err)
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GlobalStates() (-want +got):\n%s", diff)
	}
}

func TestGlobalStates_AsksComposerWhatIsOutdated(t *testing.T) {
	t.Parallel()

	s, h := scripted(t, "args", "exit 1")
	writeGlobalManifest(t, h, `{"require": {"a/b": "^1.0"}}`)

	_, err := s.GlobalStates(t.Context())

	failed, ok := errors.AsType[*GlobalError](err)
	if !ok || failed.command != "composer global outdated --direct --all" || failed.action != outdatedAction || failed.pkg != "" {
		t.Errorf("GlobalStates() of a Composer that fails = %#v, want a *GlobalError of composer global outdated --direct --all", err)
	}

	if got := outdatedCommand().argv("x.phar"); !cmp.Equal(got, []string{"x.phar", "global", "outdated", "--direct", "--all", "--format=json", "--no-interaction", "--no-ansi"}) {
		t.Errorf("the arguments of outdated = %q", got)
	}
}

func TestGlobalStates_HasNoneWhenComposerListsNone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		document string
	}{
		{name: "an_empty_list_of_installed", document: `{"installed": []}`},
		{name: "an_empty_list_without_a_vendor", document: `[]`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s, h := scripted(t, outdatedLines(tc.document)...)
			writeGlobalManifest(t, h, `{"require": {"a/b": "^1.0"}}`)

			got, err := s.GlobalStates(t.Context())
			if err != nil || len(got) != 0 {
				t.Errorf("GlobalStates() of %s = %v, %v, want none and no error", tc.document, got, err)
			}
		})
	}
}

func TestGlobalStates_RefusesAnOutputThatIsNoList(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		document string
	}{
		{name: "nothing", document: ``},
		{name: "only_warnings", document: `PHP Warning:  something`},
		{name: "a_cut_document", document: `{"installed": [{"name": "a/b"`},
		{name: "a_list_with_packages", document: `[{"name": "a/b"}]`},
		{name: "an_object_without_the_list", document: `{"locked": []}`},
		{name: "a_list_that_is_no_list", document: `{"installed": "a/b"}`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s, h := scripted(t, outdatedLines(tc.document)...)
			writeGlobalManifest(t, h, `{"require": {"a/b": "^1.0"}}`)

			got, err := s.GlobalStates(t.Context())

			failed, ok := errors.AsType[*GlobalError](err)
			if !ok || failed.action != outdatedAction || failed.reason.words == "" || got != nil {
				t.Errorf("GlobalStates() of %q = %v, %v, want a *GlobalError with its reason", tc.document, got, err)
			}
		})
	}
}

func TestGlobalStates_AsksNothingWithoutPackages(t *testing.T) {
	t.Parallel()

	got, err := newService(newHome(t), "").GlobalStates(t.Context())
	if err != nil || len(got) != 0 {
		t.Errorf("GlobalStates() without packages = %v, %v, want none, with no PHP to run", got, err)
	}
}

func TestGlobalStates_StopsAComposerThatDoesNotAnswer(t *testing.T) {
	t.Parallel()

	s, h := scripted(t, "wait "+filepath.Join(t.TempDir(), "never"))
	writeGlobalManifest(t, h, `{"require": {"a/b": "^1.0"}}`)

	if got := s.statesWait(); got != 30*time.Second {
		t.Errorf("statesWait() = %s, want 30s", got)
	}

	const wait = 300 * time.Millisecond

	_, err := s.WithPHPWait(wait).GlobalStates(t.Context())

	timeout, ok := errors.AsType[*phpexec.TimeoutError](err)
	if !ok || timeout.Wait != wait {
		t.Errorf("GlobalStates() of a Composer that does not answer = %v, want a *phpexec.TimeoutError of %s", err, wait)
	}
}

func FuzzReadOutdated(f *testing.F) {
	f.Add(`{"installed": [` + entry("a/b", "v2.0.0", "update-possible") + `]}`)
	f.Add(`{"installed": [` + entry("a/b", `\u001b[31m`, "cooldown") + `]}`)
	f.Add("PHP Warning: x\n{\"installed\": []}\ntrailing")
	f.Add(`{"installed": [null, 1, {"name": 2}]}`)
	f.Add(`[]`)
	f.Add(`{"installed": `)

	f.Fuzz(func(t *testing.T, out string) {
		found, _ := readOutdated(out)

		for name, state := range found {
			if name != strings.ToLower(name) || state.Latest == "" || !isPrintable(state.Latest) {
				t.Errorf("readOutdated(%q) holds %q with %q, want a lowercase name and a printable version", out, name, state.Latest)
			}
		}
	})
}
