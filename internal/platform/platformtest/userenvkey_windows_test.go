package platformtest

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/sys/windows/registry"
)

func TestUserEnvKey_HoldsTheValuesAsTheUserEnvironmentDoes(t *testing.T) {
	t.Parallel()

	k := NewUserEnvKey(t)

	if value, ok := k.Value("Path"); ok || value != "" {
		t.Errorf("Value(Path) of a new key = %q, %v, want no value", value, ok)
	}

	k.Set("Path", `C:\Windows;%USERPROFILE%\bin`)
	k.SetBinary("Binary", []byte{1, 2, 3})

	if value, ok := k.Value("Path"); !ok || value != `C:\Windows;%USERPROFILE%\bin` {
		t.Errorf("Value(Path) = %q, %v, want the text, raw", value, ok)
	}

	want := map[string]string{
		"Path":   `type 2: C:\Windows;%USERPROFILE%\bin`,
		"Binary": "type 3: 010203",
	}
	if diff := cmp.Diff(want, k.Snapshot()); diff != "" {
		t.Errorf("Snapshot() (-want +got):\n%s", diff)
	}
}

func TestUserEnvKey_LivesBelowSoftwareAndLeavesWhenItsTestEnds(t *testing.T) {
	t.Parallel()

	var subkey string

	t.Run("owner", func(t *testing.T) {
		k := NewUserEnvKey(t)
		subkey = k.Subkey

		if len(subkey) <= len(`Software\phpv-test-`) || subkey[:len(`Software\`)] != `Software\` {
			t.Errorf("Subkey = %q, want a unique name below Software", subkey)
		}

		if key, err := registry.OpenKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE); err != nil {
			t.Errorf(`open HKEY_CURRENT_USER\%s while its test runs: %v`, subkey, err)
		} else {
			_ = key.Close()
		}
	})

	if key, err := registry.OpenKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE); err == nil {
		_ = key.Close()
		t.Errorf(`HKEY_CURRENT_USER\%s exists after its test ended, want it deleted`, subkey)
	}
}
