package phpini

import (
	"encoding/json"
	"errors"
	"os"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/platform"
)

// activate makes minor the active version of h.
func activate(t *testing.T, h home.Home, minor string) {
	t.Helper()

	if err := platform.SetJunction(h.CurrentPath(), versionFolder(t, h, minor)); err != nil {
		t.Fatalf("make %s the active version: %v", minor, err)
	}
}

// getOK runs GetSetting, and stops the test when it fails.
func getOK(t *testing.T, s *Service, version, name string) Setting {
	t.Helper()

	got, err := s.GetSetting(t.Context(), version, name)
	if err != nil {
		t.Fatalf("GetSetting(%q, %q) error = %v", version, name, err)
	}

	return got
}

// layerFile returns the path of the layer file of minor in h.
func layerFile(t *testing.T, h home.Home, minor string) string {
	t.Helper()

	path, err := h.LayerPath(minor)
	if err != nil {
		t.Fatalf("LayerPath(%q) error = %v", minor, err)
	}

	return path
}

func TestGetSetting_NamesTheLayerThatSetsTheDirective(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setOK(t, s, directive("", "memory_limit", "512M"))
	setOK(t, s, directive("", "post_max_size", "20M"))
	setOK(t, s, directive("8.5", "post_max_size", "30M"))

	tests := []struct {
		name    string
		version string
		args    string
		want    Setting
	}{
		{
			name: "the_layer_of_the_version", version: "8.5", args: "post_max_size",
			want: Setting{Directive: "post_max_size", Version: "8.5", Value: "30M", Layer: SettingFromVersion, Known: true, File: layerFile(t, h, "8.5"), Notices: []Notice{}},
		},
		{
			name: "the_global_layer", version: "8.5", args: "memory_limit",
			want: Setting{Directive: "memory_limit", Version: "8.5", Value: "512M", Layer: SettingFromGlobal, Known: true, File: h.GlobalLayerPath(), Notices: []Notice{}},
		},
		{
			name: "the_global_layer_when_the_version_layer_lacks_it", version: "8.4", args: "post_max_size",
			want: Setting{Directive: "post_max_size", Version: "8.4", Value: "20M", Layer: SettingFromGlobal, Known: true, File: h.GlobalLayerPath(), Notices: []Notice{}},
		},
		{
			name: "the_base", version: "8.4", args: "upload_max_filesize",
			want: Setting{Directive: "upload_max_filesize", Version: "8.4", Value: "2M", Layer: SettingFromBase, Known: true, Notices: []Notice{}},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tc.want, getOK(t, s, tc.version, tc.args)); diff != "" {
				t.Errorf("GetSetting(%q, %q) (-want +got):\n%s", tc.version, tc.args, diff)
			}
		})
	}
}

func TestGetSetting_TakesTheActiveVersionWithoutAVersion(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setOK(t, s, directive("8.4", "memory_limit", "1G"))
	activate(t, h, "8.4")

	got := getOK(t, s, "", "memory_limit")

	want := Setting{Directive: "memory_limit", Version: "8.4", Value: "1G", Layer: SettingFromVersion, Known: true, File: layerFile(t, h, "8.4"), Notices: []Notice{}}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GetSetting(\"\", memory_limit) with 8.4 active (-want +got):\n%s", diff)
	}

	if other := getOK(t, s, "8.5", "memory_limit"); other.Version != "8.5" || other.Value != "128M" || other.Layer != SettingFromBase {
		t.Errorf("GetSetting(8.5, memory_limit) with 8.4 active = %+v, want the value of 8.5 from the base", other)
	}
}

func TestGetSetting_ReadsPHPWithNoPHPIniWhenTheVersionHasNone(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[settings]\nmemory_limit = \"512M\"\n")

	got := getOK(t, s, "8.5", "memory_limit")

	want := Setting{
		Directive: "memory_limit", Version: "8.5", Value: "128M", Layer: SettingFromGlobal, Known: true,
		File: h.GlobalLayerPath(), Notices: []Notice{},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GetSetting(8.5, memory_limit) before any php.ini (-want +got):\n%s", diff)
	}
}

