package phpini

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// readOnlyService returns a Service over versions 8.4 and 8.5, whose global
// layer and php.ini files phpv wrote.
func readOnlyService(t *testing.T) (home.Home, *Service) {
	t.Helper()

	h, s := newTestService(t)
	applyOK(t, s, memoryLimit(), ApplyOptions{})

	return h, s
}

// assertReadOnlyError fails unless err is a *home.ReadOnlyError that names
// path.
func assertReadOnlyError(t *testing.T, err error, path string) {
	t.Helper()

	if readOnly, ok := errors.AsType[*home.ReadOnlyError](err); !ok || readOnly.Path != path {
		t.Errorf("error = %v, want a *home.ReadOnlyError for %s", err, path)
	}
}

func TestApplyChanges_StopsAtAReadOnlyFileBeforeWritingAnything(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// readOnly names the files that become read-only: "global" for the
		// global layer, and a minor for the php.ini of that version.
		readOnly []string
		// first is the file that the error names, in the same notation.
		first string
	}{
		{name: "the_global_layer", readOnly: []string{"global"}, first: "global"},
		{name: "the_php_ini_of_one_version", readOnly: []string{"8.5"}, first: "8.5"},
		{name: "the_layer_before_the_versions", readOnly: []string{"8.4", "global"}, first: "global"},
		{name: "the_versions_in_order", readOnly: []string{"8.5", "8.4"}, first: "8.4"},
	}

	for _, tc := range tests {
		for suffix, opts := range map[string]ApplyOptions{"": {}, "_with_force": {Force: true}} {
			t.Run(tc.name+suffix, func(t *testing.T) {
				t.Parallel()

				h, s := readOnlyService(t)
				path := readOnlyFiles(t, h, tc.readOnly)
				before := snapshot(t, h.Root())

				_, err := s.ApplyChanges(t.Context(), []Change{gdOn()}, opts)

				assertReadOnlyError(t, err, path(tc.first))
				assertNothingWritten(t, h, before)
			})
		}
	}
}

// readOnlyFiles makes the files that names say read-only, and returns what
// maps each name to the path of its file.
func readOnlyFiles(t *testing.T, h home.Home, names []string) func(name string) string {
	t.Helper()

	path := func(name string) string {
		if name == "global" {
			return h.GlobalLayerPath()
		}

		return iniPath(t, h, name)
	}

	for _, name := range names {
		platformtest.ReadOnly(t, path(name))
	}

	return path
}

func TestApplyChanges_ForceDoesNotPassAReadOnlyEditedPHPIniAndKeepsNoCopy(t *testing.T) {
	t.Parallel()

	h, s := readOnlyService(t)
	handEdit(t, h, "8.5", appendLines("; mine\n"))
	path := readOnlyFiles(t, h, []string{"8.5"})
	before := snapshot(t, h.Root())

	_, err := s.ApplyChanges(t.Context(), []Change{gdOn()}, ApplyOptions{Force: true})

	assertReadOnlyError(t, err, path("8.5"))
	assertNothingWritten(t, h, before)
}

func TestApplyChanges_NamesAHandEditBeforeAReadOnlyPHPIni(t *testing.T) {
	t.Parallel()

	h, s := readOnlyService(t)

	want := editByHand(t, h, map[string]func([]byte) []byte{
		"8.5": func(text []byte) []byte { return append(text, "memory_limit = 1G\n"...) },
	})
	readOnlyFiles(t, h, []string{"8.5"})
	before := snapshot(t, h.Root())

	_, err := s.ApplyChanges(t.Context(), []Change{gdOn()}, ApplyOptions{})
	if edited, ok := errors.AsType[*EditedError](err); !ok || !cmp.Equal(edited, want) {
		t.Fatalf("ApplyChanges(gd on) with a php.ini edited by hand and read-only error = %v, want %v", err, want)
	}

	assertNothingWritten(t, h, before)

	_, err = s.ApplyChanges(t.Context(), []Change{gdOn()}, ApplyOptions{Force: true})

	assertReadOnlyError(t, err, iniPath(t, h, "8.5"))
	assertNothingWritten(t, h, before)
}

func TestApplyChanges_ARunThatChangesNothingStopsAtAReadOnlyPHPIniItRegenerates(t *testing.T) {
	t.Parallel()

	h, s := readOnlyService(t)

	// A php.ini that matches the layers is not replaced, so it may be read-only.
	readOnlyFiles(t, h, []string{"8.4"})

	if _, err := s.ApplyChanges(t.Context(), nil, ApplyOptions{}); err != nil {
		t.Fatalf("ApplyChanges() with every php.ini as the layers render it error = %v, want none", err)
	}

	// A layer that changed under the php.ini makes phpv replace it.
	putLayer(t, h.GlobalLayerPath(), "[settings]\nmemory_limit = \"1G\"\n")
	before := snapshot(t, h.Root())

	_, err := s.ApplyChanges(t.Context(), nil, ApplyOptions{})

	assertReadOnlyError(t, err, iniPath(t, h, "8.4"))
	assertNothingWritten(t, h, before)
}

