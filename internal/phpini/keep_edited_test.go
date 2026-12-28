package phpini

import (
	"errors"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// ignoreCopies leaves out of a comparison the copies of a writing, which this
// file covers.
func ignoreCopies() cmp.Option {
	return cmpopts.IgnoreFields(RegeneratedVersion{}, "Backup", "BackupName")
}

// forced runs a command that changes a layer with --force, and returns what it
// wrote.
type forced func(t *testing.T, s *Service) (Writing, error)

// enableGD runs phpv ext enable gd --force.
func enableGD(t *testing.T, s *Service) (Writing, error) {
	t.Helper()

	req := extensionRequest(ExtensionOn, "", "gd")
	req.Force = true

	return s.SetExtensions(t.Context(), req)
}

// forcedCommands are the commands that write php.ini with --force, each with a
// change that reaches both versions.
func forcedCommands() map[string]forced {
	return map[string]forced{
		"ext_enable": enableGD,
		"ext_disable": func(t *testing.T, s *Service) (Writing, error) {
			t.Helper()

			req := extensionRequest(ExtensionOff, "", "gd")
			req.Force = true

			return s.SetExtensions(t.Context(), req)
		},
		"ini_set": func(t *testing.T, s *Service) (Writing, error) {
			t.Helper()

			return s.SetDirective(t.Context(), DirectiveRequest{Directive: "memory_limit", Value: "1G", Force: true})
		},
		"ini_unset": func(t *testing.T, s *Service) (Writing, error) {
			t.Helper()

			return s.UnsetDirective(t.Context(), DirectiveRequest{Directive: "memory_limit", Force: true})
		},
		"ini_edit": func(t *testing.T, s *Service) (Writing, error) {
			t.Helper()

			editor := waitingEditor(platformtest.NewFakeEditor(t, "[settings]\nmemory_limit = \"1G\"\n\n[extensions]\n"))
			result, err := s.WithEditor(editor).Edit(t.Context(), EditRequest{Force: true, Dialogue: noUser()})

			return result.Writing, err
		},
		"sync": func(t *testing.T, s *Service) (Writing, error) {
			t.Helper()

			result, err := s.SyncExtensions(t.Context(), SyncRequest{Version: "8.5", Names: []string{"gd"}, Force: true})

			return result.Writing, err
		},
	}
}

// editedEight5With returns a phpv whose two versions follow the settings, with
// lines added by hand to the php.ini of 8.5, and the text of that php.ini.
func editedEight5With(t *testing.T, lines string) (home.Home, *Service, string) {
	t.Helper()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	return h, s, handEdit(t, h, "8.5", appendLines(lines))
}

// copiesOf returns the copies that the writing of a command names, by version.
func copiesOf(writing Writing) map[string]string {
	copies := map[string]string{}

	for _, version := range writing.Versions {
		if version.Backup != nil {
			copies[version.Version] = *version.Backup
		}
	}

	return copies
}

// backupsIn returns the text of every copy of a php.ini of minor in h, by the
// name of its file.
func backupsIn(t *testing.T, h home.Home, minor string) map[string]string {
	t.Helper()

	paths, err := filepath.Glob(filepath.Join(versionFolder(t, h, minor), backupName+"*"))
	if err != nil {
		t.Fatal(err)
	}

	copies := map[string]string{}
	for _, path := range paths {
		copies[filepath.Base(path)] = string(readFile(t, path))
	}

	return copies
}

func TestForce_KeepsACopyOfEachEditedPHPIni(t *testing.T) {
	t.Parallel()

	for name, run := range forcedCommands() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h, s, edited := editedEight5With(t, "; mine\n")

			writing, err := run(t, s)
			if err != nil {
				t.Fatalf("the command with --force error = %v", err)
			}

			if diff := cmp.Diff(map[string]string{"8.5": backupOf(t, h, "8.5")}, copiesOf(writing)); diff != "" {
				t.Errorf("the copies that the command names (-want +got):\n%s", diff)
			}

			if diff := cmp.Diff(map[string]string{backupName: edited}, backupsIn(t, h, "8.5")); diff != "" {
				t.Errorf("the copies of 8.5 (-want +got):\n%s", diff)
			}

			if copies := backupsIn(t, h, "8.4"); len(copies) != 0 {
				t.Errorf("8.4, which nobody edited, has copies: %v", copies)
			}
		})
	}
}

