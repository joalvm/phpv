package platformtest

import (
	"crypto/rand"
	"errors"
	"fmt"
	"testing"

	"golang.org/x/sys/windows/registry"
)

// UserEnvKey is a registry key below HKEY_CURRENT_USER\Software that
// stands in for HKEY_CURRENT_USER\Environment, where Windows keeps the
// user environment. A test hands Subkey to the code that reads and writes
// the user environment, so no test touches the real one, and the key goes
// when the test ends.
type UserEnvKey struct {
	// Subkey is the name of the key below HKEY_CURRENT_USER, unique to its
	// test.
	Subkey string

	t   testing.TB
	key registry.Key
}

// NewUserEnvKey creates a key with a name no other test shares, and
// deletes it when the test ends.
func NewUserEnvKey(tb testing.TB) *UserEnvKey {
	tb.Helper()

	subkey := `Software\phpv-test-` + rand.Text()

	key, _, err := registry.CreateKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		tb.Fatalf(`create HKEY_CURRENT_USER\%s: %v`, subkey, err)
	}

	tb.Cleanup(func() {
		if err := key.Close(); err != nil {
			tb.Errorf(`close HKEY_CURRENT_USER\%s: %v`, subkey, err)
		}

		if err := registry.DeleteKey(registry.CURRENT_USER, subkey); err != nil {
			tb.Errorf(`delete HKEY_CURRENT_USER\%s: %v`, subkey, err)
		}
	})

	return &UserEnvKey{Subkey: subkey, t: tb, key: key}
}

// Set writes the value name as REG_EXPAND_SZ, the type that Windows gives
// the PATH and the variables of the user.
func (k *UserEnvKey) Set(name, value string) {
	k.t.Helper()

	if err := k.key.SetExpandStringValue(name, value); err != nil {
		k.t.Fatalf("write the value %s: %v", name, err)
	}
}

// SetBinary writes the value name as bytes, which no code that reads text
// can read.
func (k *UserEnvKey) SetBinary(name string, data []byte) {
	k.t.Helper()

	if err := k.key.SetBinaryValue(name, data); err != nil {
		k.t.Fatalf("write the value %s: %v", name, err)
	}
}

// Value returns the text of the value name, raw, and false when the key
// has no such value.
func (k *UserEnvKey) Value(name string) (string, bool) {
	k.t.Helper()

	value, _, err := k.key.GetStringValue(name)
	if errors.Is(err, registry.ErrNotExist) {
		return "", false
	}

	if err != nil {
		k.t.Fatalf("read the value %s: %v", name, err)
	}

	return value, true
}

// Snapshot returns every value of the key as text that holds its name, its
// type and its content, so a test compares two snapshots to know that a
// run wrote nothing, not even the same text again with another type.
func (k *UserEnvKey) Snapshot() map[string]string {
	k.t.Helper()

	names, err := k.key.ReadValueNames(-1)
	if err != nil {
		k.t.Fatalf("list the values of the key: %v", err)
	}

	snapshot := make(map[string]string, len(names))

	for _, name := range names {
		value, valueType, err := k.key.GetStringValue(name)
		if err != nil {
			data, binaryType, binaryErr := k.key.GetBinaryValue(name)
			if binaryErr != nil {
				k.t.Fatalf("read the value %s: %v", name, err)
			}

			snapshot[name] = fmt.Sprintf("type %d: %x", binaryType, data)

			continue
		}

		snapshot[name] = fmt.Sprintf("type %d: %s", valueType, value)
	}

	return snapshot
}
