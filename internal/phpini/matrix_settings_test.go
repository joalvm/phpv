package phpini

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// matrixOfSettings runs SettingMatrix, and stops the test when it fails.
func matrixOfSettings(t *testing.T, s *Service, req SettingMatrixRequest) SettingMatrix {
	t.Helper()

	got, err := s.SettingMatrix(t.Context(), req)
	if err != nil {
		t.Fatalf("SettingMatrix(%+v) error = %v", req, err)
	}

	return got
}

// directives returns the name of each row of matrix, in order.
func directives(matrix SettingMatrix) []string {
	names := make([]string, 0, len(matrix.Settings))

	for _, row := range matrix.Settings {
		names = append(names, row.Directive)
	}

	return names
}

// settingRowOf returns the row of the matrix named name, and stops the test
// when there is none.
func settingRowOf(t *testing.T, matrix SettingMatrix, name string) SettingRow {
	t.Helper()

	for _, row := range matrix.Settings {
		if row.Directive == name {
			return row
		}
	}

	t.Fatalf("the matrix has no row %q, it has %v", name, directives(matrix))

	return SettingRow{}
}

// breakPHP makes the php.exe of minor start and fail, as a PHP does when a
// DLL that it needs is missing. It does not make the file a text that
// Windows cannot start: starting such files at once in several tests
// makes kernel32 fail on Windows Server 2025.
func breakPHP(t *testing.T, h home.Home, minor string) {
	t.Helper()

	phpexectest.Refuse(t, versionFolder(t, h, minor), 1, "PHP Warning:  PHP Startup: Unable to load dynamic library 'php_gone.dll'")
}

// layeredSettings sets memory_limit in the global layer, post_max_size in
// the layer of 8.5, and nosuch.directive, which no PHP knows, in the
// global layer.
func layeredSettings(t *testing.T, s *Service) {
	t.Helper()

	setOK(t, s, directive("", "memory_limit", "512M"))
	setOK(t, s, directive("8.5", "post_max_size", "30M"))
	setOK(t, s, directive("", "nosuch.directive", "1"))
}

func TestSettingMatrix_HasARowForEachLayerDirectiveAndEachOneAPHPKnows(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	layeredSettings(t, s)
	activate(t, h, "8.5")

	got := matrixOfSettings(t, s, SettingMatrixRequest{})

	if want := []string{"8.4", "8.5"}; !slices.Equal(got.Versions, want) || got.EffectiveVersion == nil || *got.EffectiveVersion != "8.5" {
		t.Errorf("SettingMatrix(all) versions = %v and effective version %v, want %v and 8.5", got.Versions, got.EffectiveVersion, want)
	}

	if names := directives(got); !slices.IsSorted(names) || len(names) < 20 {
		t.Errorf("SettingMatrix(all) rows = %v, want the directives that PHP knows and the ones of the layers, sorted by name", names)
	}

	tests := []struct {
		name string
		want SettingRow
	}{
		{
			name: "memory_limit",
			want: SettingRow{Directive: "memory_limit", Global: new("512M"), Layers: map[string]*string{"8.4": nil, "8.5": nil}, Effective: new("512M"), Known: true, Order: 0},
		},
		{
			name: "post_max_size",
			want: SettingRow{Directive: "post_max_size", Layers: map[string]*string{"8.4": nil, "8.5": new("30M")}, Effective: new("30M"), Known: true, Order: 2},
		},
		{
			name: "nosuch.directive",
			want: SettingRow{Directive: "nosuch.directive", Global: new("1"), Layers: map[string]*string{"8.4": nil, "8.5": nil}, Order: 1},
		},
		{
			name: "upload_max_filesize",
			want: SettingRow{Directive: "upload_max_filesize", Layers: map[string]*string{"8.4": nil, "8.5": nil}, Effective: new("2M"), Known: true, Order: 3},
		},
	}

	for _, tc := range tests {
		if diff := cmp.Diff(tc.want, settingRowOf(t, got, tc.name)); diff != "" {
			t.Errorf("SettingMatrix(all) row %s (-want +got):\n%s", tc.name, diff)
		}
	}
}

func TestSettingMatrix_ChangedKeepsTheDirectivesOfTheLayersAlone(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)
	layeredSettings(t, s)

	got := matrixOfSettings(t, s, SettingMatrixRequest{Changed: true})

	if want := []string{"memory_limit", "nosuch.directive", "post_max_size"}; !slices.Equal(directives(got), want) {
		t.Errorf("SettingMatrix(changed) rows = %v, want %v", directives(got), want)
	}
}