func TestForce_KeepsOneCopyForEachDifferentEdit(t *testing.T) {
	t.Parallel()

	tests := map[string]struct {
		second string
		want   []string
	}{
		"another_edit":        {second: "; other\n", want: []string{backupName, backupName + ".2"}},
		"the_same_edit_twice": {second: "; mine\n", want: []string{backupName}},
	}

	for name, tc := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h, s, _ := editedEight5With(t, "; mine\n")
			generated := string(readFile(t, iniPath(t, h, "8.5")))

			for _, text := range []string{generated, generated[:len(generated)-len("; mine\n")] + tc.second} {
				writeFile(t, iniPath(t, h, "8.5"), []byte(text))

				if _, err := s.SetDirective(t.Context(), DirectiveRequest{Directive: "memory_limit", Value: "512M", Force: true}); err != nil {
					t.Fatalf("SetDirective --force error = %v", err)
				}
			}

			if got := slices.Sorted(maps.Keys(backupsIn(t, h, "8.5"))); !slices.Equal(got, tc.want) {
				t.Errorf("the copies of 8.5 are %v, want %v", got, tc.want)
			}
		})
	}
}

func TestForce_KeepsBesideACopyThatHasTheName(t *testing.T) {
	t.Parallel()

	h, s, edited := editedEight5With(t, "; mine\n")
	writeFile(t, backupOf(t, h, "8.5"), []byte("older"))

	writing, err := enableGD(t, s)
	if err != nil {
		t.Fatalf("SetExtensions --force error = %v", err)
	}

	if got, want := copiesOf(writing)["8.5"], backupOf(t, h, "8.5")+".2"; got != want {
		t.Errorf("the copy = %s, want %s", got, want)
	}

	want := map[string]string{backupName: "older", backupName + ".2": edited}
	if diff := cmp.Diff(want, backupsIn(t, h, "8.5")); diff != "" {
		t.Errorf("the copies of 8.5 (-want +got):\n%s", diff)
	}
}

func TestForce_WritesNothingWhenACopyCannotBeSaved(t *testing.T) {
	t.Parallel()

	h, s, _ := editedEight5With(t, "; mine\n")
	handEdit(t, h, "8.4", appendLines("; mine too\n"))

	// The copy of 8.4 is saved before the one of 8.5 fails.
	if err := os.Mkdir(backupOf(t, h, "8.5"), 0o750); err != nil {
		t.Fatal(err)
	}

	before := snapshot(t, h.Root())

	if _, err := enableGD(t, s); err == nil {
		t.Fatal("SetExtensions --force with a copy that cannot be saved = nil error")
	}

	assertNothingWritten(t, h, before)
}

func TestForce_KeepsNoCopyWhenPHPDoesNotStart(t *testing.T) {
	t.Parallel()

	h, s, _ := editedEight5With(t, "; mine\n")
	putLayer(t, h.GlobalLayerPath(), "[settings]\n\"phpv_test.startup_error\" = \"broken on purpose\"\n")
	before := snapshot(t, h.Root())

	_, err := enableGD(t, s)
	if _, ok := errors.AsType[*CheckError](err); !ok {
		t.Fatalf("SetExtensions --force error = %v, want a *CheckError", err)
	}

	assertNothingWritten(t, h, before)
}

func TestIniEdit_ForceSaysWhereItKeptTheHandEditedPHPIni(t *testing.T) {
	t.Parallel()

	_, s, _ := editedEight5With(t, "; mine\n")
	editor := waitingEditor(platformtest.NewFakeEditor(t, "[settings]\nmemory_limit = \"1G\"\n\n[extensions]\n"))

	got := runCommand(t, "en", s.WithEditor(editor), "ini", "edit", "--force")

	want := "The old php.ini is saved as " + filepath.Join("versions", "8.5", backupName)
	if got.code != 0 || !strings.Contains(got.stdout+got.stderr, want) {
		t.Errorf("phpv ini edit --force = %+v, want exit 0 and %q", got, want)
	}
}
