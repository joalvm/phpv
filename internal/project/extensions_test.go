package project

import (
	"errors"
	"reflect"
	"testing"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
	"github.com/joalvm/phpv/internal/phpini"
)

func TestInspect_SaysWhatEachExtensionThePHPIsAskedForIs(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"curl", "gd", "intl"}}})
	m.turnOn(t, "gd", "curl")

	off := phpini.ExtensionRequest{Version: "8.5", Names: []string{"curl"}, State: phpini.ExtensionOff}
	if _, err := m.ini.SetExtensions(t.Context(), off); err != nil {
		t.Fatalf("turn curl off in the layer of 8.5: %v", err)
	}

	dir := projectIn(t, "app", composerWith("acme/app", "^8.3", "redis", "gd", "intl", "curl", "ctype"),
		`{"packages": [{"name": "acme/pdf", "require": {"ext-gd": "*"}}]}`)

	report, err := m.service.Inspect(t.Context(), Request{Dir: dir})
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}

	want := []Extension{
		{Name: "ctype", State: BuiltIn, RequiredBy: []string{"composer.json"}},
		{Name: "curl", State: OffInVersion, RequiredBy: []string{"composer.json"}, Layer: phpini.ExtensionOff},
		{Name: "gd", State: Active, RequiredBy: []string{"composer.json", "acme/pdf"}, Layer: phpini.ExtensionOn},
		{Name: "intl", State: Pending, RequiredBy: []string{"composer.json"}, Layer: phpini.ExtensionInherit},
		{Name: "redis", State: Missing, RequiredBy: []string{"composer.json"}},
	}

	if !reflect.DeepEqual(report.Extensions, want) {
		t.Errorf("Inspect().Extensions = %+v, want %+v", report.Extensions, want)
	}
}

func TestInspect_ReadsTheSettingsAndTheBuildOfTheActivePHP(t *testing.T) {
	t.Parallel()

	builds := map[string]build{
		"8.4": {patch: "8.4.9", dlls: []string{"gd", "intl"}},
		"8.5": {patch: "8.5.13", dlls: []string{"gd"}},
	}
	dir := projectIn(t, "app", composerWith("acme/app", "^8.3", "gd", "intl"), "")

	tests := []struct {
		active string
		want   []Extension
	}{
		{
			active: "8.5",
			want: []Extension{
				{Name: "gd", State: Active, RequiredBy: []string{"composer.json"}, Layer: phpini.ExtensionOn},
				{Name: "intl", State: Missing, RequiredBy: []string{"composer.json"}},
			},
		},
		{
			active: "8.4",
			want: []Extension{
				{Name: "gd", State: Active, RequiredBy: []string{"composer.json"}, Layer: phpini.ExtensionOn},
				{Name: "intl", State: Pending, RequiredBy: []string{"composer.json"}, Layer: phpini.ExtensionInherit},
			},
		},
	}

	for _, tc := range tests {
		m := newMachine(t, tc.active, builds)
		m.turnOn(t, "gd")

		report, err := m.service.Inspect(t.Context(), Request{Dir: dir})
		if err != nil {
			t.Fatalf("Inspect() with %s active error = %v", tc.active, err)
		}

		if !reflect.DeepEqual(report.Extensions, tc.want) {
			t.Errorf("Inspect() with %s active has Extensions %+v, want %+v", tc.active, report.Extensions, tc.want)
		}
	}
}

func TestInspect_AProjectThatAsksForNoExtensionStartsNoPHP(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})
	dir := projectIn(t, "app", composerWith("acme/app", "^8.3"), "")

	version, err := m.home.VersionPath("8.5")
	if err != nil {
		t.Fatal(err)
	}

	runs := phpexectest.WatchRuns(t, version)

	report, err := m.service.Inspect(t.Context(), Request{Dir: dir})
	if err != nil {
		t.Fatalf("Inspect() error = %v", err)
	}

	if report.Extensions == nil || len(report.Extensions) != 0 {
		t.Errorf("Inspect().Extensions = %#v, want an empty list that is not nil", report.Extensions)
	}

	if got := runs(); len(got) != 0 {
		t.Errorf("Inspect() of a project with no extension ran PHP %v, want no run", got)
	}
}

func TestInspect_APHPThatDoesNotStartFails(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13", dlls: []string{"gd"}}})

	version, err := m.home.VersionPath("8.5")
	if err != nil {
		t.Fatal(err)
	}

	phpexectest.Refuse(t, version, 1, "The code execution cannot proceed")

	_, err = m.service.Inspect(t.Context(), Request{Dir: projectIn(t, "app", composerWith("acme/app", "^8.3", "gd"), "")})

	if phpErr, ok := errors.AsType[*phpini.PHPError](err); !ok || phpErr.Version != "8.5" {
		t.Errorf("Inspect() with a PHP that does not start error = %v, want a *phpini.PHPError of 8.5", err)
	}
}

func TestRowsOf_ListsWhatThePHPDoesNotBuildInInTheOrderOfTheTable(t *testing.T) {
	t.Parallel()

	got := rowsOf([]Extension{
		{Name: "redis", State: Missing},
		{Name: "zip", State: Pending},
		{Name: "ctype", State: BuiltIn},
		{Name: "curl", State: OffInVersion},
		{Name: "gd", State: Active},
		{Name: "bz2", State: Pending},
		{Name: "apcu", State: Missing},
	})

	var names []string
	for _, row := range got {
		names = append(names, row.Name)
	}

	if want := []string{"bz2", "zip", "gd", "curl", "apcu", "redis"}; !reflect.DeepEqual(names, want) {
		t.Errorf("rowsOf() = %v, want %v", names, want)
	}
}
