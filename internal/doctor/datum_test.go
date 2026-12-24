package doctor

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"github.com/pelletier/go-toml/v2"

	"github.com/joalvm/phpv/internal/platform"
)

// ignoringTheScreen makes a comparison of results skip the texts that only
// the terminal shows: the checks that make them are tested in this file and
// in the goldens of screen_test.go. Two texts are equal when they read the
// same, whatever the types of their arguments.
func ignoringTheScreen() cmp.Option {
	return cmp.Options{
		cmpopts.IgnoreFields(Result{}, "Datum", "Title", "Found", "Steps", "Short", "Ways"),
		cmp.Comparer(func(a, b Text) bool {
			return a.Key == b.Key && fmt.Sprintf("%v", a.Args) == fmt.Sprintf("%v", b.Args)
		}),
	}
}

func TestWithin_TellsAPathInsideTheFolderFromOneOutsideIt(t *testing.T) {
	t.Parallel()

	folder := filepath.Join("home", "ana", "phpv")

	tests := []struct {
		name       string
		path       string
		want       string
		wantInside bool
	}{
		{name: "a_file_in_it", path: filepath.Join(folder, "bin", "composer.exe"), want: filepath.Join("bin", "composer.exe"), wantInside: true},
		{name: "the_folder_itself", path: folder},
		{name: "its_parent", path: filepath.Dir(folder)},
		{name: "a_folder_that_starts_with_its_name", path: folder + "2" + string(filepath.Separator) + "bin"},
		{name: "another_folder", path: filepath.Join("home", "bob", "bin")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, inside := within(folder, tc.path)
			if got != tc.want || inside != tc.wantInside {
				t.Errorf("within(%q, %q) = %q, %v, want %q, %v", folder, tc.path, got, inside, tc.want, tc.wantInside)
			}
		})
	}
}

