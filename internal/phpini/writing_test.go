package phpini

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestWriting_PrintsEveryListAndANullValueAsJSON(t *testing.T) {
	t.Parallel()

	withUnset := newWriting("8.4")
	withUnset.Changed = append(withUnset.Changed, ChangedName{Kind: KindSetting, Name: "memory_limit"})

	tests := []struct {
		name    string
		writing Writing
		want    string
	}{
		{
			name:    "nothing_done_in_the_global_layer",
			writing: newWriting(""),
			want:    `{"layer":"global","changed":[],"unchanged":[],"versions":[],"notices":[]}`,
		},
		{
			name:    "a_setting_unset_in_a_version_layer",
			writing: withUnset,
			want:    `{"layer":"8.4","changed":[{"kind":"setting","name":"memory_limit","value":null}],"unchanged":[],"versions":[],"notices":[]}`,
		},
		{
			name: "everything_filled",
			writing: Writing{
				Layer:     "global",
				Changed:   []ChangedName{{Kind: KindExtension, Name: "gd", Value: new("on")}},
				Unchanged: []string{"zip"},
				Versions:  []RegeneratedVersion{{Version: "8.5", Written: true, Skipped: []string{"opcache"}, Backup: new("php.ini.phpv-bak")}},
				Notices:   []Notice{{Code: NoticeDLLMissing, Name: "xdebug", Version: "8.4"}},
			},
			want: `{"layer":"global","changed":[{"kind":"extension","name":"gd","value":"on"}],"unchanged":["zip"],` +
				`"versions":[{"version":"8.5","written":true,"skipped":["opcache"],"backup":"php.ini.phpv-bak","error":null}],` +
				`"notices":[{"code":"dll_missing","name":"xdebug","version":"8.4"}]}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := json.Marshal(tc.writing)
			if err != nil || string(got) != tc.want {
				t.Errorf("json.Marshal(%+v) = %s, %v, want %s", tc.writing, got, err, tc.want)
			}
		})
	}
}

func TestWriting_AddVersionsListsTheSkippedExtensionsByName(t *testing.T) {
	t.Parallel()

	backup := filepath.Join("versions", "8.6", "php.ini.phpv-bak")
	writing := newWriting("")
	writing.addVersions(ApplyResult{Versions: []VersionResult{
		{Version: "8.4"},
		{Version: "8.5", Written: true, Skipped: []SkippedExtension{{Version: "8.5", Extension: "opcache"}, {Version: "8.5", Extension: "intl"}}},
		{Version: "8.6", Written: true, Backup: backup, BackupName: "php.ini.phpv-bak"},
	}})

	want := []RegeneratedVersion{
		{Version: "8.4", Skipped: []string{}},
		{Version: "8.5", Written: true, Skipped: []string{"opcache", "intl"}},
		{Version: "8.6", Written: true, Skipped: []string{}, Backup: &backup, BackupName: "php.ini.phpv-bak"},
	}
	if diff := cmp.Diff(want, writing.Versions); diff != "" {
		t.Errorf("Versions after addVersions (-want +got):\n%s", diff)
	}
}
