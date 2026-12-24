package app_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// runnable makes the php.exe of each of minors in the machine the fake PHP,
// which runs, where the php.exe of newMachine is a file that no system
// starts. phpv list counts what a PHP loads, so it needs one that starts.
func (m machine) runnable(t *testing.T, minors ...string) {
	t.Helper()

	for _, minor := range minors {
		exe := filepath.Join(m.version(minor), "php.exe")
		if err := os.Remove(exe); err != nil {
			t.Fatalf("remove the php.exe of %s: %v", minor, err)
		}

		if err := os.Link(phpexectest.Build(t), exe); err != nil {
			t.Fatalf("link the fake PHP as the php.exe of %s: %v", minor, err)
		}
	}
}

func TestList_PrintsTheInstalledVersionsAndMarksTheActiveOne(t *testing.T) {
	t.Parallel()

	none := newMachine(t, nil)
	one := newMachine(t, map[string]string{"8.5": "8.5.13"})
	one.runnable(t, "8.5")
	one.activate(t, "8.5")

	two := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.13"})
	two.runnable(t, "8.4", "8.5")
	two.activate(t, "8.4")

	list := []string{"list"}

	for _, tc := range []struct {
		name string
		got  run
	}{
		{"none_english", none.run(list...)},
		{"none_spanish", none.in("es").run(list...)},
		{"one_english", one.run(list...)},
		{"two_spanish", two.in("es").run(list...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertPrintedGolden(t, tc.got)
		})
	}

	assertJSON(t, none, list, 0, map[string]any{"versions": []any{}})
	assertJSON(t, two, list, 0, map[string]any{"versions": []any{
		map[string]any{"minor": "8.4", "patch": "8.4.16", "active": true, "damaged": false},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "active": false, "damaged": false},
	}})
}

func TestList_RemoteNamesTheUpdateOfAnOlderPatch(t *testing.T) {
	t.Parallel()

	server := phpbuildtest.NewServer(t,
		phpbuildtest.Build{Version: "8.4.16", Compiler: "vs17"},
		phpbuildtest.Build{Version: "8.5.13", Compiler: "vs17"},
	)
	server.SetSupport(t, map[string]string{"8.4": "security", "8.5": "stable"})

	m := newMachine(t, map[string]string{"8.4": "8.4.16", "8.5": "8.5.1"})
	m.downloadsURL = server.URL

	remote := []string{"list", "--remote"}

	for _, tc := range []struct {
		name string
		got  run
	}{
		{"english", m.run(remote...)},
		{"spanish", m.in("es").run(remote...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			assertPrintedGolden(t, tc.got)
		})
	}

	assertJSON(t, m, remote, 0, map[string]any{"versions": []any{
		map[string]any{"minor": "8.4", "patch": "8.4.16", "installed_patch": "8.4.16", "support": "security", "support_until": nil, "damaged": false},
		map[string]any{"minor": "8.5", "patch": "8.5.13", "installed_patch": "8.5.1", "support": "supported", "support_until": nil, "damaged": false},
	}})
}
