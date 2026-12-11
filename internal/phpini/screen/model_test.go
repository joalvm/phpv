package screen

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
)

func TestScreen_ShowsTheExtensionsTabOnceItHasRead(t *testing.T) {
	t.Parallel()

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		t.Run(string(lang), func(t *testing.T) {
			t.Parallel()

			tm := startScreen(t, lang, 80, 10)
			tm.Send(press("q"))

			assertGolden(t, finish(t, tm).View().Content)
		})
	}
}

func TestScreen_TabSwitchesBetweenTheTabs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		keys []string
		want []string
	}{
		{"opens_on_extensions", nil, []string{"[Extensions]", " Settings ", "extension", "global", "8.4", "8.5"}},
		{"tab_shows_settings", []string{"tab"}, []string{" Extensions ", "[Settings]", "directive", "global", "8.4", "8.5", "effective 8.5"}},
		{"tab_again_is_back_on_extensions", []string{"tab", "tab"}, []string{"[Extensions]", " Settings ", "extension"}},
		{"another_key_leaves_the_tab_alone", []string{"x", "delete"}, []string{"[Extensions]"}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			tm := startScreen(t, i18n.English, 80, 10)

			for _, name := range test.keys {
				tm.Send(press(name))
			}

			tm.Send(press("q"))

			got := finish(t, tm).View().Content
			for _, want := range test.want {
				if !strings.Contains(got, want) {
					t.Errorf("the frame after %v lacks %q:\n%s", test.keys, want, got)
				}
			}
		})
	}
}

func TestScreen_HelpListsEveryKey(t *testing.T) {
	t.Parallel()

	for _, lang := range []i18n.Lang{i18n.English, "es"} {
		t.Run(string(lang), func(t *testing.T) {
			t.Parallel()

			tm := startScreen(t, lang, 80, 24)
			tm.Send(press("?"))
			tm.Send(press("q"))

			got := finish(t, tm).View().Content

			assertGolden(t, got)

			for _, name := range []string{"↑ ↓", "pgup pgdown", "home end", "← →", "tab", "space", "enter", "delete", "/", "ctrl+s", "esc", "?", "q", "ctrl+c"} {
				if !strings.Contains(got, name) {
					t.Errorf("the list of keys lacks %q:\n%s", name, got)
				}
			}
		})
	}
}

func TestScreen_QuitKeysEndIt(t *testing.T) {
	t.Parallel()

	for _, name := range []string{"q", "ctrl+c"} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			tm := startScreen(t, i18n.English, 80, 10)
			tm.Send(press(name))

			if got := finish(t, tm).err; got != nil {
				t.Errorf("the screen ended by %s with error %v, want none", name, got)
			}
		})
	}
}

func TestRun_ReturnsTheErrorOfReadingTheLayers(t *testing.T) {
	t.Parallel()

	h, service := newService(t)

	if err := os.MkdirAll(h.ConfigDir(), 0o750); err != nil {
		t.Fatalf("create the config folder: %v", err)
	}

	if err := os.WriteFile(filepath.Join(h.ConfigDir(), "global.toml"), []byte("[settings\n"), 0o600); err != nil {
		t.Fatalf("break the global layer: %v", err)
	}

	err := Run(context.Background(), options(t, service, i18n.English))

	var layer *phpini.LayerError
	if !errors.As(err, &layer) {
		t.Fatalf("Run with a broken global layer error = %v, want a *phpini.LayerError", err)
	}
}

func TestRun_EndsWhenItsContextEnds(t *testing.T) {
	t.Parallel()

	_, service := newService(t)
	ctx, cancel := context.WithCancel(context.Background())

	cancel()

	if err := Run(ctx, options(t, service, i18n.English)); err == nil {
		t.Error("Run with a context that ended error = nil, want the reason it stopped")
	}
}

func TestScreen_ChangesCellsAndSearchesThroughTheProgram(t *testing.T) {
	t.Parallel()

	tm := startScreen(t, i18n.English, 80, 12)

	// gd on in the global layer; opcache on in 8.4; a search that is typed
	// and dropped; then q twice, the second one to leave with the changes.
	for _, name := range []string{"space", "right", "down", "space", "/", "x", "esc", "q", "q"} {
		tm.Send(press(name))
	}

	final := finish(t, tm)

	want := map[cellKey]pendingCell{
		{tab: tabExtensions, layer: "global", name: "gd"}:   {state: phpini.ExtensionOn},
		{tab: tabExtensions, layer: "8.4", name: "opcache"}: {state: phpini.ExtensionOn},
	}
	if diff := cmp.Diff(want, final.pending, cmp.AllowUnexported(cellKey{}, pendingCell{})); diff != "" {
		t.Errorf("the changes pending when the screen ended (-want +got):\n%s", diff)
	}

	if text := final.position().search.text(); text != "" {
		t.Errorf("the filter when the screen ended is %q, want none", text)
	}
}

func TestScreen_EditsASettingThroughTheProgram(t *testing.T) {
	t.Parallel()

	tm := startScreen(t, i18n.English, 80, 12)

	// On Settings, search date.timezone, which no layer sets yet; edit it
	// in the global layer with a text that holds a / and a q, which belong
	// to the input; then leave.
	keys := []string{"tab", "/", "d", "a", "t", "e", "enter", "enter", "q", "/", "y", "enter", "q", "q"}
	for _, name := range keys {
		tm.Send(press(name))
	}

	final := finish(t, tm)

	value := "q/y"
	want := map[cellKey]pendingCell{
		{tab: tabSettings, layer: "global", name: "date.timezone"}: {value: &value},
	}

	if diff := cmp.Diff(want, final.pending, cmp.AllowUnexported(cellKey{}, pendingCell{})); diff != "" {
		t.Errorf("the changes pending when the screen ended (-want +got):\n%s", diff)
	}
}
