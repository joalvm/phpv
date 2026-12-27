package phpini

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// settingValuesOf returns the row of directive in list.
func settingValuesOf(t *testing.T, list SettingList, directive string) SettingValues {
	t.Helper()

	for _, row := range list.Settings {
		if row.Directive == directive {
			return row
		}
	}

	t.Fatalf("SettingList() has no row of %s", directive)

	return SettingValues{}
}

func TestSettingList_GivesWhatEachPHPUsesAndWhoSetIt(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	phpexectest.Knows(t, versionFolder(t, h, "8.5"), map[string]string{"max_memory_limit": "-1"})
	setOK(t, s, directive("", "memory_limit", "-1"))
	setOK(t, s, directive("", "max_memory_limit", "1G"))
	setOK(t, s, directive("8.5", "memory_limit", "512M"))
	// PHP gives 1 for On, and 8.5 does not know xdebug.mode.
	setOK(t, s, directive("8.5", "display_errors", "On"))
	setOK(t, s, directive("8.5", "xdebug.mode", "debug"))

	list, err := s.SettingList(t.Context(), "")
	if err != nil {
		t.Fatalf("SettingList() error = %v", err)
	}

	tests := []SettingValues{
		{
			Directive: "max_memory_limit",
			Values:    map[string]*string{"8.4": nil, "8.5": new("1G")},
			SetBy:     map[string]string{"8.4": SettingFromGlobal, "8.5": SettingFromGlobal},
			Layers:    map[string]*string{"8.4": nil, "8.5": nil},
			Global:    new("1G"),
		},
		{
			Directive: "memory_limit",
			Values:    map[string]*string{"8.4": new("-1"), "8.5": new("512M")},
			SetBy:     map[string]string{"8.4": SettingFromGlobal, "8.5": SettingFromVersion},
			Layers:    map[string]*string{"8.4": nil, "8.5": new("512M")},
			Global:    new("-1"),
		},
		{
			Directive: "post_max_size",
			Values:    map[string]*string{"8.4": new("8M"), "8.5": new("8M")},
			SetBy:     map[string]string{"8.4": SettingFromBase, "8.5": SettingFromBase},
			Layers:    map[string]*string{"8.4": nil, "8.5": nil},
		},
		{
			Directive: "xdebug.mode",
			Values:    map[string]*string{"8.4": nil, "8.5": nil},
			SetBy:     map[string]string{"8.4": SettingFromBase, "8.5": SettingFromVersion},
			Layers:    map[string]*string{"8.4": nil, "8.5": new("debug")},
		},
	}

	for _, want := range tests {
		if diff := cmp.Diff(want, settingValuesOf(t, list, want.Directive)); diff != "" {
			t.Errorf("SettingList(), %s mismatch (-want +got):\n%s", want.Directive, diff)
		}
	}

	if diff := cmp.Diff([]string{"8.4", "8.5"}, list.Versions); diff != "" {
		t.Errorf("SettingList().Versions mismatch (-want +got):\n%s", diff)
	}
}

func TestSettingList_AsksTheOneVersionItIsGiven(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	breakPHP(t, h, "8.4")

	list, err := s.SettingList(t.Context(), "8.5")
	if err != nil {
		t.Fatalf("SettingList(8.5) error = %v, want none, with the PHP of 8.4 not asked", err)
	}

	if diff := cmp.Diff([]string{"8.5"}, list.Versions); diff != "" {
		t.Errorf("SettingList(8.5).Versions mismatch (-want +got):\n%s", diff)
	}
}

func TestSettingList_WithNoVersionInstalledHasNoColumnAndNoRow(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait})
	s := New(h).WithClock(frozenClock())
	putLayer(t, h.GlobalLayerPath(), "[settings]\nmemory_limit = \"1G\"\n")

	got, err := s.SettingList(t.Context(), "")
	if err != nil {
		t.Fatalf("SettingList() error = %v", err)
	}

	want := SettingList{Versions: []string{}, Settings: []SettingValues{}, Notices: []Notice{}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SettingList() mismatch (-want +got):\n%s", diff)
	}
}

func TestSettingList_ReportsAVersionThatIsNotInstalledAndAPHPThatDoesNotRun(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	breakPHP(t, h, "8.5")

	_, err := s.SettingList(t.Context(), "8.3")
	if _, ok := errors.AsType[*NotInstalledError](err); !ok {
		t.Errorf("SettingList(8.3) error = %v, want a *NotInstalledError", err)
	}

	_, err = s.SettingList(t.Context(), "")
	if _, ok := errors.AsType[*PHPError](err); !ok {
		t.Errorf("SettingList() error = %v, want a *PHPError", err)
	}
}
