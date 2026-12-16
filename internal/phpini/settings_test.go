package phpini

import (
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
)

// directive asks to give name its value in the layer of version, or in the
// global layer when version is "".
func directive(version, name, value string) DirectiveRequest {
	return DirectiveRequest{Version: version, Directive: name, Value: value}
}

// setOK runs SetDirective, and stops the test when it fails.
func setOK(t *testing.T, s *Service, req DirectiveRequest) Writing {
	t.Helper()

	got, err := s.SetDirective(t.Context(), req)
	if err != nil {
		t.Fatalf("SetDirective(%+v) error = %v", req, err)
	}

	return got
}

// changedSetting is the entry of Writing.Changed of a directive that now
// has value, or that was unset when value is nil.
func changedSetting(name string, value *string) ChangedName {
	return ChangedName{Kind: KindSetting, Name: name, Value: value}
}

// changedFrom returns the change of the setting name from the value old, or
// from none when old is nil, to value.
func changedFrom(name string, old, value *string) ChangedName {
	return ChangedName{Kind: KindSetting, Name: name, Value: value, Old: old}
}

// layerSettings returns the settings of the layer of minor in h, or of the
// global layer when minor is "".
func layerSettings(t *testing.T, h home.Home, minor string) map[string]string {
	t.Helper()

	path := h.GlobalLayerPath()

	if minor != "" {
		var err error
		if path, err = h.LayerPath(minor); err != nil {
			t.Fatal(err)
		}
	}

	layer, err := ReadLayer(path)
	if err != nil {
		t.Fatalf("ReadLayer(%s) error = %v", path, err)
	}

	return layer.Settings
}

func TestSetDirective_WritesEachValueInTheLayerAsTyped(t *testing.T) {
	t.Parallel()

	values := map[string]string{
		"with_spaces":      "a value with spaces",
		"with_dollar":      "price $5 and ${home}",
		"before_a_quote":   `it\'s`,
		"trailing_slash":   `C:\logs\`,
		"unc_path":         `\\server\share\php.log`,
		"beyond_ascii":     "Ñandú café €",
		"a_number":         "-1",
		"an_expression":    "E_ALL & ~E_DEPRECATED",
		"a_keyword":        "On",
		"with_a_hash":      "a # not a comment",
		"with_a_semicolon": "a ; not a comment",
	}

	for name, value := range values {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)

			got := setOK(t, s, directive("", "error_log", value))

			want := Writing{
				Layer:     "global",
				Changed:   []ChangedName{changedSetting("error_log", &value)},
				Unchanged: []string{},
				Versions:  regenerated("8.4", "8.5"),
				Notices:   []Notice{},
			}
			if diff := cmp.Diff(want, got); diff != "" {
				t.Errorf("SetDirective(error_log %q) (-want +got):\n%s", value, diff)
			}

			if diff := cmp.Diff(map[string]string{"error_log": value}, layerSettings(t, h, "")); diff != "" {
				t.Errorf("global layer after SetDirective(error_log %q) (-want +got):\n%s", value, diff)
			}
		})
	}
}

func TestSetDirective_TheEmptyValueIsAValue(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	got := setOK(t, s, directive("", "error_log", ""))

	if diff := cmp.Diff([]ChangedName{changedSetting("error_log", new(""))}, got.Changed); diff != "" {
		t.Errorf("SetDirective(error_log \"\") changed (-want +got):\n%s", diff)
	}

	if diff := cmp.Diff(map[string]string{"error_log": ""}, layerSettings(t, h, "")); diff != "" {
		t.Errorf("global layer after SetDirective(error_log \"\") (-want +got):\n%s", diff)
	}

	if again := setOK(t, s, directive("", "error_log", "")); len(again.Changed) != 0 || !cmp.Equal(again.Unchanged, []string{"error_log"}) {
		t.Errorf("SetDirective(error_log \"\") again = %+v, want it unchanged", again)
	}
}

func TestSetDirective_RefusesWhatNoLayerCanHoldBeforeItWritesAnything(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		req  DirectiveRequest
		want error
	}{
		{name: "extension_dir", req: directive("", "extension_dir", `C:\php\ext`), want: &ReservedError{Directive: "extension_dir"}},
		{name: "extension_dir_with_a_bad_value", req: directive("", "extension_dir", `a"b`), want: &ReservedError{Directive: "extension_dir"}},
		{name: "extension", req: directive("", "extension", "gd"), want: &ExtensionDirectiveError{Directive: "extension"}},
		{name: "zend_extension_in_capitals", req: directive("8.5", "ZEND_EXTENSION", "xdebug"), want: &ExtensionDirectiveError{Directive: "ZEND_EXTENSION"}},
		{name: "extension_in_mixed_case", req: directive("", "Extension", "php_gd.dll"), want: &ExtensionDirectiveError{Directive: "Extension"}},
		{name: "a_double_quote", req: directive("", "error_log", `say "hi"`), want: &ValueError{Directive: "error_log", Err: ErrDoubleQuote}},
		{name: "a_line_feed", req: directive("", "error_log", "a\nb"), want: &ValueError{Directive: "error_log", Err: ErrLineBreak}},
		{name: "a_carriage_return", req: directive("", "error_log", "a\rb"), want: &ValueError{Directive: "error_log", Err: ErrLineBreak}},
		{name: "a_name_with_a_space", req: directive("", "error log", "x"), want: &NameError{Name: "error log"}},
		{name: "an_empty_name", req: directive("", "", "x"), want: &NameError{Name: ""}},
		{name: "a_version_that_is_not_installed", req: directive("8.3", "error_log", "x"), want: &NotInstalledError{Version: "8.3"}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			before := snapshot(t, h.Root())

			_, err := s.SetDirective(t.Context(), tc.req)
			if diff := cmp.Diff(tc.want, err, cmp.Comparer(func(a, b error) bool { return a.Error() == b.Error() })); diff != "" {
				t.Errorf("SetDirective(%+v) error (-want +got):\n%s", tc.req, diff)
			}

			assertNothingWritten(t, h, before)
		})
	}
}

