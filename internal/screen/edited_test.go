package screen

import (
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/home"
)

// saving is one of the two tabs that save, as a test drives it: how it opens,
// with the scene that it needs, and the keys that leave a change and save it.
type saving struct {
	name  string
	scene func() scene
	open  opener
	keys  []string
	// again are the keys that save once more, after a save that wrote nothing.
	again []string
}

// savingTabs returns the two tabs that save.
func savingTabs() []saving {
	return []saving{
		{name: "extensions", scene: extensionsScene, open: extensionsOpen, keys: []string{"/", "g", "d", "enter", "space", "ctrl+s"}, again: []string{"ctrl+s"}},
		{name: "settings", scene: extensionsScene, open: settingsOpen, keys: []string{"enter", "1", "enter", "ctrl+s"}, again: []string{"ctrl+s"}},
	}
}

// editIni adds line by hand to the php.ini of each of minors in h, and returns
// the text of each.
func editIni(t *testing.T, h home.Home, line string, minors ...string) map[string]string {
	t.Helper()

	texts := map[string]string{}

	for _, minor := range minors {
		path := filepath.Join(h.VersionsDir(), minor, "php.ini")
		texts[minor] = readFileText(t, path) + line

		if err := os.WriteFile(path, []byte(texts[minor]), 0o600); err != nil {
			t.Fatalf("edit the php.ini of %s: %v", minor, err)
		}
	}

	return texts
}

// readFileText returns the text of the file at path, or "" when there is none.
func readFileText(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatalf("read %s: %v", path, err)
	}

	return string(data)
}

// iniAndCopies returns the text of the php.ini of each of minors in h, and of
// its first backup.
func iniAndCopies(t *testing.T, h home.Home, minors []string) (inis, copies map[string]string) {
	t.Helper()

	inis, copies = map[string]string{}, map[string]string{}

	for _, minor := range minors {
		path := filepath.Join(h.VersionsDir(), minor, "php.ini")
		inis[minor] = readFileText(t, path)

		if kept := readFileText(t, path+".phpv-bak"); kept != "" {
			copies[minor] = kept
		}
	}

	return inis, copies
}

// asked opens the tab of s, edits by hand the php.ini of minors, and saves.
func (s saving) asked(t *testing.T, m machine, minors ...string) (Model, map[string]string) {
	t.Helper()

	open := s.open(t, m, 80, 24)
	texts := editIni(t, m.home, "; mine\n", minors...)

	return pressed(t, open, s.keys...), texts
}

func TestSave_OverAHandEditedPHPIniAsksAndAYesKeepsACopy(t *testing.T) {
	t.Parallel()

	edits := map[string]struct {
		minors   []string
		question string
	}{
		"one_version":  {minors: []string{"8.5"}, question: "El php.ini de PHP 8.5 se editó a mano"},
		"two_versions": {minors: []string{"8.4", "8.5"}, question: "Los php.ini de PHP 8.4 y 8.5 se editaron a mano"},
	}

	for _, tab := range savingTabs() {
		for name, edit := range edits {
			t.Run(tab.name+"_"+name, func(t *testing.T) {
				t.Parallel()

				m := newMachine(t, spanish, tab.scene())
				got, texts := tab.asked(t, m, edit.minors...)

				mustAsk(t, got, edit.question, "phpv ini import conserva esos cambios")

				inis, copies := iniAndCopies(t, m.home, edit.minors)
				if diff := cmp.Diff(texts, inis); diff != "" || len(copies) != 0 {
					t.Fatalf("before an answer the php.ini changed (-want +got):\n%s\nand the copies are %v", diff, copies)
				}

				yes := pressed(t, got, "s")
				mustKeep(t, m, texts, consoletest.Collapsed(text(yes)))
			})
		}
	}
}

// mustKeep fails unless each php.ini of texts, which holds its edit, is now a
// new one with the edit in a copy beside it, which said, the screen, names.
func mustKeep(t *testing.T, m machine, texts map[string]string, said string) {
	t.Helper()

	minors := slices.Sorted(maps.Keys(texts))
	inis, copies := iniAndCopies(t, m.home, minors)

	if diff := cmp.Diff(texts, copies); diff != "" {
		t.Errorf("the copies after a yes (-want +got):\n%s", diff)
	}

	for _, minor := range minors {
		if strings.Contains(inis[minor], "; mine") {
			t.Errorf("the php.ini of %s holds the edit after a yes", minor)
		}

		want := "se guardó como " + filepath.Join("versions", minor, "php.ini.phpv-bak")
		if !strings.Contains(said, want) {
			t.Errorf("after a yes the screen does not say %q:\n%s", want, said)
		}
	}
}

// mustAsk fails unless the screen of m asks a question of yes or no that says
// each of want.
func mustAsk(t *testing.T, m Model, want ...string) {
	t.Helper()

	said := consoletest.Collapsed(text(m))
	if !m.asking() {
		t.Fatalf("the screen asks nothing:\n%s", text(m))
	}

	for _, part := range want {
		if !strings.Contains(said, part) {
			t.Fatalf("the question does not say %q:\n%s", part, said)
		}
	}
}

