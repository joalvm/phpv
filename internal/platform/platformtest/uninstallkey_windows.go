package platformtest

import (
	"crypto/rand"
	"errors"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// UninstallKey is a registry key below HKEY_CURRENT_USER\Software that
// stands in for the key where Windows lists installed programs. A test
// hands Subkey to the code that reads the uninstall entries, so no test
// depends on the programs of its machine, and the key goes with its
// entries when the test ends.
type UninstallKey struct {
	// Subkey is the name of the key below HKEY_CURRENT_USER, unique to its
	// test.
	Subkey string

	t testing.TB
}

// NewUninstallKey creates a key with a name no other test shares, and
// deletes it with its entries when the test ends.
func NewUninstallKey(tb testing.TB) *UninstallKey {
	tb.Helper()

	subkey := `Software\phpv-test-` + rand.Text()

	key, _, err := registry.CreateKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE)
	if err != nil {
		tb.Fatalf(`create HKEY_CURRENT_USER\%s: %v`, subkey, err)
	}

	if err := key.Close(); err != nil {
		tb.Fatalf(`close HKEY_CURRENT_USER\%s: %v`, subkey, err)
	}

	tb.Cleanup(func() {
		if err := deleteWithEntries(subkey); err != nil {
			tb.Errorf(`delete HKEY_CURRENT_USER\%s: %v`, subkey, err)
		}
	})

	return &UninstallKey{Subkey: subkey, t: tb}
}

// Add writes the uninstall entry name, with each of values as text.
func (k *UninstallKey) Add(name string, values map[string]string) {
	k.t.Helper()

	entry, _, err := registry.CreateKey(registry.CURRENT_USER, k.Subkey+`\`+name, registry.SET_VALUE)
	if err != nil {
		k.t.Fatalf("create the entry %s: %v", name, err)
	}

	for valueName, value := range values {
		if err := entry.SetStringValue(valueName, value); err != nil {
			k.t.Fatalf("write the value %s of the entry %s: %v", valueName, name, err)
		}
	}

	if err := entry.Close(); err != nil {
		k.t.Fatalf("close the entry %s: %v", name, err)
	}
}

// SetBinary writes the value valueName of the entry name as bytes, which
// no code that reads text can read.
func (k *UninstallKey) SetBinary(name, valueName string, data []byte) {
	k.t.Helper()

	entry, _, err := registry.CreateKey(registry.CURRENT_USER, k.Subkey+`\`+name, registry.SET_VALUE)
	if err != nil {
		k.t.Fatalf("create the entry %s: %v", name, err)
	}

	if err := entry.SetBinaryValue(valueName, data); err != nil {
		k.t.Fatalf("write the value %s of the entry %s: %v", valueName, name, err)
	}

	if err := entry.Close(); err != nil {
		k.t.Fatalf("close the entry %s: %v", name, err)
	}
}

// deleteWithEntries deletes subkey below HKEY_CURRENT_USER, and its
// entries first: Windows deletes only a key that has no subkeys.
func deleteWithEntries(subkey string) error {
	key, err := registry.OpenKey(registry.CURRENT_USER, subkey, registry.ENUMERATE_SUB_KEYS)
	if err != nil {
		return err
	}

	names, err := key.ReadSubKeyNames(-1)
	if err := errors.Join(err, key.Close()); err != nil {
		return err
	}

	for _, name := range names {
		if err := registry.DeleteKey(registry.CURRENT_USER, subkey+`\`+name); err != nil {
			return err
		}
	}

	return registry.DeleteKey(registry.CURRENT_USER, subkey)
}