func TestSetDirective_ALayerThatAlreadyHoldsTheValueIsLeftAlone(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setOK(t, s, directive("8.5", "memory_limit", "512M"))

	before := snapshot(t, h.Root())

	got := setOK(t, s, directive("8.5", "memory_limit", "512M"))

	want := Writing{
		Layer: "8.5", Changed: []ChangedName{}, Unchanged: []string{"memory_limit"}, Versions: []RegeneratedVersion{}, Notices: []Notice{},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SetDirective(memory_limit 512M) again (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)
}

func TestSetDirective_TheLayerOfAVersionRegeneratesThatVersionAlone(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	got := setOK(t, s, directive("8.4", "memory_limit", "1G"))

	if got.Layer != "8.4" || !cmp.Equal(got.Versions, regenerated("8.4")) {
		t.Errorf("SetDirective(8.4 memory_limit 1G) layer %q, versions %+v, want layer 8.4 and 8.4 alone", got.Layer, got.Versions)
	}

	if _, err := os.Stat(iniPath(t, h, "8.5")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the php.ini of 8.5 after a change to the layer of 8.4: %v, want none", err)
	}

	if diff := cmp.Diff(map[string]string{"memory_limit": "1G"}, layerSettings(t, h, "8.4")); diff != "" {
		t.Errorf("layer of 8.4 (-want +got):\n%s", diff)
	}

	if len(layerSettings(t, h, "")) != 0 {
		t.Errorf("global layer = %v, want it untouched", layerSettings(t, h, ""))
	}
}

func TestSetDirective_KeepsTheCommentsAndTheOrderOfTheLayer(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "", "# my settings\n[settings]\n# how much\nmemory_limit = \"256M\" # per script\npost_max_size = \"20M\"\n\n[extensions]\ngd = true\n")

	setOK(t, s, directive("", "memory_limit", "512M"))
	setOK(t, s, directive("", "upload_max_filesize", "20M"))

	want := "# my settings\n[settings]\n# how much\nmemory_limit = \"512M\" # per script\npost_max_size = \"20M\"\nupload_max_filesize = \"20M\"\n\n[extensions]\ngd = true\n"
	if got := string(readFile(t, h.GlobalLayerPath())); got != want {
		t.Errorf("global layer after two SetDirective calls = %q, want %q", got, want)
	}
}

func TestSetDirective_AskEachPHPAndNoticesADirectiveThatNoneKnows(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version string
		prepare func(*testing.T, *Service)
		want    []Notice
	}{
		{name: "one_version_knows_it_in_the_global_layer", prepare: gdInEightFour, want: []Notice{}},
		{name: "no_version_knows_it_in_the_layer_of_one", version: "8.5", prepare: gdInEightFour, want: []Notice{unknownDirective("8.5")}},
		{name: "the_version_knows_it", version: "8.4", prepare: gdInEightFour, want: []Notice{}},
		{name: "no_version_knows_it_in_the_global_layer", want: []Notice{unknownDirective("")}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			if tc.prepare != nil {
				tc.prepare(t, s)
			}

			got := setOK(t, s, directive(tc.version, "gd.jpeg_ignore_warning", "0"))
			if diff := cmp.Diff(tc.want, got.Notices); diff != "" {
				t.Errorf("SetDirective(%q gd.jpeg_ignore_warning 0) notices (-want +got):\n%s", tc.version, diff)
			}

			if len(got.Changed) != 1 || layerSettings(t, h, tc.version)["gd.jpeg_ignore_warning"] != "0" {
				t.Errorf("SetDirective(%q gd.jpeg_ignore_warning 0) = %+v, want it written all the same", tc.version, got)
			}
		})
	}
}

