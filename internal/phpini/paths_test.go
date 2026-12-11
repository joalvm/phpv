package phpini

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestPaths_NamesTheGlobalLayerAndTheFilesOfTheAskedOrActiveVersion(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	layer84, err := h.LayerPath("8.4")
	if err != nil {
		t.Fatal(err)
	}

	layer85, err := h.LayerPath("8.5")
	if err != nil {
		t.Fatal(err)
	}

	global := h.GlobalLayerPath()

	if got, err := s.Paths(""); err != nil || !cmp.Equal(got, Paths{GlobalLayer: global}) {
		t.Errorf("Paths(\"\") with no active version = %+v, %v, want the global layer alone", got, err)
	}

	activate(t, h, "8.5")

	tests := []struct {
		name    string
		version string
		want    Paths
	}{
		{
			name:    "the_active_version",
			version: "",
			want: Paths{
				GlobalLayer: global, Version: new("8.5"), VersionLayer: &layer85, PHPIni: new(iniPath(t, h, "8.5")),
			},
		},
		{
			name:    "the_asked_version_over_the_active_one",
			version: "8.4",
			want: Paths{
				GlobalLayer: global, Version: new("8.4"), VersionLayer: &layer84, PHPIni: new(iniPath(t, h, "8.4")),
			},
		},
	}

	for _, tc := range tests {
		got, err := s.Paths(tc.version)
		if diff := cmp.Diff(tc.want, got); err != nil || diff != "" {
			t.Errorf("Paths(%q) %s = %v, want (-want +got):\n%s", tc.version, tc.name, err, diff)
		}
	}
}

func TestPaths_ReportsAVersionThatIsNotInstalled(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	_, err := s.Paths("8.3")

	if notInstalled, ok := errors.AsType[*NotInstalledError](err); !ok || notInstalled.Version != "8.3" {
		t.Errorf("Paths(8.3) error = %v, want a *NotInstalledError for 8.3", err)
	}
}

func TestPaths_MarshalToTheDocumentOfIniPath(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		paths Paths
		want  string
	}{
		{
			name:  "no_version",
			paths: Paths{GlobalLayer: `C:\phpv\config\global.toml`},
			want:  `{"global_layer":"C:\\phpv\\config\\global.toml","version":null,"version_layer":null,"php_ini":null}`,
		},
		{
			name: "a_version",
			paths: Paths{
				GlobalLayer: "g.toml", Version: new("8.5"), VersionLayer: new("8.5.toml"), PHPIni: new("php.ini"),
			},
			want: `{"global_layer":"g.toml","version":"8.5","version_layer":"8.5.toml","php_ini":"php.ini"}`,
		},
	}

	for _, tc := range tests {
		got, err := json.Marshal(tc.paths)
		if err != nil || string(got) != tc.want {
			t.Errorf("json.Marshal(Paths %s) = %s, %v, want %s", tc.name, got, err, tc.want)
		}
	}
}
