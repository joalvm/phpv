package composer

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// realPlatform returns the document that composer show --platform
// --format=json printed with Composer 2 and a real PHP 8.5.
func realPlatform(tb testing.TB) string {
	tb.Helper()

	data, err := os.ReadFile(filepath.Join("testdata", "platform.json"))
	if err != nil {
		tb.Fatal(err)
	}

	return string(data)
}

// versionPHP makes the fake PHP the php of the version 8.5 of h, and returns
// the folder of the version.
func versionPHP(t *testing.T, h home.Home) string {
	t.Helper()

	dir := filepath.Join(h.VersionsDir(), "8.5")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.Link(phpexectest.Build(t), filepath.Join(dir, phpName)); err != nil {
		t.Fatalf("link the fake PHP as the php of 8.5: %v", err)
	}

	return dir
}

// printingPhar writes a composer.phar of h that prints text on stdout.
func printingPhar(t *testing.T, h home.Home, text string) {
	t.Helper()

	var lines []string

	for line := range strings.Lines(text) {
		lines = append(lines, "stdout "+strings.TrimRight(line, "\r\n"))
	}

	writeScriptPhar(t, h, lines...)
}

// versionsOf returns the version of each of names in platform, or "" for one
// that it does not list.
func versionsOf(platform Platform, names ...string) map[string]string {
	versions := map[string]string{}

	for _, name := range names {
		versions[name] = ""

		if v, ok := platform.Version(name); ok {
			versions[name] = v.String()
		}
	}

	return versions
}

func TestPlatform_ReadsWhatComposerSeesWithThePHPOfTheVersion(t *testing.T) {
	t.Parallel()

	h := newHome(t)
	dir := versionPHP(t, h)
	printingPhar(t, h, "PHP Warning:  Unable to load dynamic library 'nada' in Unknown on line 0\n\nWarning: {nada}\n"+realPlatform(t))

	runs := filepath.Join(dir, "phpv-fakephp-runs.log")
	if err := os.WriteFile(runs, nil, 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := newService(h, "").Platform(t.Context(), "8.5")
	if err != nil {
		t.Fatalf("Platform(8.5) error = %v, want none", err)
	}

	if got.Composer == "" {
		t.Errorf("Platform(8.5).Composer is empty, want the version of the package composer")
	}

	versions := versionsOf(got, "EXT-DOM", "ext-mysqlnd", "composer", "ext-nada")
	want := map[string]string{"EXT-DOM": "20031129", "ext-mysqlnd": "0", "composer": got.Composer, "ext-nada": ""}

	if diff := cmp.Diff(want, versions); diff != "" {
		t.Errorf("Platform(8.5).Version (-want +got):\n%s", diff)
	}

	log, err := os.ReadFile(runs)
	if err != nil {
		t.Fatal(err)
	}

	command := "-c " + filepath.Join(dir, "php.ini") + " " + h.ComposerPharPath() +
		" show --platform --format=json --no-interaction --no-plugins --working-dir=" + h.Root() + "\n"
	if diff := cmp.Diff(command, string(log)); diff != "" {
		t.Errorf("the runs of PHP (-want +got):\n%s", diff)
	}
}

func TestPlatformEnviron_HasTheComposerHomeOfPhpvAndNoComposerOfTheUser(t *testing.T) {
	t.Setenv("COMPOSER", "other.json")
	t.Setenv("COMPOSER_HOME", "of-the-user")

	h := newHome(t)
	environ := newService(h, "").platformEnviron()

	if i := slices.IndexFunc(environ, func(entry string) bool { return strings.HasPrefix(entry, "COMPOSER=") }); i >= 0 {
		t.Errorf("platformEnviron() holds %q, want no COMPOSER: it names another composer.json", environ[i])
	}

	if got, want := environ[len(environ)-1], "COMPOSER_HOME="+h.ComposerDir(); got != want {
		t.Errorf("platformEnviron() ends with %q, want %q", got, want)
	}
}

func TestReadPlatform_TakesTheNamesOfThePlatformWithAVersionItReads(t *testing.T) {
	t.Parallel()

	document := `{"platform": [
		{"name": "composer", "version": "2.11.4"},
		{"name": "PHP", "version": "8.5.14"},
		{"name": "ext-gd", "version": "8.5.14"},
		{"name": "ext-gd", "version": "1.0"},
		{"name": "lib-zlib", "version": "bundled"},
		{"name": "acme/shop", "version": "1.0"},
		{"name": "ext-<script>", "version": "1.0"},
		{"name": "ext-\u212a", "version": "1.0"},
		{"name": "php-foo", "version": "1.0"}
	]}
	Deprecated: after the document`

	got, ok := readPlatform(document)
	if !ok {
		t.Fatalf("readPlatform(%q) = no document, want one", document)
	}

	versions := map[string]string{}
	for name, v := range got.packages {
		versions[name] = v.String()
	}

	want := map[string]string{"composer": "2.11.4", "php": "8.5.14", "ext-gd": "8.5.14"}
	if diff := cmp.Diff(want, versions); diff != "" || got.Composer != "2.11.4" {
		t.Errorf("readPlatform() Composer = %q, packages (-want +got):\n%s", got.Composer, diff)
	}
}

func TestReadPlatform_AnOutputWithoutADocumentIsNoPlatform(t *testing.T) {
	t.Parallel()

	whole := `{"platform": [{"name": "php", "version": "8.5.14"}]}`

	tests := map[string]string{
		"empty":                        "",
		"warnings_alone":               "Warning: nothing\n",
		"cut":                          whole[:len(whole)/2],
		"a_list_in_place_of_an_object": "[\n    {\"name\": \"php\", \"version\": \"8.5.14\"}\n]\n",
		"an_object_in_place_of_a_list": `{"platform": {"php": "8.5.14"}}`,
		"no_platform":                  `{"installed": []}`,
		"a_platform_with_no_package":   `{"platform": []}`,
		"a_number_in_place_of_a_name":  `{"platform": [{"name": 1, "version": "1"}]}`,
		"a_document_after_a_brace":     "{deprecated}\n" + whole,
	}

	for name, out := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if got, ok := readPlatform(out); ok {
				t.Errorf("readPlatform(%q) = %v, want no platform", out, got)
			}
		})
	}
}