func TestGetSetting_ADirectiveALayerSetsAndPHPDoesNotKnowGivesTheLayersValue(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setOK(t, s, directive("", "nosuch.directive", "yes please"))

	got := getOK(t, s, "8.5", "nosuch.directive")

	want := Setting{
		Directive: "nosuch.directive", Version: "8.5", Value: "yes please", Layer: SettingFromGlobal, Known: false,
		File: h.GlobalLayerPath(), Notices: []Notice{},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("GetSetting(8.5, nosuch.directive) (-want +got):\n%s", diff)
	}
}

func TestGetSetting_ReportsWhatItCannotRead(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	tests := []struct {
		name      string
		version   string
		directive string
		want      error
	}{
		{name: "no_active_version", directive: "memory_limit", want: &NoActiveVersionError{}},
		{name: "a_version_that_is_not_installed", version: "8.3", directive: "memory_limit", want: &NotInstalledError{Version: "8.3"}},
		{name: "a_name_with_a_space", version: "8.5", directive: "memory limit", want: &NameError{Name: "memory limit"}},
		{
			name: "a_directive_nobody_knows", version: "8.5", directive: "nosuch.directive",
			want: &UnknownDirectiveError{Directive: "nosuch.directive", Version: "8.5"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			_, err := s.GetSetting(t.Context(), tc.version, tc.directive)
			if diff := cmp.Diff(tc.want, err, cmp.Comparer(func(a, b error) bool { return a.Error() == b.Error() })); diff != "" {
				t.Errorf("GetSetting(%q, %q) error (-want +got):\n%s", tc.version, tc.directive, diff)
			}
		})
	}

	if entries, err := os.ReadDir(h.ConfigDir()); err == nil && len(entries) > 0 {
		t.Errorf("config folder after reads = %v, want GetSetting to write nothing", entries)
	}
}

func TestGetSetting_APHPThatDoesNotRunIsAPHPError(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	breakPHP(t, h, "8.5")

	_, err := s.GetSetting(t.Context(), "8.5", "memory_limit")

	if failed, ok := errors.AsType[*PHPError](err); !ok || failed.Version != "8.5" || failed.Unwrap() == nil {
		t.Errorf("GetSetting(8.5, memory_limit) with a PHP that does not run error = %v, want a *PHPError for 8.5 with its cause", err)
	}
}

func TestGetSetting_ABrokenLayerIsALayerError(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "8.5", "this is not = = toml")

	_, err := s.GetSetting(t.Context(), "8.5", "memory_limit")

	if _, ok := errors.AsType[*LayerError](err); !ok {
		t.Errorf("GetSetting(8.5, memory_limit) with a broken layer error = %v, want a *LayerError", err)
	}

	writeLayerFile(t, h, "8.5", "")
	writeLayerFile(t, h, "", "this is not = = toml")

	if _, err := s.GetSetting(t.Context(), "8.5", "memory_limit"); !errors.Is(err, ErrSyntax) {
		t.Errorf("GetSetting(8.5, memory_limit) with a broken global layer error = %v, want one that matches ErrSyntax", err)
	}
}

func TestSetting_MarshalsToTheDocumentOfIniGet(t *testing.T) {
	t.Parallel()

	got, err := json.Marshal(Setting{Directive: "memory_limit", Version: "8.5", Value: "-1", Layer: SettingFromGlobal, Known: true, Notices: []Notice{}})

	want := `{"directive":"memory_limit","version":"8.5","value":"-1","layer":"global","known":true,"notices":[]}`
	if err != nil || string(got) != want {
		t.Errorf("json.Marshal(Setting) = %s, %v, want %s", got, err, want)
	}
}