func TestSyncExtensions_DryRunStopsAtAReadOnlyFileUnlessThereIsNothingToWrite(t *testing.T) {
	t.Parallel()

	both := syncBuild{dlls: []string{"gd", "redis"}}

	tests := []struct {
		name     string
		readOnly string
	}{
		{name: "the_global_layer", readOnly: "global"},
		{name: "the_php_ini_of_a_version", readOnly: "8.4"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newSyncService(t, map[string]syncBuild{"8.4": both, "8.5": both})
			setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "gd"))

			path := readOnlyFiles(t, h, []string{tc.readOnly})(tc.readOnly)
			before := snapshot(t, h.Root())

			_, err := s.SyncExtensions(t.Context(), SyncRequest{Names: []string{"gd", "redis"}, DryRun: true})

			assertReadOnlyError(t, err, path)
			assertNothingWritten(t, h, before)

			if _, err := s.SyncExtensions(t.Context(), SyncRequest{Names: []string{"gd"}, DryRun: true}); err != nil {
				t.Errorf("SyncExtensions(gd, dry run) with nothing to turn on error = %v, want none: it writes nothing", err)
			}
		})
	}
}

func TestImport_StopsAtAReadOnlyFileBeforeWritingAnything(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		// readOnly returns the file of 8.5 that becomes read-only.
		readOnly func(t *testing.T, h home.Home) string
	}{
		{name: "the_layer_of_a_version", readOnly: func(t *testing.T, h home.Home) string { t.Helper(); return mustLayerPath(t, h, "8.5") }},
		{name: "the_php_ini_of_a_version", readOnly: func(t *testing.T, h home.Home) string { t.Helper(); return iniPath(t, h, "8.5") }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := readOnlyService(t)
			applyOK(t, s, Change{Version: "8.5", Edits: []Edit{SetSetting{Directive: "display_errors", Value: "On"}}}, ApplyOptions{})

			// 8.4 comes first, and nothing of it stops the import.
			handEdit(t, h, "8.4", appendLines("display_errors = Off\n"))
			handEdit(t, h, "8.5", appendLines("log_errors = On\n"))

			path := tc.readOnly(t, h)
			platformtest.ReadOnly(t, path)

			before := snapshot(t, h.Root())

			_, err := s.Import(t.Context(), ImportRequest{})

			assertReadOnlyError(t, err, path)
			assertNothingWritten(t, h, before)
		})
	}
}

func TestImport_AReadOnlyLayerThatTakesNothingStopsNothing(t *testing.T) {
	t.Parallel()

	h, s := readOnlyService(t)
	applyOK(t, s, Change{Version: "8.5", Edits: []Edit{SetSetting{Directive: "display_errors", Value: "On"}}}, ApplyOptions{})

	// A comment is a hand edit that no layer takes, so only the php.ini is
	// written again.
	handEdit(t, h, "8.5", appendLines("; a note\n"))
	platformtest.ReadOnly(t, mustLayerPath(t, h, "8.5"))

	if got := importOK(t, s, ""); len(got.Versions) != 1 || !got.Versions[0].Written {
		t.Errorf("Import(everything) with nothing for a read-only layer = %+v, want the php.ini of 8.5 written", got)
	}
}

func TestEdit_AReadOnlyFileStopsBeforeTheEditorOpens(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name     string
		readOnly string
	}{
		{name: "the_layer", readOnly: "global"},
		{name: "the_php_ini_of_a_version", readOnly: "8.5"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			withGeneratedLayers(t, h, s, handLayer)

			path := readOnlyFiles(t, h, []string{tc.readOnly})(tc.readOnly)
			before := snapshot(t, h.Root())
			fake := platformtest.NewFakeEditor(t, fixedCopy)

			err := editFails(t, s, waitingEditor(fake), EditRequest{Force: true, Dialogue: noUser()})

			assertReadOnlyError(t, err, path)

			if fake.Runs() != 0 {
				t.Errorf("the editor ran %d times, want 0: the user never edits in vain", fake.Runs())
			}

			assertNothingWritten(t, h, before)
		})
	}
}

func TestCheckReadOnly_NamesTheFirstReadOnlyPHPIniOfTheVersionsAsked(t *testing.T) {
	t.Parallel()

	h, s := readOnlyService(t)
	readOnlyFiles(t, h, []string{"global", "8.5"})

	if err := s.CheckReadOnly([]string{"8.4"}); err != nil {
		t.Errorf("CheckReadOnly(8.4) with the php.ini of 8.5 read-only error = %v, want none", err)
	}

	assertReadOnlyError(t, s.CheckReadOnly([]string{"8.4", "8.5"}), iniPath(t, h, "8.5"))
}