func TestSettingMatrix_TextKeepsTheNamesThatHoldItInAnyCase(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)
	layeredSettings(t, s)

	tests := []struct {
		text string
		req  SettingMatrixRequest
		want []string
	}{
		{text: "MEMORY", want: []string{"memory_limit"}},
		{text: "Opcache.EN", want: []string{"opcache.enable", "opcache.enable_cli"}},
		{text: "SUCH", want: []string{"nosuch.directive"}},
		{text: "max", req: SettingMatrixRequest{Changed: true}, want: []string{"post_max_size"}},
		{text: "no such directive", want: []string{}},
	}

	for _, tc := range tests {
		tc.req.Text = tc.text

		if got := directives(matrixOfSettings(t, s, tc.req)); !slices.Equal(got, tc.want) {
			t.Errorf("SettingMatrix(%+v) rows = %v, want %v", tc.req, got, tc.want)
		}
	}
}

func TestSettingMatrix_ADirectiveOneVersionKnowsHasARowAndAnEffectiveValueWhereItIsKnown(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	gdInEightFour(t, s)

	for minor, want := range map[string]*string{"8.4": new("1"), "8.5": nil} {
		activate(t, h, minor)

		row := settingRowOf(t, matrixOfSettings(t, s, SettingMatrixRequest{}), "gd.jpeg_ignore_warning")
		if diff := cmp.Diff(want, row.Effective); diff != "" {
			t.Errorf("effective value of gd.jpeg_ignore_warning with %s active (-want +got):\n%s", minor, diff)
		}

		if row.Global != nil || row.Layers["8.4"] != nil || row.Layers["8.5"] != nil {
			t.Errorf("gd.jpeg_ignore_warning row = %+v, want no layer to set it", row)
		}

		if !row.Known {
			t.Errorf("gd.jpeg_ignore_warning row of %s active has Known = false, want true: the PHP of 8.4 knows it", minor)
		}
	}

	if names := directives(matrixOfSettings(t, s, SettingMatrixRequest{Changed: true})); slices.Contains(names, "gd.jpeg_ignore_warning") {
		t.Errorf("SettingMatrix(changed) rows = %v, want no directive that no layer sets", names)
	}
}

func TestSettingMatrix_PHPKeepsTheGlobalLayerAndThatVersionAlongWithItsEffectiveValue(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	layeredSettings(t, s)
	activate(t, h, "8.5")

	got := matrixOfSettings(t, s, SettingMatrixRequest{Version: "8.4", Changed: true})

	want := SettingMatrix{
		Versions:         []string{"8.4"},
		EffectiveVersion: new("8.4"),
		Settings: []SettingRow{
			{Directive: "memory_limit", Global: new("512M"), Layers: map[string]*string{"8.4": nil}, Effective: new("512M"), Known: true, Order: 0},
			{Directive: "nosuch.directive", Global: new("1"), Layers: map[string]*string{"8.4": nil}, Order: 1},
		},
		Notices: []Notice{},
	}

	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SettingMatrix(8.4, changed) with 8.5 active (-want +got):\n%s", diff)
	}
}

func TestSettingMatrix_WithNoActiveVersionNoEffectiveValueExists(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)
	layeredSettings(t, s)

	got := matrixOfSettings(t, s, SettingMatrixRequest{})

	if got.EffectiveVersion != nil {
		t.Errorf("SettingMatrix(all) effective version = %v, want none with no active version", *got.EffectiveVersion)
	}

	for _, row := range got.Settings {
		if row.Effective != nil {
			t.Errorf("SettingMatrix(all) row %s has the effective value %q, want none", row.Directive, *row.Effective)
		}
	}

	if len(got.Settings) < 20 {
		t.Errorf("SettingMatrix(all) rows = %v, want the directives that PHP knows all the same", directives(got))
	}
}