func TestPackageOf_NamesTheProgramThatBroughtThePHP(t *testing.T) {
	t.Parallel()

	tests := map[string]string{
		`C:\xampp\php`:                     "XAMPP",
		`D:\Tools\XAMPP\php`:               "XAMPP",
		`C:\laragon\bin\php\php-8.3.1`:     "Laragon",
		`C:\wamp64\bin\php\php8.2.0`:       "WampServer",
		`C:\php`:                           "",
		`C:\Users\ana\my-xampp-backup\php`: "",
	}

	for folder, want := range tests {
		// ToSlash leaves the backslashes of a Windows path on another system.
		if got := packageOf(strings.ReplaceAll(folder, `\`, "/")); got != want {
			t.Errorf("packageOf(%q) = %q, want %q", folder, got, want)
		}
	}
}

func TestFolderDatums_ShortenAPathOfThePhpvFolderAndLeaveTheOthers(t *testing.T) {
	t.Parallel()

	s := newFixture(t).service()
	root := s.home.Root()
	other := filepath.Join(filepath.Dir(root), "xampp", "php", "php.exe")

	tests := []struct {
		name string
		got  Text
		want string
	}{
		{name: "from_the_name_of_the_folder", got: s.fromFolderName(filepath.Join(root, "bin", "composer.exe")), want: filepath.Join(filepath.Base(root), "bin", "composer.exe")},
		{name: "from_inside_the_folder", got: s.insideFolder(filepath.Join(root, "versions", "8.5", "php.ini")), want: filepath.Join("versions", "8.5", "php.ini")},
		{name: "a_path_outside_from_the_name", got: s.fromFolderName(other), want: other},
		{name: "a_path_outside_from_inside", got: s.insideFolder(other), want: other},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(value(tc.want), tc.got); diff != "" {
				t.Errorf("the datum of the path (-want +got):\n%s", diff)
			}
		})
	}
}

func TestChecks_GiveTheDatumThatTheScreenShowsOnTheirLine(t *testing.T) {
	t.Parallel()

	needs := map[string]platform.LinkerVersion{"8.5": linker(14, 40)}
	serving := newFixture(t).withRuntimes(t, &runtimes{installed: linker(14, 44), needs: needs}, "8.5")
	tooOld := newFixture(t).withRuntimes(t, &runtimes{installed: linker(14, 38), needs: needs}, "8.5")

	withLauncher := newFixture(t)
	withLauncher.putComposer(t)
	withLauncher.putLauncher(t, phpvVersion)

	edited := newFixture(t)
	writeIni(t, edited, "8.4", "memory_limit = 2G\n")

	tests := []struct {
		name string
		got  Result
		want Text
	}{
		{name: "a_runtime_that_serves", got: serving.service().vcRuntime(), want: value("14.44")},
		{name: "a_runtime_that_is_too_old", got: tooOld.service().vcRuntime(), want: say("vc_runtime_old_datum", "14.38")},
		{name: "the_launcher_of_this_phpv", got: withLauncher.service().launcher(), want: say("launcher_ok_datum")},
		{name: "a_folder_that_nobody_else_can_change", got: newFixture(t).withAccess(&accessList{}).service().homeAccess(), want: say("home_access_ok_datum")},
		{name: "a_check_that_is_skipped", got: newFixture(t).service().homeAccess(), want: say("no_home_datum")},
		{name: "the_versions_edited_by_hand", got: result(t, edited.service().Run(t.Context()), "php_ini_edited"), want: value("8.4")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, tc.got.Datum); diff != "" {
				t.Errorf("the datum of %s (-want +got):\n%s", tc.got.ID, diff)
			}
		})
	}
}

// problemStems are the messages of a check that is a problem: each has a
// title for the screen. The messages that the screen words on its own have
// no stem here.
func problemStems() []string {
	return []string{
		"php_in_path_pinned", "php_in_path_other", "php_in_path_none", "php_in_path_unexpanded",
		"composer_in_path_other", "composer_in_path_none", "composer_in_path_unexpanded", "composer_in_path_global",
		"launcher_missing", "launcher_stale", "vc_runtime_missing", "vc_runtime_old",
		"php_ini_read_none", "php_ini_read_other", "php_ini_read_scan",
		"php_not_starting", "php_not_starting_code", "php_ini_edited", "php_ini_current",
		"project_extensions_missing", "project_extensions_off", "project_extensions_not_loading",
		"project_extensions_pecl", "project_extensions_both", "home_access_open",
		"versions_damaged", "php_ini_read_damaged",
	}
}

// datumStems are the messages whose line has a datum of its own: the problems
// but those that name a value of the machine or the extensions of the project,
// and the results that carry no value of the machine.
func datumStems() []string {
	withDatum := slices.DeleteFunc(problemStems(), func(stem string) bool {
		return stem == "php_ini_edited" || stem == "php_ini_current" || stem == "versions_damaged" || strings.HasPrefix(stem, "project_extensions_")
	})

	return append(withDatum,
		"launcher_ok", "php_ini_edited_ok", "php_ini_current_ok", "project_extensions_ok", "home_access_ok",
		"no_active_version", "no_launcher", "no_composer", "no_versions", "no_project", "no_home", "not_a_release",
		"active_damaged",
	)
}

func TestDoctorTexts_EveryProblemHasATitleAndWhatItFoundAndEveryLineADatum(t *testing.T) {
	t.Parallel()

	for _, lang := range []string{"en", "es"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			texts := doctorTexts(t, lang)

			if diff := cmp.Diff(sorted(problemStems()), endingIn(texts, "_title", "check_failed_title")); diff != "" {
				t.Errorf("the problems that have a title (-want +got):\n%s", diff)
			}

			if diff := cmp.Diff(sorted(problemStems()), endingIn(texts, "_found")); diff != "" {
				t.Errorf("the problems that say what they found (-want +got):\n%s", diff)
			}

			if diff := cmp.Diff(sorted(datumStems()), endingIn(texts, "_datum")); diff != "" {
				t.Errorf("the results that have a datum (-want +got):\n%s", diff)
			}
		})
	}
}

// datumWidth is the most that the words of a datum take, in columns, so the
// longest line of the report fits a terminal of 80.
const datumWidth = 30

func TestDoctorTexts_ADatumFitsItsColumnAndATitleHasNoPeriod(t *testing.T) {
	t.Parallel()

	for _, lang := range []string{"en", "es"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			for key, text := range doctorTexts(t, lang) {
				// An example of what a datum names: a version of PHP.
				example := strings.ReplaceAll(text, "%s", "14.50")

				if strings.HasSuffix(key, "_datum") && utf8.RuneCountInString(example) > datumWidth {
					t.Errorf("%s = %q takes %d columns, want at most %d", key, text, utf8.RuneCountInString(example), datumWidth)
				}

				if strings.HasSuffix(key, "_title") && strings.HasSuffix(text, ".") {
					t.Errorf("%s = %q ends with a period, want a title without one", key, text)
				}
			}
		})
	}
}

func TestDoctorTexts_TheHintOfAnExtensionOffInItsVersionNamesTheCommandThatTurnsItOn(t *testing.T) {
	t.Parallel()

	for _, lang := range []string{"en", "es"} {
		t.Run(lang, func(t *testing.T) {
			t.Parallel()

			hint := fmt.Sprintf(doctorTexts(t, lang)["project_extensions_off_hint"], "gd intl", "8.5")

			if want := "phpv ext enable gd intl --php 8.5"; !strings.Contains(hint, want) {
				t.Errorf("project_extensions_off_hint in %s = %q, want it to name %q", lang, hint, want)
			}
		})
	}
}

// doctorTexts reads the texts of the doctor in one language.
func doctorTexts(t *testing.T, lang string) map[string]string {
	t.Helper()

	data, err := os.ReadFile(filepath.Join("..", "i18n", "locales", lang, "doctor.toml"))
	if err != nil {
		t.Fatal(err)
	}

	var texts map[string]string
	if err := toml.Unmarshal(data, &texts); err != nil {
		t.Fatalf("read the texts of the doctor in %s: %v", lang, err)
	}

	return texts
}

// endingIn returns, sorted, the keys of texts that end in ending, without
// the ending and without the keys named in except.
func endingIn(texts map[string]string, ending string, except ...string) []string {
	var stems []string

	for key := range texts {
		if stem, ok := strings.CutSuffix(key, ending); ok && !slices.Contains(except, key) {
			stems = append(stems, stem)
		}
	}

	slices.Sort(stems)

	return stems
}

func sorted(values []string) []string {
	return slices.Sorted(slices.Values(values))
}
