package project

import (
	"testing"
)

func TestChange_NamesTheCommandThatTakesThePHPToTheOneTheProjectIsMadeFor(t *testing.T) {
	t.Parallel()

	builds := map[string]build{
		"8.4": {patch: "8.4.9"},
		"8.5": {patch: "8.5.13"},
		"8.2": {patch: "8.2.1"},
	}

	// platform returns a project that asks for php and is made for version.
	platform := func(php, version string) string {
		return `{"name": "acme/app", "require": {"php": "` + php + `"}, "config": {"platform": {"php": "` + version + `"}}}`
	}

	tests := []struct {
		name     string
		manifest string
		want     Change
		found    bool
	}{
		{name: "installed", manifest: platform("^8.2", "8.4.1"), want: Change{Minor: "8.4", Installed: true}, found: true},
		{name: "not_installed", manifest: platform("^8.2", "8.3.10"), want: Change{Minor: "8.3"}, found: true},
		{name: "the_active_one", manifest: platform("^8.2", "8.5.1")},
		{name: "a_version_the_project_does_not_admit", manifest: platform("^8.2", "8.1.0")},
		{name: "an_installed_patch_the_project_does_not_meet", manifest: platform("^8.2.5", "8.2.9")},
		{name: "no_version_to_be_made_for", manifest: composerWith("acme/app", "^8.2")},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m := newMachine(t, "8.5", builds)

			report, err := m.service.Inspect(t.Context(), Request{Dir: projectIn(t, "app", tc.manifest, "")})
			if err != nil {
				t.Fatalf("Inspect() error = %v", err)
			}

			got, found, err := m.service.Change(report)
			if err != nil || found != tc.found || got != tc.want {
				t.Errorf("Change() = %+v, %t, %v, want %+v, %t, nil", got, found, err, tc.want, tc.found)
			}
		})
	}
}
