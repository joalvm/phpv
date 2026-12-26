package phpini

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
)

// layerFileText returns the text of the layer file of minor, or of the global
// layer when minor is "".
func layerFileText(t *testing.T, h home.Home, minor string) string {
	t.Helper()

	path := h.GlobalLayerPath()

	if minor != "" {
		var err error
		if path, err = h.LayerPath(minor); err != nil {
			t.Fatalf("LayerPath(%q) error = %v", minor, err)
		}
	}

	return string(readFile(t, path))
}

func TestApplyChanges_TurnExtensionKeepsAVersionLayerSmall(t *testing.T) {
	t.Parallel()

	turn := func(version string, on bool) Change {
		return Change{Version: version, Edits: []Edit{TurnExtension{Name: "gd", On: on}}}
	}

	tests := []struct {
		name          string
		global, own   string
		changes       []Change
		want, wantAll string
	}{
		{
			name:    "the_global_layer_already_gives_it",
			global:  "[extensions]\ngd = true\n",
			own:     "[extensions]\ngd = false\n",
			changes: []Change{turn("8.5", true)},
			want:    "[extensions]\n",
			wantAll: "[extensions]\ngd = true\n",
		},
		{
			name:    "the_global_layer_gives_the_opposite",
			global:  "[extensions]\ngd = true\n",
			changes: []Change{turn("8.5", false)},
			want:    "[extensions]\ngd = false\n",
			wantAll: "[extensions]\ngd = true\n",
		},
		{
			name:    "a_later_change_of_the_call_gives_it",
			changes: []Change{turn("8.5", true), turn("", true)},
			want:    "",
			wantAll: "[extensions]\ngd = true\n",
		},
		{
			name:    "a_change_of_the_call_takes_it_away",
			global:  "[extensions]\ngd = true\n",
			changes: []Change{turn("8.5", true), turn("", false)},
			want:    "[extensions]\ngd = true\n",
			wantAll: "[extensions]\ngd = false\n",
		},
		{
			name:    "the_global_layer_gets_the_state",
			changes: []Change{turn("", false)},
			wantAll: "[extensions]\ngd = false\n",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			writeLayerFile(t, h, "", tc.global)
			writeLayerFile(t, h, "8.5", tc.own)

			// Asked twice, the second call finds it done and leaves the files.
			for range 2 {
				applyChangesOK(t, s, tc.changes, ApplyOptions{})

				for version, want := range map[string]string{"8.5": tc.want, "": tc.wantAll} {
					if diff := cmp.Diff(want, layerFileText(t, h, version)); diff != "" {
						t.Errorf("the layer of %q (-want +got):\n%s", version, diff)
					}
				}
			}
		})
	}
}
