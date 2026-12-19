package phpini

import (
	"errors"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// realOPcacheService returns the Service of newTestService, with OPcache built
// into 8.5, as the real 8.5 build has it, and a DLL in 8.4. The fake of 8.5
// leaves out a module that it never lists in place of Zend OPcache, so it
// lists Zend OPcache again.
func realOPcacheService(t *testing.T) (home.Home, *Service) {
	t.Helper()

	h, s := newTestService(t)
	phpexectest.LeaveOut(t, versionFolder(t, h, "8.5"), "no such module")

	return h, s
}

func TestSetExtensions_WhatAVersionBuildsInIsAlreadyActive(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		req  ExtensionRequest
	}{
		{name: "in_the_version_that_builds_it_in", req: ExtensionRequest{Version: "8.5", Names: []string{"opcache"}, State: ExtensionOn}},
		{name: "in_every_version_with_no_dll", req: ExtensionRequest{Names: []string{"json"}, State: ExtensionOn}},
		{name: "in_one_version_with_no_dll", req: ExtensionRequest{Version: "8.4", Names: []string{"json"}, State: ExtensionOn}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := realOPcacheService(t)

			got, err := s.SetExtensions(t.Context(), tc.req)
			if err != nil {
				t.Fatalf("SetExtensions(%+v) error = %v", tc.req, err)
			}

			if len(got.Changed) != 0 || !cmp.Equal(got.Unchanged, tc.req.Names) {
				t.Errorf("SetExtensions(%+v) changed %+v and left %v, want nothing changed and %v left", tc.req, got.Changed, got.Unchanged, tc.req.Names)
			}

			for _, minor := range []string{"8.4", "8.5"} {
				if layer := versionLayer(t, h, minor); len(layer.Extensions) != 0 {
					t.Errorf("layer of %s = %v, want no extension", minor, layer.Extensions)
				}
			}
		})
	}
}

func TestSetExtensions_TurningOffWhatEveryVersionReachedBuildsInIsAnError(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		req  ExtensionRequest
		want *BuiltInError
	}{
		{
			name: "in_the_version_that_builds_it_in",
			req:  ExtensionRequest{Version: "8.5", Names: []string{"gd", "opcache"}, State: ExtensionOff},
			want: &BuiltInError{Versions: []string{"8.5"}, Extension: "opcache"},
		},
		{
			name: "in_every_version",
			req:  ExtensionRequest{Names: []string{"json"}, State: ExtensionOff},
			want: &BuiltInError{Versions: []string{"8.4", "8.5"}, Extension: "json"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h, s := realOPcacheService(t)
			before := snapshot(t, h.Root())

			_, err := s.SetExtensions(t.Context(), tc.req)

			got, ok := errors.AsType[*BuiltInError](err)
			if !ok || !cmp.Equal(got, tc.want) {
				t.Errorf("SetExtensions(%+v) error = %v, want %+v", tc.req, err, tc.want)
			}

			assertNothingWritten(t, h, before)
		})
	}
}

func TestSetExtensions_TurningOffInTheGlobalLayerWhatSomeVersionsBuildInWarnsForThem(t *testing.T) {
	t.Parallel()

	h, s := realOPcacheService(t)

	got, err := s.SetExtensions(t.Context(), ExtensionRequest{Names: []string{"opcache"}, State: ExtensionOff})
	if err != nil {
		t.Fatalf("SetExtensions(opcache off) error = %v", err)
	}

	if want := []Notice{{Code: NoticeBuiltIn, Name: "opcache", Version: "8.5"}}; !cmp.Equal(got.Notices, want) {
		t.Errorf("notices = %+v, want %+v", got.Notices, want)
	}

	if text := string(readFile(t, h.GlobalLayerPath())); !strings.Contains(text, "opcache = false") {
		t.Errorf("global layer = %q, want opcache = false", text)
	}
}

func TestSetExtensions_AVersionThatBuildsInWhatTheGlobalLayerTurnsOnDoesNotSkipIt(t *testing.T) {
	t.Parallel()

	h, s := realOPcacheService(t)

	got, err := s.SetExtensions(t.Context(), ExtensionRequest{Names: []string{"opcache"}, State: ExtensionOn})
	if err != nil {
		t.Fatalf("SetExtensions(opcache on) error = %v", err)
	}

	for _, version := range got.Versions {
		if len(version.Skipped) != 0 {
			t.Errorf("PHP %s skipped %v, want nothing skipped", version.Version, version.Skipped)
		}
	}

	if text := string(readFile(t, iniPath(t, h, "8.4"))); !strings.Contains(text, "\nzend_extension=php_opcache.dll\n") {
		t.Errorf("php.ini of 8.4 = %q, want zend_extension=php_opcache.dll", text)
	}

	if text := string(readFile(t, iniPath(t, h, "8.5"))); strings.Contains(text, "opcache") {
		t.Errorf("php.ini of 8.5 = %q, want no opcache", text)
	}
}

func TestGenerate_ABuildThatBuildsInWhatTheGlobalLayerTurnsOnDoesNotSkipIt(t *testing.T) {
	t.Parallel()

	h, s := newTestService(t)
	dir := stageBuild(t, h, "8.6", nil)
	putLayer(t, h.GlobalLayerPath(), "[extensions]\nopcache = true\n")

	got, err := s.Generate(t.Context(), "8.6", dir)
	if err != nil {
		t.Fatalf("Generate(8.6, %s) error = %v", dir, err)
	}

	if len(got.Skipped) != 0 {
		t.Errorf("Generate(8.6) skipped %v, want nothing skipped", got.Skipped)
	}
}

func TestSetExtensions_AnUnchangedRunRunsNoPHPForWhatItBuildsIn(t *testing.T) {
	t.Parallel()

	h, s := realOPcacheService(t)
	putLayer(t, h.GlobalLayerPath(), "[extensions]\ngd = true\n")

	runs := phpexectest.WatchRuns(t, versionFolder(t, h, "8.5"))

	if _, err := s.SetExtensions(t.Context(), ExtensionRequest{Version: "8.5", Names: []string{"gd"}, State: ExtensionOn}); err != nil {
		t.Fatalf("SetExtensions(gd on in 8.5) error = %v", err)
	}

	for _, run := range runs() {
		if strings.HasSuffix(run, "-m") {
			t.Errorf("PHP ran %q, want no run for what it builds in", run)
		}
	}
}