func TestPlatform_SaysWhyItHasNoAnswer(t *testing.T) {
	t.Parallel()

	failed := func(err error) bool { _, ok := errors.AsType[*phpFailedError](err); return ok }

	tests := map[string]struct {
		prepare func(t *testing.T, h home.Home, dir string)
		want    func(err error) bool
	}{
		"no_composer_phar": {
			prepare: func(*testing.T, home.Home, string) {},
			want:    func(err error) bool { return errors.Is(err, ErrNotInstalled) },
		},
		"a_php_that_does_not_start": {
			prepare: func(t *testing.T, h home.Home, dir string) {
				t.Helper()
				writeScriptPhar(t, h)
				phpexectest.Refuse(t, dir, 255, "missing DLL")
			},
			want: failed,
		},
		"a_composer_that_fails": {
			prepare: func(t *testing.T, h home.Home, _ string) {
				t.Helper()
				writeScriptPhar(t, h, `stdout {"platform": [{"name": "php", "version": "8.5.14"}]}`, "exit 1")
			},
			want: failed,
		},
		"a_php_that_is_gone": {
			prepare: func(t *testing.T, h home.Home, dir string) {
				t.Helper()
				writeScriptPhar(t, h)

				if err := os.Remove(filepath.Join(dir, phpName)); err != nil {
					t.Fatal(err)
				}
			},
			want: failed,
		},
		"a_php_that_never_ends": {
			prepare: func(t *testing.T, h home.Home, dir string) {
				t.Helper()
				writeScriptPhar(t, h)
				phpexectest.Hang(t, dir)
			},
			want: func(err error) bool {
				_, timeout := errors.AsType[*phpexec.TimeoutError](err)

				return timeout && failed(err)
			},
		},
		"an_output_with_no_document": {
			prepare: func(t *testing.T, h home.Home, _ string) {
				t.Helper()
				writeScriptPhar(t, h, "stdout not a document")
			},
			want: func(err error) bool {
				_, ok := errors.AsType[*noPlatformError](err)

				return ok && strings.Contains(err.Error(), "composer show --platform")
			},
		},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h := newHome(t)
			tc.prepare(t, h, versionPHP(t, h))

			s := newService(h, "")
			if name == "a_php_that_never_ends" {
				s = s.WithPHPWait(250 * time.Millisecond)
			}

			got, err := s.Platform(t.Context(), "8.5")
			if !tc.want(err) || cmp.Diff(Platform{}, got, cmp.AllowUnexported(Platform{}, PackageVersion{})) != "" {
				t.Errorf("Platform(8.5) = %v, %v, want no platform and the error of the case", got, err)
			}
		})
	}
}

func TestPlatform_AValueThatIsNoMinorVersionRunsNothing(t *testing.T) {
	t.Parallel()

	_, err := newService(newHome(t), "").Platform(t.Context(), "../..")
	if _, ok := errors.AsType[*home.VersionError](err); !ok {
		t.Errorf("Platform(../..) error = %v, want a *home.VersionError", err)
	}
}

func FuzzReadPlatform(f *testing.F) {
	f.Add(realPlatform(f))
	f.Add(`{"platform": [{"name": "ext-gd", "version": "1.0"}]}`)
	f.Add("Warning: x\n{\"platform\": null}")
	f.Add(`{"platform": [{"name": "ext-\u212a", "version": "v1"}]}`)
	f.Add("[\n{}]")

	f.Fuzz(func(t *testing.T, out string) {
		got, ok := readPlatform(out)
		if !ok {
			return
		}

		for name, v := range got.packages {
			if !platformName.MatchString(name) || !isPrintable(name) || !isPrintable(v.String()) {
				t.Errorf("readPlatform(%q) lists %q %q, want a name of the platform and a version, in printable ASCII", out, name, v)
			}
		}
	})
}
