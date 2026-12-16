package phpini

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/home"
)

func TestEnsureGlobalLayer_WritesTheFirstGlobalLayerOnce(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait, BusyWait: testBusyWait})
	s := New(h).WithClock(frozenClock())

	if wrote, err := s.EnsureGlobalLayer(); err != nil || !wrote {
		t.Fatalf("EnsureGlobalLayer() = %v, %v, want true, nil", wrote, err)
	}

	got, err := ReadLayer(h.GlobalLayerPath())
	if err != nil {
		t.Fatalf("ReadLayer of the first global layer error = %v", err)
	}

	want := Layer{
		Extensions: map[string]bool{
			"curl": true, "fileinfo": true, "intl": true, "mbstring": true, "openssl": true, "sodium": true, "zip": true,
		},
		Settings: map[string]string{"memory_limit": "-1"},
	}
	if diff := cmp.Diff(want, got); diff != "" {
		t.Errorf("first global layer (-want +got):\n%s", diff)
	}

	first := string(readFile(t, h.GlobalLayerPath()))

	if wrote, err := s.EnsureGlobalLayer(); err != nil || wrote {
		t.Errorf("EnsureGlobalLayer() again = %v, %v, want false, nil", wrote, err)
	}

	if again := string(readFile(t, h.GlobalLayerPath())); again != first {
		t.Errorf("global layer after a second EnsureGlobalLayer = %q, want %q", again, first)
	}
}

func TestEnsureGlobalLayer_LeavesAnExistingLayerUntouched(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
	}{
		{name: "written_by_its_user", text: "[extensions]\ngd = true\n"},
		{name: "empty", text: ""},
		{name: "not_toml", text: "[settings\n"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			h := home.New(t.TempDir(), home.Options{LockWait: testLockWait, BusyWait: testBusyWait})
			putLayer(t, h.GlobalLayerPath(), tc.text)

			if wrote, err := New(h).EnsureGlobalLayer(); err != nil || wrote {
				t.Errorf("EnsureGlobalLayer() = %v, %v, want false, nil", wrote, err)
			}

			if got := string(readFile(t, h.GlobalLayerPath())); got != tc.text {
				t.Errorf("global layer = %q, want it untouched: %q", got, tc.text)
			}
		})
	}
}

func TestEnsureGlobalLayer_FailsWhenConfigIsAFile(t *testing.T) {
	t.Parallel()

	h := home.New(t.TempDir(), home.Options{LockWait: testLockWait, BusyWait: testBusyWait})
	writeFile(t, h.ConfigDir(), []byte("not a folder"))

	if wrote, err := New(h).EnsureGlobalLayer(); err == nil || wrote {
		t.Errorf("EnsureGlobalLayer() with config a file = %v, %v, want false and an error", wrote, err)
	}

	if got := string(readFile(t, h.ConfigDir())); got != "not a folder" {
		t.Errorf("config = %q, want it untouched", got)
	}
}
