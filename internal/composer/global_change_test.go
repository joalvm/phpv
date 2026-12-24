package composer

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
)

// writeInstalled writes packages as the list of the installed.json of the
// global packages of h.
func writeInstalled(t *testing.T, h home.Home, packages string) {
	t.Helper()

	dir := filepath.Join(h.ComposerDir(), "vendor", "composer")

	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}

	if err := os.WriteFile(filepath.Join(dir, "installed.json"), []byte(`{"packages": [`+packages+`]}`), 0o600); err != nil {
		t.Fatal(err)
	}
}

// ran returns the arguments that composer.phar got in lines, which a script
// that prints them said, from the global one on.
func ran(lines []string) string {
	return strings.Join(lines, " ")
}

func TestUpdateGlobal_UpdatesWhatComposerJSONAllowsAndRequiresTheRest(t *testing.T) {
	t.Parallel()

	const flags = " --with-dependencies --no-progress --no-interaction --no-ansi"

	tests := []struct {
		name  string
		state GlobalState
		want  string
	}{
		{name: "allowed", state: GlobalState{Name: "a/b", Latest: "1.1.0", Behind: true, Allowed: true}, want: "global update a/b" + flags},
		{name: "not_allowed", state: GlobalState{Name: "a/b", Latest: "2.0.0", Behind: true}, want: "global require a/b" + flags},
		{name: "with_no_known_state", state: GlobalState{Name: "a/b"}, want: "global update a/b" + flags},
		{name: "a_name_with_capitals", state: GlobalState{Name: "A/B"}, want: "global update A/B" + flags},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s, _ := scripted(t, "args")

			var said []string

			_, _, err := s.UpdateGlobal(t.Context(), tc.state, func(line string) { said = append(said, line) })
			if err != nil || ran(said) != tc.want {
				t.Errorf("UpdateGlobal(%+v) ran %q, %v, want %q", tc.state, ran(said), err, tc.want)
			}
		})
	}
}

func TestUpdateGlobal_ReturnsTheVersionBeforeAndAfter(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		after    string
		from, to string
	}{
		{name: "a_new_one", after: "v1.2.0", from: "1.0.0", to: "1.2.0"},
		{name: "the_same_one", after: "v1.0.0", from: "1.0.0", to: "1.0.0"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s, h := scripted(t, "stdout Upgrading a/b")
			writeInstalled(t, h, `{"name": "a/b", "version": "v1.0.0"}`)

			// Composer installs while it talks.
			from, to, err := s.UpdateGlobal(t.Context(), GlobalState{Name: "A/b"}, func(string) {
				writeInstalled(t, h, `{"name": "a/b", "version": "`+tc.after+`"}`)
			})
			if err != nil || from != tc.from || to != tc.to {
				t.Errorf("UpdateGlobal = %q, %q, %v, want %q, %q", from, to, err, tc.from, tc.to)
			}
		})
	}
}

func TestRemoveGlobal_RemovesThePackage(t *testing.T) {
	t.Parallel()

	s, _ := scripted(t, "args")

	var said []string

	err := s.RemoveGlobal(t.Context(), "a/b", func(line string) { said = append(said, line) })

	if want := "global remove a/b --no-progress --no-interaction --no-ansi"; err != nil || ran(said) != want {
		t.Errorf("RemoveGlobal ran %q, %v, want %q", ran(said), err, want)
	}
}

func TestAddGlobal_ReturnsTheVersionAndTheCommandsOfThePackage(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		bin      string
		commands []string
	}{
		{name: "one_command", bin: `["bin/php-parse"]`, commands: []string{"php-parse"}},
		{name: "two_commands", bin: `["bin/phpstan", "bin/phpstan.phar", "tools\\check.bat"]`, commands: []string{"phpstan", "check"}},
		{name: "none", bin: `[]`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// The first global package, so the folder has no composer.json yet.
			s, h := scripted(t, "args")

			var said []string

			version, commands, err := s.AddGlobal(t.Context(), "a/b", func(line string) {
				said = append(said, line)

				writeInstalled(t, h, `{"name": "other/one", "version": "9.0.0"}, {"name": "a/b", "version": "v5.1.0", "bin": `+tc.bin+`}`)
			})
			if err != nil || version != "5.1.0" || !slices.Equal(commands, tc.commands) {
				t.Errorf("AddGlobal = %q, %q, %v, want 5.1.0 and %q", version, commands, err, tc.commands)
			}

			if want := "global require a/b --with-dependencies --no-progress --no-interaction --no-ansi"; ran(said) != want {
				t.Errorf("AddGlobal ran %q, want %q", ran(said), want)
			}
		})
	}
}

