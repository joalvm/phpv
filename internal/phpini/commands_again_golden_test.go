package phpini

import (
	"testing"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// afterARenameScene is the scene of a command run again after a rename failed
// for minors: their php.ini kept the text it had before. PHP of 8.5 does not
// start, which none of the commands may need.
func afterARenameScene(t *testing.T, minors ...string) scene {
	t.Helper()

	h, s := afterAFailedRename(t, minors...)
	if len(minors) == 1 {
		withBrokenPHP(t, h, "8.5")
	}

	return scene{service: s.WithClock(steppingClock()), names: map[string]string{h.Root(): "<home>"}}
}

func TestExtEnable_PHPRefusesTheChange(t *testing.T) {
	t.Parallel()

	assertEnglish(t, func(t *testing.T) scene {
		t.Helper()

		h, s := newTestService(t)
		putLayer(t, h.GlobalLayerPath(), "[settings]\n\"phpv_test.startup_error\" = \"broken on purpose\"\n")

		return serviceScene(h, s)
	}, "ext", "enable", "gd")
}

func TestExtEnable_TheSameCommandAgainRegeneratesWhatAFailedRenameLeft(t *testing.T) {
	t.Parallel()

	assertEnglish(t, func(t *testing.T) scene { t.Helper(); return afterARenameScene(t, "8.4") }, "ext", "enable", "gd")
}

func TestIniSet_TheSameCommandAgainRegeneratesWhatAFailedRenameLeft(t *testing.T) {
	t.Parallel()

	assertEnglish(t, func(t *testing.T) scene { t.Helper(); return afterARenameScene(t, "8.4") }, "ini", "set", "memory_limit", "512M")
}

func TestExtEnable_AHandEditedPHPIniIsRegeneratedOnlyWithForce(t *testing.T) {
	t.Parallel()

	for name, args := range map[string][]string{
		"without_force": {"ext", "enable", "gd"},
		"with_force":    {"ext", "enable", "gd", "--force"},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assertEnglish(t, func(t *testing.T) scene {
				t.Helper()

				h, s := afterAFailedRename(t, "8.4", "8.5")
				handEdit(t, h, "8.5", appendLines("; mine\n"))

				return scene{service: s.WithClock(steppingClock()), names: map[string]string{h.Root(): "<home>"}}
			}, args...)
		})
	}
}

// editedScene is the scene of phpv ini edit, where the user saves text in the
// editor over the global layer that handLayer holds, and the php.ini files
// of both versions follow it.
func editedScene(t *testing.T, saved string) scene {
	t.Helper()

	h, s := newTestService(t)
	withGeneratedLayers(t, h, s, handLayer)

	editor := waitingEditor(platformtest.NewFakeEditor(t, saved))

	return scene{service: s.WithEditor(editor).WithClock(steppingClock()), names: map[string]string{h.Root(): "<home>"}}
}

func TestIniEdit_ShowsTheCheckAndHowManyVersionsTheSettingsReach(t *testing.T) {
	t.Parallel()

	saved := "[settings]\nmemory_limit = \"512M\"\npost_max_size = \"20M\"\n\n[extensions]\n"

	assertLooks(t, func(t *testing.T) scene { t.Helper(); return editedScene(t, saved) }, "ini", "edit")
}

func TestIniEdit_English(t *testing.T) {
	t.Parallel()

	t.Run("a_copy_that_did_not_change", func(t *testing.T) {
		t.Parallel()

		assertEnglish(t, func(t *testing.T) scene { t.Helper(); return editedScene(t, platformtest.Keep) }, "ini", "edit")
	})

	t.Run("a_copy_that_did_not_change_over_a_php_ini_to_regenerate", func(t *testing.T) {
		t.Parallel()

		assertEnglish(t, func(t *testing.T) scene {
			t.Helper()

			h, s := afterAFailedRename(t, "8.4")
			withBrokenPHP(t, h, "8.5")

			editor := waitingEditor(platformtest.NewFakeEditor(t, platformtest.Keep))

			return scene{service: s.WithEditor(editor).WithClock(steppingClock()), names: map[string]string{h.Root(): "<home>"}}
		}, "ini", "edit")
	})

	t.Run("declined_in_notepad_for_one_version", func(t *testing.T) {
		t.Parallel()

		assertEnglish(t, func(t *testing.T) scene {
			t.Helper()

			h, s := newTestService(t)
			editor := notepadEditor(platformtest.NewFakeEditor(t, platformtest.Keep))

			return scene{service: s.WithEditor(editor), names: map[string]string{h.Root(): "<home>"}, typed: "n\n"}
		}, "ini", "edit", "--php", "8.5")
	})

	t.Run("no_version_installed", func(t *testing.T) {
		t.Parallel()

		assertEnglish(t, func(t *testing.T) scene {
			t.Helper()

			h := home.New(t.TempDir(), home.Options{LockWait: testLockWait})
			editor := waitingEditor(platformtest.NewFakeEditor(t, "[settings]\nmemory_limit = \"512M\"\n"))

			return scene{service: New(h).WithEditor(editor), names: map[string]string{h.Root(): "<home>"}}
		}, "ini", "edit")
	})
}

func TestIniImport_ShowsWhatMovedWhatStayedAndTheBackup(t *testing.T) {
	t.Parallel()

	assertLooks(t, func(t *testing.T) scene {
		t.Helper()

		h, s := handEditedBoth(t)

		return scene{service: s.WithClock(steppingClock()), names: map[string]string{h.Root(): "<home>"}}
	}, "ini", "import")
}

func TestIniImport_English(t *testing.T) {
	t.Parallel()

	tests := map[string][]string{
		"nothing_to_import":       {"ini", "import"},
		"a_version_nobody_edited": {"ini", "import", "--php", "8.5"},
	}

	for name, args := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			assertEnglish(t, func(t *testing.T) scene {
				t.Helper()

				h, s := newTestService(t)
				applyOK(t, s, memoryLimit(), ApplyOptions{})

				return scene{service: s.WithClock(steppingClock()), names: map[string]string{h.Root(): "<home>"}}
			}, args...)
		})
	}
}