func TestSettingMatrix_WithNoVersionInstalledHasTheDirectivesOfTheGlobalLayer(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait})
	s := New(h).WithClock(frozenClock())

	empty := matrixOfSettings(t, s, SettingMatrixRequest{})
	if want := (SettingMatrix{Versions: []string{}, Settings: []SettingRow{}, Notices: []Notice{}}); !cmp.Equal(want, empty) {
		t.Errorf("SettingMatrix(all) with no layer and no version = %+v, want %+v", empty, want)
	}

	setOK(t, s, directive("", "nosuch.directive", "1"))

	want := SettingMatrix{
		Versions: []string{},
		Settings: []SettingRow{
			{Directive: "memory_limit", Global: new("-1"), Layers: map[string]*string{}, Order: 0},
			{Directive: "nosuch.directive", Global: new("1"), Layers: map[string]*string{}, Order: 1},
		},
		Notices: []Notice{},
	}

	if diff := cmp.Diff(want, matrixOfSettings(t, s, SettingMatrixRequest{})); diff != "" {
		t.Errorf("SettingMatrix(all) with the first global layer and no version (-want +got):\n%s", diff)
	}
}

func TestSettingMatrix_AValueWithLettersBeyondASCIIReachesTheRow(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)
	setOK(t, s, directive("", "error_log", `C:\Users\José\php.log`))

	row := settingRowOf(t, matrixOfSettings(t, s, SettingMatrixRequest{Changed: true}), "error_log")
	if row.Global == nil || *row.Global != `C:\Users\José\php.log` {
		t.Errorf("SettingMatrix(changed) row error_log = %+v, want the value as typed", row)
	}
}

func TestSettingMatrix_APHPThatDoesNotRunIsAPHPError(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	breakPHP(t, h, "8.4")

	for _, req := range []SettingMatrixRequest{{}, {Changed: true}, {Version: "8.4"}} {
		_, err := s.SettingMatrix(t.Context(), req)

		if failed, ok := errors.AsType[*PHPError](err); !ok || failed.Version != "8.4" {
			t.Errorf("SettingMatrix(%+v) with a PHP of 8.4 that does not run error = %v, want a *PHPError for 8.4", req, err)
		}
	}

	if _, err := s.SettingMatrix(t.Context(), SettingMatrixRequest{Version: "8.5"}); err != nil {
		t.Errorf("SettingMatrix(8.5) error = %v, want the PHP of 8.4 left alone", err)
	}
}

func TestSettingMatrix_ReportsAVersionThatIsNotInstalledOrNotAVersionOrABrokenLayer(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	_, err := s.SettingMatrix(t.Context(), SettingMatrixRequest{Version: "8.3"})
	if _, ok := errors.AsType[*NotInstalledError](err); !ok {
		t.Errorf("SettingMatrix(8.3) error = %v, want a *NotInstalledError", err)
	}

	if _, err := s.SettingMatrix(t.Context(), SettingMatrixRequest{Version: "8"}); err == nil {
		t.Error("SettingMatrix(8) error = nil, want the error of a version that is not a minor version")
	}

	writeLayerFile(t, h, "8.5", "[settings]\nmemory_limit = []\n")

	if _, err := s.SettingMatrix(t.Context(), SettingMatrixRequest{}); !errors.As(err, new(*LayerError)) {
		t.Errorf("SettingMatrix(all) with a broken layer error = %v, want a *LayerError", err)
	}

	writeLayerFile(t, h, "8.5", "")
	writeLayerFile(t, h, "", "[settings]\nmemory_limit = []\n")

	if _, err := s.SettingMatrix(t.Context(), SettingMatrixRequest{}); !errors.As(err, new(*LayerError)) {
		t.Errorf("SettingMatrix(all) with a broken global layer error = %v, want a *LayerError", err)
	}
}

func TestSettingMatrix_MarshalsToTheDocumentOfIniList(t *testing.T) {
	t.Parallel()

	got := SettingMatrix{
		Versions:         []string{"8.4", "8.5"},
		EffectiveVersion: new("8.5"),
		Settings: []SettingRow{
			{Directive: "memory_limit", Global: new("-1"), Layers: map[string]*string{"8.4": nil, "8.5": nil}, Effective: new("-1")},
		},
		Notices: []Notice{},
	}

	text, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}

	var document map[string]any

	if err := json.Unmarshal(text, &document); err != nil {
		t.Fatal(err)
	}

	want := map[string]any{
		"versions":          []any{"8.4", "8.5"},
		"effective_version": "8.5",
		"settings": []any{map[string]any{
			"directive": "memory_limit",
			"global":    "-1",
			"layers":    map[string]any{"8.4": nil, "8.5": nil},
			"effective": "-1",
		}},
		"notices": []any{},
	}

	if diff := cmp.Diff(want, document); diff != "" {
		t.Errorf("json.Marshal(SettingMatrix) (-want +got):\n%s", diff)
	}

	none, err := json.Marshal(SettingMatrix{Versions: []string{}, Settings: []SettingRow{}, Notices: []Notice{}})
	if err != nil || string(none) != `{"versions":[],"effective_version":null,"settings":[],"notices":[]}` {
		t.Errorf("json.Marshal(SettingMatrix with no version) = %s, %v, want effective_version null", none, err)
	}
}

