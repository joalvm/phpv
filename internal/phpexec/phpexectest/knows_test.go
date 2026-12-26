package phpexectest

import (
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpexec"
)

func TestKnows_MakesOneFakePHPKnowSettingsThatAnotherLacks(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	exe := placeFake(t, dir)

	Knows(t, dir, map[string]string{"max_memory_limit": "-1", "opcache.preferred_memory_model": ""})

	got, err := phpexec.New(exe).Settings(t.Context(), "")
	if err != nil {
		t.Fatalf("Settings() error = %v", err)
	}

	other, err := phpexec.New(placeFake(t, t.TempDir())).Settings(t.Context(), "")
	if err != nil {
		t.Fatalf("Settings() of another folder error = %v", err)
	}

	want := map[string]string{"max_memory_limit": "-1", "opcache.preferred_memory_model": ""}
	for name, value := range want {
		if diff := cmp.Diff(value, got[name]); diff != "" {
			t.Errorf("Settings()[%q] mismatch (-want +got):\n%s", name, diff)
		}

		if _, found := other[name]; found {
			t.Errorf("another fake PHP knows %q, want it to lack it", name)
		}
	}
}
