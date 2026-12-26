package phpini

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// In the service of these tests, 8.5 has no php_opcache.dll and 8.4 has one.
func TestExtEnable_SaysAMissingDLLOfEveryVersionOnceWhetherOrNotItChanges(t *testing.T) {
	t.Parallel()

	const warning = "PHP 8.5 skips opcache"

	_, s := newTestService(t)

	for _, run := range []string{"that turns it on", "with it already on"} {
		if got := runCommand(t, "en", s, "ext", "enable", "gd", "opcache"); got.code != 0 || strings.Count(got.stdout, warning) != 1 {
			t.Errorf("phpv ext enable gd opcache, the run %s = %+v, want exit 0 and %q once", run, got, warning)
		}

		got := runCommand(t, "en", s, "ext", "enable", "gd", "opcache", "--json")

		var document struct{ Notices []Notice }
		if err := json.Unmarshal([]byte(got.stdout), &document); err != nil || got.code != 0 {
			t.Fatalf("phpv ext enable gd opcache --json = %+v, %v, want exit 0 and one document", got, err)
		}

		want := []Notice{{Code: NoticeDLLMissing, Name: "opcache", Version: "8.5"}}
		if diff := cmp.Diff(want, document.Notices); diff != "" {
			t.Errorf("phpv ext enable gd opcache --json, the run %s, notices (-want +got):\n%s", run, diff)
		}
	}
}

func TestExtEnable_ForAVersionRefusesAMissingDLLAlsoOfWhatTheSettingsTurnOn(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		before []string
		args   []string
		code   string
	}{
		{name: "new", args: []string{"gd", "opcache"}, code: "missing_dll"},
		{name: "already_on", before: []string{"opcache"}, args: []string{"opcache"}, code: "missing_dll"},
		{name: "already_on_among_others", before: []string{"gd", "opcache"}, args: []string{"gd", "opcache"}, code: "missing_dll"},
		{name: "a_name_no_version_knows", args: []string{"nosuch"}, code: "extension_unknown"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			if len(tc.before) > 0 {
				setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", tc.before...))
			}

			before := snapshot(t, h.Root())
			args := append([]string{"ext", "enable", "--php", "8.5"}, tc.args...)

			text := runCommand(t, "en", s, args...)
			document := runCommand(t, "en", s, append(args, "--json")...)

			if text.code != 1 || document.code != 1 || !strings.Contains(document.stdout, `"code": "`+tc.code+`"`) {
				t.Errorf("phpv %v = %+v and with --json %+v, want exit 1 with %s", args, text, document, tc.code)
			}

			assertNothingWritten(t, h, before)
		})
	}
}

func TestExtEnable_ForAVersionNeedsNoDLLForWhatItsPHPBuildsIn(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	got := runCommand(t, "en", s, "ext", "enable", "json", "gd", "--php", "8.5")
	if got.code != 0 || got.stderr != "" || strings.Contains(got.stdout, "skips") {
		t.Errorf("phpv ext enable json gd --php 8.5 = %+v, want exit 0 with no warning", got)
	}
}

func TestSyncExtensions_NoticesEachSkippedExtensionThatNoNeedOfPECLSays(t *testing.T) {
	t.Parallel()

	_, s := newSyncService(t, map[string]syncBuild{
		"8.4": {dlls: []string{"intl"}},
		"8.5": {dlls: []string{"gd"}},
	})
	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "", "intl"))

	got := syncOK(t, s, SyncRequest{Version: "8.5", Names: []string{"gd", "redis"}})

	want := []Notice{{Code: NoticeDLLMissing, Name: "intl", Version: "8.5"}}
	if diff := cmp.Diff(want, got.Notices); diff != "" {
		t.Errorf("SyncExtensions(gd redis) notices (-want +got):\n%s", diff)
	}
}
