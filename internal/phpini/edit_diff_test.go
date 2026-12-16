package phpini

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestDiffLayers_ListsEveryKeyThatDiffers(t *testing.T) {
	t.Parallel()

	before := Layer{
		Extensions: map[string]bool{"curl": true, "gd": true, "zip": false, "intl": true},
		Settings:   map[string]string{"memory_limit": "128M", "post_max_size": "8M", "error_log": "a.log"},
	}
	after := Layer{
		Extensions: map[string]bool{"curl": true, "gd": false, "zip": true, "opcache": true},
		Settings:   map[string]string{"memory_limit": "256M", "post_max_size": "8M", "date.timezone": "UTC"},
	}

	want := []ChangedName{
		changedExtension("gd", "off"),
		changedExtension("intl", "inherit"),
		changedExtension("opcache", "on"),
		changedExtension("zip", "on"),
		changedSetting("date.timezone", new("UTC")),
		changedFrom("error_log", new("a.log"), nil),
		changedFrom("memory_limit", new("128M"), new("256M")),
	}

	if diff := cmp.Diff(want, diffLayers(before, after)); diff != "" {
		t.Errorf("diffLayers() (-want +got):\n%s", diff)
	}
}

func TestDiffLayers_ListsNothingForLayersThatSayTheSame(t *testing.T) {
	t.Parallel()

	same := Layer{Extensions: map[string]bool{"gd": true}, Settings: map[string]string{"memory_limit": "1G"}}

	for name, layers := range map[string][2]Layer{
		"equal":         {same, same},
		"both_empty":    {{}, {}},
		"empty_and_nil": {{Extensions: map[string]bool{}, Settings: map[string]string{}}, {}},
	} {
		if got := diffLayers(layers[0], layers[1]); len(got) != 0 {
			t.Errorf("diffLayers(%s) = %v, want nothing", name, got)
		}
	}
}

func TestDiffLayers_AnEmptyValueIsNotARemovedSetting(t *testing.T) {
	t.Parallel()

	before := Layer{Settings: map[string]string{"error_log": "a.log"}}
	after := Layer{Settings: map[string]string{"error_log": ""}}

	if diff := cmp.Diff([]ChangedName{changedFrom("error_log", new("a.log"), new(""))}, diffLayers(before, after)); diff != "" {
		t.Errorf("diffLayers() (-want +got):\n%s", diff)
	}
}
