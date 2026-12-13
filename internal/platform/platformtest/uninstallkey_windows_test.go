package platformtest

import (
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestUninstallKey_HoldsItsEntriesAndLeavesWithThemWhenItsTestEnds(t *testing.T) {
	t.Parallel()

	var subkey string

	t.Run("owner", func(t *testing.T) {
		k := NewUninstallKey(t)
		subkey = k.Subkey

		k.Add("joalvm.phpv_source", map[string]string{"WinGetPackageIdentifier": "joalvm.phpv"})
		k.SetBinary("other_source", "WinGetPackageIdentifier", []byte{1, 2, 3})

		entry, err := registry.OpenKey(registry.CURRENT_USER, subkey+`\joalvm.phpv_source`, registry.QUERY_VALUE)
		if err != nil {
			t.Fatalf("open the entry that Add wrote: %v", err)
		}

		defer func() { _ = entry.Close() }()

		if got, _, err := entry.GetStringValue("WinGetPackageIdentifier"); err != nil || got != "joalvm.phpv" {
			t.Errorf("WinGetPackageIdentifier of the entry = %q, %v, want joalvm.phpv", got, err)
		}
	})

	if key, err := registry.OpenKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE); err == nil {
		_ = key.Close()
		t.Errorf(`HKEY_CURRENT_USER\%s exists after its test ended, want it deleted with its entries`, subkey)
	}
}