// gdInEightFour turns gd on in the layer of 8.4, so its php.ini loads it
// and its PHP knows the directives of gd, as 8.5 does not.
func gdInEightFour(t *testing.T, s *Service) {
	t.Helper()

	setExtensionsOK(t, s, extensionRequest(ExtensionOn, "8.4", "gd"))
}

// unknownDirective is the notice of a directive that no PHP knows, for the
// layer of version, or the global layer when it is "".
func unknownDirective(version string) Notice {
	return Notice{Code: NoticeDirectiveUnknown, Name: "gd.jpeg_ignore_warning", Version: version}
}

func TestSetDirective_AskNoPHPWhenNoVersionIsInstalledAndWritesTheFirstGlobalLayer(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait, BusyWait: testBusyWait})
	s := New(h).WithClock(frozenClock())

	got := setOK(t, s, directive("", "nosuch.directive", "1"))

	want := Writing{
		Layer:     "global",
		Changed:   []ChangedName{changedSetting("nosuch.directive", new("1"))},
		Unchanged: []string{},
		Versions:  []RegeneratedVersion{},
		Notices:   []Notice{},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("SetDirective(nosuch.directive 1) with no version installed (-want +got):\n%s", diff)
	}

	settings := layerSettings(t, h, "")
	if settings["nosuch.directive"] != "1" || settings["memory_limit"] != "-1" {
		t.Errorf("global layer = %v, want the first global layer and nosuch.directive", settings)
	}
}

func TestSetDirective_APHPThatDoesNotRunStopsItBeforeAnyWrite(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)

	breakPHP(t, h, "8.5")

	before := snapshot(t, h.Root())

	_, err := s.SetDirective(t.Context(), directive("", "memory_limit", "512M"))

	if failed, ok := errors.AsType[*PHPError](err); !ok || failed.Version != "8.5" {
		t.Errorf("SetDirective(memory_limit 512M) with a PHP of 8.5 that does not run error = %v, want a *PHPError for 8.5", err)
	}

	assertNothingWritten(t, h, before)
}

func TestSetDirective_AStartupWarningStopsItAndLeavesEveryFileAsItWas(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setOK(t, s, directive("", "memory_limit", "256M"))

	before := snapshot(t, h.Root())

	_, err := s.SetDirective(t.Context(), directive("", "phpv_test.startup_error", "broken"))

	if failed, ok := errors.AsType[*CheckError](err); !ok || !strings.Contains(strings.Join(failed.Err.Lines, "\n"), "PHP Startup: broken") {
		t.Errorf("SetDirective(phpv_test.startup_error broken) error = %v, want a *CheckError with the PHP Startup line", err)
	}

	assertNothingWritten(t, h, before)
}

func TestSetDirective_AHandEditedPHPIniStopsItUnlessForced(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setOK(t, s, directive("", "memory_limit", "256M"))

	want := editByHand(t, h, map[string]func([]byte) []byte{"8.4": func(text []byte) []byte { return append(text, "; mine\n"...) }})
	before := snapshot(t, h.Root())

	_, err := s.SetDirective(t.Context(), directive("", "memory_limit", "512M"))
	if diff := cmp.Diff(want, err, cmp.Comparer(func(a, b error) bool { return a.Error() == b.Error() })); diff != "" {
		t.Errorf("SetDirective(memory_limit 512M) after an edit by hand error (-want +got):\n%s", diff)
	}

	assertNothingWritten(t, h, before)

	req := directive("", "memory_limit", "512M")
	req.Force = true
	setOK(t, s, req)

	if text := readFile(t, iniPath(t, h, "8.4")); Edited(text) || strings.Contains(string(text), "; mine") {
		t.Errorf("php.ini of 8.4 after a forced change = %q, want phpv's own and the edit gone", text)
	}
}

func TestSetDirective_StopsWhileAnotherWriterHoldsTheLock(t *testing.T) {
	t.Parallel()

	h, _ := newTestService(t)

	holder, err := h.Lock(t.Context())
	if err != nil {
		t.Fatalf("Lock error = %v", err)
	}

	t.Cleanup(func() { _ = holder.Release() })

	s := New(home.New(h.Root(), home.Options{LockWait: 10 * time.Millisecond, BusyWait: testBusyWait})).WithClock(frozenClock())
	before := snapshot(t, h.Root())

	if _, err := s.SetDirective(t.Context(), directive("", "memory_limit", "512M")); !isLocked(err) {
		t.Errorf("SetDirective while another writer holds the lock error = %v, want a *home.LockedError", err)
	}

	assertNothingWritten(t, h, before)
}