func TestSave_ANoOrEscWritesNothingAndKeepsTheChange(t *testing.T) {
	t.Parallel()

	for _, tab := range savingTabs() {
		for _, answer := range []string{"n", "esc"} {
			t.Run(tab.name+"_"+answer, func(t *testing.T) {
				t.Parallel()

				m := newMachine(t, spanish, tab.scene())
				got, texts := tab.asked(t, m, "8.5")

				stayed := pressed(t, got, answer)

				inis, copies := iniAndCopies(t, m.home, []string{"8.5"})
				if diff := cmp.Diff(texts, inis); diff != "" || len(copies) != 0 {
					t.Errorf("after %s the php.ini changed (-want +got):\n%s\nand the copies are %v", answer, diff, copies)
				}

				if stayed.asking() || stayed.working() {
					t.Fatalf("after %s the screen asks or works:\n%s", answer, text(stayed))
				}

				mustAsk(t, pressed(t, stayed, tab.again...), "¿Escribirlo de nuevo?")
			})
		}
	}
}

func TestSave_AnEditWhileTheQuestionWaitsIsKeptToo(t *testing.T) {
	t.Parallel()

	m := newMachine(t, spanish, extensionsScene())
	got, _ := savingTabs()[0].asked(t, m, "8.5")

	latest := editIni(t, m.home, "; later\n", "8.5")
	pressed(t, got, "s")

	if _, copies := iniAndCopies(t, m.home, []string{"8.5"}); !cmp.Equal(copies, latest) {
		t.Errorf("the copies = %v, want the latest text %v", copies, latest)
	}
}

func TestSave_TheQuestionOverAHandEditedPHPIni(t *testing.T) {
	t.Parallel()

	for _, width := range []int{50, 80} {
		t.Run(fmt.Sprintf("%d_columns", width), func(t *testing.T) {
			t.Parallel()

			consoletest.EachLook(t, consoletest.Looks(), func(t *testing.T, look consoletest.Look) string {
				t.Helper()

				m := newMachine(t, look.Lang, extensionsScene())
				m.options.Color = look.Color
				open := extensionsOpen(t, m, width, 24)
				editIni(t, m.home, "; mine\n", "8.4", "8.5")

				return pressed(t, open, savingTabs()[0].keys...).View().Content
			})
		})
	}
}

// updating returns a driver of the screen on Versions, after u over a machine
// whose 8.4 and 8.5 are behind and with the php.ini of minors edited by hand,
// once it asks, and the text of each php.ini.
func updating(t *testing.T, minors []string) (*driver, machine, map[string]string) {
	t.Helper()

	s := behindScene()
	s.installed["8.5"] = "8.5.12"
	s.published[1].zip = true
	s.global = []string{"gd"}

	m := newMachine(t, spanish, s)
	d := driven(t, versionsOpen(t, m, 300, 40), nil)
	texts := editIni(t, m.home, "; mine\n", minors...)

	d.press("u")
	d.until(asking)

	return d, m, texts
}

func TestVersions_UOverAHandEditedPHPIniAsksAndAYesUpdatesKeepingACopy(t *testing.T) {
	t.Parallel()

	for name, minors := range map[string][]string{"one_version": {"8.4"}, "two_versions": {"8.4", "8.5"}} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			d, m, texts := updating(t, minors)

			mustAsk(t, d.m, "phpv ini import conserva esos cambios", "a mano")

			d.press("s")
			said := consoletest.Collapsed(text(d.finish()))

			if _, copies := iniAndCopies(t, m.home, minors); !cmp.Equal(copies, texts) {
				t.Errorf("the copies = %v, want %v", copies, texts)
			}

			for _, minor := range minors {
				kept := "Tu php.ini anterior está en " + filepath.Join(m.home.VersionsDir(), minor, "php.ini.phpv-bak")
				if !strings.Contains(said, kept) {
					t.Errorf("the screen does not say %q:\n%s", kept, said)
				}
			}
		})
	}
}

func TestVersions_UOverAHandEditedPHPIniWithANoOrEscChangesNothing(t *testing.T) {
	t.Parallel()

	for _, answer := range []string{"n", "esc"} {
		t.Run(answer, func(t *testing.T) {
			t.Parallel()

			d, m, texts := updating(t, []string{"8.4"})
			d.press(answer)
			got := d.finish()

			inis, copies := iniAndCopies(t, m.home, []string{"8.4"})
			if diff := cmp.Diff(texts, inis); diff != "" || len(copies) != 0 {
				t.Errorf("after %s the php.ini changed (-want +got):\n%s\nand the copies are %v", answer, diff, copies)
			}

			if got.asking() || got.working() {
				t.Errorf("after %s the screen asks or works:\n%s", answer, text(got))
			}

			mustSay(t, got, "8.4.27", "8.4.28 ya salió")
		})
	}
}