// orderOf returns the Order of each directive of the rows named names.
func orderOf(t *testing.T, matrix SettingMatrix, names ...string) []int {
	t.Helper()

	places := make([]int, 0, len(names))
	for _, name := range names {
		places = append(places, settingRowOf(t, matrix, name).Order)
	}

	return places
}

func TestSettingMatrix_OrderIsThatOfTheFilesTheGlobalLayerFirstAndThenEachVersionOldestFirst(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[extensions]\ngd = true\n\n[settings]\nmemory_limit = \"-1\"\npost_max_size = \"64M\"\n")
	writeLayerFile(t, h, "8.5", "[settings]\nmax_execution_time = \"120\"\n")
	writeLayerFile(t, h, "8.4", "[settings]\nupload_max_filesize = \"64M\"\nmemory_limit = \"512M\"\n")

	got := matrixOfSettings(t, s, SettingMatrixRequest{})

	names := []string{"memory_limit", "post_max_size", "upload_max_filesize", "max_execution_time"}
	if places, want := orderOf(t, got, names...), []int{0, 1, 2, 3}; !slices.Equal(places, want) {
		t.Errorf("SettingMatrix(all) Order of %v = %v, want %v: the global layer first, then 8.4, then 8.5, and a directive in two layers where its first file puts it", names, places, want)
	}

	if names := directives(got); !slices.IsSorted(names) {
		t.Errorf("SettingMatrix(all) rows = %v, want them sorted by name still, which phpv ini list prints", names)
	}
}

func TestSettingMatrix_ADirectiveThatNoLayerFileListsHasTheSharedPlaceAfterTheOthers(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "[settings]\nmemory_limit = \"-1\"\n")
	writeLayerFile(t, h, "8.4", "[settings]\npost_max_size = \"64M\"\n")

	got := matrixOfSettings(t, s, SettingMatrixRequest{})

	names := []string{"memory_limit", "post_max_size", "upload_max_filesize", "error_log"}
	if places, want := orderOf(t, got, names...), []int{0, 1, 2, 2}; !slices.Equal(places, want) {
		t.Errorf("SettingMatrix(all) Order of %v = %v, want %v: the directives that PHP knows come after the ones the files list, all in one place", names, places, want)
	}
}

func TestSettingMatrix_AKeyTheLineReaderMissesStillHasItsRowAfterTheOthers(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "settings = { zeta = \"1\", alpha = \"2\" }\n")
	writeLayerFile(t, h, "8.5", "[settings]\nmemory_limit = \"512M\"\n")

	got := matrixOfSettings(t, s, SettingMatrixRequest{Changed: true})

	if want := []string{"alpha", "memory_limit", "zeta"}; !slices.Equal(directives(got), want) {
		t.Fatalf("SettingMatrix(changed) rows = %v, want %v: no row is lost", directives(got), want)
	}

	if places, want := orderOf(t, got, "memory_limit", "alpha", "zeta"), []int{0, 1, 1}; !slices.Equal(places, want) {
		t.Errorf("SettingMatrix(changed) Order of memory_limit, alpha and zeta = %v, want %v: the keys of the inline table come after the ones the reader lists, by name", places, want)
	}
}

func TestSettingMatrix_OrderReadsPastTheByteOrderMarkTheLineEndingsAndAnyHeaderOfAnotherTable(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "\ufeff[settings]\n\"date.timezone\" = \"America/Lima\"\n\n[extensions]\nmemory_limit = true\n")
	writeLayerFile(t, h, "8.5", "[extensions]\r\nxdebug = false\r\n\r\n[settings]\r\nmemory_limit = \"512M\"\r\n")

	got := matrixOfSettings(t, s, SettingMatrixRequest{Changed: true})

	if places, want := orderOf(t, got, "date.timezone", "memory_limit"), []int{0, 1}; !slices.Equal(places, want) {
		t.Errorf("SettingMatrix(changed) Order of date.timezone and memory_limit = %v, want %v: a key of the table of extensions is no directive", places, want)
	}
}
