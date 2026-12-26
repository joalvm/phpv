package phpini

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/go-cmp/cmp"
)

func TestSetExtensions_EachVersionSaysHowLongPHPTookToStartWithItsPHPIni(t *testing.T) {
	t.Parallel()

	_, s := newTestService(t)

	got := setExtensionsOK(t, s.WithClock(steppingClock()), extensionRequest(ExtensionOn, "", "gd"))

	took := map[string]time.Duration{}
	for _, version := range got.Versions {
		took[version.Version] = version.Took
	}

	want := map[string]time.Duration{"8.4": 100 * time.Millisecond, "8.5": 100 * time.Millisecond}
	if diff := cmp.Diff(want, took); diff != "" {
		t.Errorf("time of each php.ini after SetExtensions(enable gd) (-want +got):\n%s", diff)
	}
}

func TestSetDirective_SaysTheValueTheLayerHadOrNone(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		layer   string
		value   string
		wantOld *string
	}{
		{name: "over_a_value", layer: "[settings]\nmemory_limit = \"512M\"\n", value: "1G", wantOld: new("512M")},
		{name: "over_an_empty_value", layer: "[settings]\nmemory_limit = \"\"\n", value: "1G", wantOld: new("")},
		{name: "over_none", layer: "[settings]\npost_max_size = \"8M\"\n", value: "1G", wantOld: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := newTestService(t)
			writeLayerFile(t, h, "", tc.layer)

			got := setOK(t, s, directive("", "memory_limit", tc.value))

			if diff := cmp.Diff([]ChangedName{changedFrom("memory_limit", tc.wantOld, new(tc.value))}, got.Changed); diff != "" {
				t.Errorf("SetDirective(memory_limit) changed (-want +got):\n%s", diff)
			}
		})
	}
}

func TestWriting_TheDocumentHoldsNeitherTheOldValueNorTheTime(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	writeLayerFile(t, h, "8.5", "[settings]\nmemory_limit = \"512M\"\n")

	got := setOK(t, s.WithClock(steppingClock()), directive("8.5", "memory_limit", "1G"))

	document, err := json.Marshal(got)
	if err != nil {
		t.Fatalf("Marshal(Writing) error = %v", err)
	}

	want := `{"layer":"8.5","changed":[{"kind":"setting","name":"memory_limit","value":"1G"}],` +
		`"unchanged":[],"versions":[{"version":"8.5","written":true,"skipped":[],"backup":null,"error":null}],"notices":[]}`
	if string(document) != want {
		t.Errorf("document of SetDirective(8.5 memory_limit) = %s, want %s", document, want)
	}
}

func TestImport_SaysHowLongPHPTookToStartWithTheNewPHPIniAndTheValueTheLayerHad(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	setOK(t, s, directive("8.5", "memory_limit", "512M"))

	handEdit(t, h, "8.5", appendLines("memory_limit = 256M\nerror_log = x.log\n"))

	got, err := s.WithClock(steppingClock()).Import(t.Context(), ImportRequest{Version: "8.5"})
	if err != nil {
		t.Fatalf("Import(8.5) error = %v", err)
	}

	if len(got.Versions) != 1 || got.Versions[0].Took != 100*time.Millisecond {
		t.Fatalf("Import(8.5) versions = %+v, want one that took 100 ms", got.Versions)
	}

	want := []ChangedName{
		changedFrom("error_log", nil, new("x.log")),
		changedFrom("memory_limit", new("512M"), new("256M")),
	}
	if diff := cmp.Diff(want, got.Versions[0].Imported); diff != "" {
		t.Errorf("Import(8.5) imported (-want +got):\n%s", diff)
	}
}