func TestChanges_RefuseANameThatIsNoPackageAndRunNothing(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"", "--version", "-d/x", "a", "a/b c", "a/b\n", "a/../b", "a/b/c"} {
		s, _ := scripted(t, "stdout Composer ran")
		say := func(line string) { t.Errorf("a change of %q said %q, want Composer not to run", name, line) }

		_, _, added := s.AddGlobal(t.Context(), name, say)
		_, _, updated := s.UpdateGlobal(t.Context(), GlobalState{Name: name}, say)
		removed := s.RemoveGlobal(t.Context(), name, say)

		for _, err := range []error{added, updated, removed} {
			if _, ok := errors.AsType[*GlobalError](err); !ok {
				t.Errorf("a change of %q error = %v, want a *GlobalError", name, err)
			}
		}
	}

	s, _ := scripted(t, "stdout Composer ran")
	if _, _, err := s.AddGlobal(t.Context(), "A/B", nil); err == nil {
		t.Error("AddGlobal of A/B error = none, want one: packagist.org names a package in lowercase")
	}
}

func TestChanges_TellWhatTheyWereDoingWhenComposerFails(t *testing.T) {
	t.Parallel()

	const manifest = `{"require": {"prueba/tool": "^1.0"}}`

	tests := []struct {
		name   string
		change func(*Service) error
		action globalAction
	}{
		{
			name: "update",
			change: func(s *Service) error {
				_, _, err := s.UpdateGlobal(t.Context(), GlobalState{Name: "prueba/tool", Latest: "2.0.0"}, nil)

				return err
			},
			action: updateAction,
		},
		{
			name: "add",
			change: func(s *Service) error {
				_, _, err := s.AddGlobal(t.Context(), "prueba/tool", nil)

				return err
			},
			action: addAction,
		},
		{
			name:   "remove",
			change: func(s *Service) error { return s.RemoveGlobal(t.Context(), "prueba/tool", nil) },
			action: removeAction,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			s, h := scripted(t, resolutionLines()...)
			writeGlobalManifest(t, h, manifest)

			err := tc.change(s)

			failed, ok := errors.AsType[*GlobalError](err)
			if !ok || failed.action != tc.action || failed.pkg != "prueba/tool" || strings.Count(failed.reason.words, "; ") != 1 {
				t.Errorf("%s of a Composer that fails = %#v, want a *GlobalError of that action with its two causes", tc.name, err)
			}

			if data, err := os.ReadFile(filepath.Join(h.ComposerDir(), manifestFile)); err != nil || string(data) != manifest {
				t.Errorf("composer.json after a failed %s = %q, %v, want it as it was", tc.name, data, err)
			}
		})
	}
}

func TestChanges_NeedAnActiveVersion(t *testing.T) {
	t.Parallel()

	s := newService(newHome(t), "")

	_, _, added := s.AddGlobal(t.Context(), "a/b", nil)
	_, _, updated := s.UpdateGlobal(t.Context(), GlobalState{Name: "a/b"}, nil)
	removed := s.RemoveGlobal(t.Context(), "a/b", nil)

	want := []error{ErrNoActiveVersion, ErrNoActiveVersion, ErrNoActiveVersion}
	if diff := cmp.Diff(want, []error{added, updated, removed}, cmp.Comparer(func(a, b error) bool { return errors.Is(a, b) || errors.Is(b, a) })); diff != "" {
		t.Errorf("the changes without PHP (-want +got):\n%s", diff)
	}
}
