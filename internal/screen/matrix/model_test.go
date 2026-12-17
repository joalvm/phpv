package matrix

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/x/exp/teatest/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/phpini/phpinitest"
)

func TestScreen_ShowsTheExtensionsGridOnceItHasRead(t *testing.T) {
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

func TestScreen_HostQuitsOnlyWhenTheMatrixLetsGoOfTheKeys(t *testing.T) {
	t.Parallel()

	tm := startScreen(t, i18n.English, 80, 10)

	// The q of a search is a letter of it, and the q that follows the search
	// leaves.
	for _, name := range []string{"/", "q", "esc", "q"} {
		tm.Send(press(name))
	}

	final := finish(t, tm)
	if text := final.matrix.position().search.text(); text != "" || final.failed != nil {
		t.Errorf("the filter when the host ended is %q and the error %v, want none of them", text, final.failed)
	}
}

func TestScreen_AFailedFirstReadEndsTheHostWithItsError(t *testing.T) {
	t.Parallel()

	h, service := phpinitest.NewService(t)

	if err := os.MkdirAll(h.ConfigDir(), 0o750); err != nil {
		t.Fatalf("create the config folder: %v", err)
	}

	if err := os.WriteFile(filepath.Join(h.ConfigDir(), "global.toml"), []byte("[settings\n"), 0o600); err != nil {
		t.Fatalf("break the global layer: %v", err)
	}

	tm := teatest.NewTestModel(t, host{matrix: New(context.Background(), options(t, service, i18n.English))}, teatest.WithInitialTermSize(80, 10))

	var layer *phpini.LayerError
	if err := finish(t, tm).failed; !errors.As(err, &layer) {
		t.Fatalf("the error of a broken global layer = %v, want a *phpini.LayerError", err)
	}
}

func TestScreen_ChangesCellsAndSearchesThroughTheProgram(t *testing.T) {
	t.Parallel()

	tm := startScreen(t, i18n.English, 80, 12)

	// gd on in the global layer; opcache on in 8.4; a search that is typed
	// and dropped; then q to leave with the changes.
	for _, name := range []string{"space", "right", "down", "space", "/", "x", "esc", "q"} {
		tm.Send(press(name))
	}

	final := finish(t, tm)

	want := map[cellKey]pendingCell{
		{face: Extensions, layer: "global", name: "gd"}:   {state: phpini.ExtensionOn},
		{face: Extensions, layer: "8.4", name: "opcache"}: {state: phpini.ExtensionOn},
	}
	if diff := cmp.Diff(want, final.matrix.pending, cmp.AllowUnexported(cellKey{}, pendingCell{})); diff != "" {
		t.Errorf("the changes pending when the screen ended (-want +got):\n%s", diff)
	}

	if text := final.matrix.position().search.text(); text != "" {
		t.Errorf("the filter when the screen ended is %q, want none", text)
	}
}

func TestScreen_EditsASettingThroughTheProgram(t *testing.T) {
	t.Parallel()

	tm := startScreen(t, i18n.English, 80, 12)

	// On Settings, search date.timezone, which no layer sets yet; edit it
	// in the global layer with a text that holds a / and a q, which belong
	// to the input; then leave.
	keys := []string{"tab", "/", "d", "a", "t", "e", "enter", "enter", "q", "/", "y", "enter", "q"}
	for _, name := range keys {
		tm.Send(press(name))
	}

	final := finish(t, tm)

	value := "q/y"
	want := map[cellKey]pendingCell{
		{face: Settings, layer: "global", name: "date.timezone"}: {value: &value},
	}

	if diff := cmp.Diff(want, final.matrix.pending, cmp.AllowUnexported(cellKey{}, pendingCell{})); diff != "" {
		t.Errorf("the changes pending when the screen ended (-want +got):\n%s", diff)
	}
}
