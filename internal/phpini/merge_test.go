package phpini

import (
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
)

// buildDLLs are the extensions of the version every merge test reads: opcache
// is missing, like in the 8.5 build.
func buildDLLs() map[string]extensionKind {
	return map[string]extensionKind{
		"gd":     normalExtension,
		"intl":   normalExtension,
		"xdebug": zendExtension,
	}
}

func TestMerge_GivesTheVersionLayerTheLastWord(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		global  Layer
		version Layer
		want    mergeResult
	}{
		{
			name:    "on_in_global_off_in_the_version",
			global:  Layer{Extensions: map[string]bool{"gd": true, "intl": true}},
			version: Layer{Extensions: map[string]bool{"gd": false}},
			want:    mergeResult{extensions: map[string]extensionKind{"intl": normalExtension}},
		},
		{
			name:    "off_in_global_on_in_the_version",
			global:  Layer{Extensions: map[string]bool{"gd": false}},
			version: Layer{Extensions: map[string]bool{"gd": true}},
			want:    mergeResult{extensions: map[string]extensionKind{"gd": normalExtension}},
		},
		{
			name:    "missing_dll_turned_off_in_the_version",
			global:  Layer{Extensions: map[string]bool{"opcache": true}},
			version: Layer{Extensions: map[string]bool{"opcache": false}},
			want:    mergeResult{},
		},
		{
			name:    "setting_in_both",
			global:  Layer{Settings: map[string]string{"memory_limit": "-1", "max_execution_time": "30"}},
			version: Layer{Settings: map[string]string{"memory_limit": "512M"}},
			want:    mergeResult{settings: map[string]string{"memory_limit": "512M", "max_execution_time": "30"}},
		},
		{
			name:   "zend_and_normal_extensions",
			global: Layer{Extensions: map[string]bool{"gd": true, "xdebug": true}},
			want: mergeResult{extensions: map[string]extensionKind{
				"gd":     normalExtension,
				"xdebug": zendExtension,
			}},
		},
		{
			name: "no_layers",
			want: mergeResult{},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := merge("8.5", tc.global, tc.version, buildDLLs())
			if err != nil {
				t.Fatalf("merge(%+v, %+v) error = %v", tc.global, tc.version, err)
			}

			if diff := cmp.Diff(tc.want, got, cmp.AllowUnexported(mergeResult{}), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("merge(%+v, %+v) (-want +got):\n%s", tc.global, tc.version, diff)
			}
		})
	}
}

func TestMerge_SkipsAGlobalExtensionTheVersionLacks(t *testing.T) {
	t.Parallel()

	global := Layer{Extensions: map[string]bool{"gd": true, "opcache": true}}

	got, err := merge("8.5", global, Layer{}, buildDLLs())
	if err != nil {
		t.Fatalf("merge(%+v) error = %v", global, err)
	}

	want := mergeResult{
		extensions: map[string]extensionKind{"gd": normalExtension},
		skipped:    []SkippedExtension{{Version: "8.5", Extension: "opcache"}},
	}
	if diff := cmp.Diff(want, got, cmp.AllowUnexported(mergeResult{}), cmpopts.EquateEmpty()); diff != "" {
		t.Errorf("merge(%+v) (-want +got):\n%s", global, diff)
	}
}

func TestMerge_StopsOnAVersionExtensionTheVersionLacks(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		global Layer
	}{
		{name: "only_the_version_turns_it_on"},
		{name: "both_turn_it_on", global: Layer{Extensions: map[string]bool{"opcache": true}}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			version := Layer{Extensions: map[string]bool{"gd": true, "opcache": true}}

			_, err := merge("8.5", tc.global, version, buildDLLs())

			missing, ok := errors.AsType[*MissingDLLError](err)
			if !ok {
				t.Fatalf("merge(%+v, %+v) error = %v, want a *MissingDLLError", tc.global, version, err)
			}

			want := &MissingDLLError{Version: "8.5", Extension: "opcache"}
			if diff := cmp.Diff(want, missing); diff != "" {
				t.Errorf("merge(%+v, %+v) error (-want +got):\n%s", tc.global, version, diff)
			}
		})
	}
}
