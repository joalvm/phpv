package platform

import (
	"crypto/rand"
	"errors"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestPrependPath_CreatesAMissingPathValue(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)

	if written, err := env.PrependPath(`C:\phpv\bin`); err != nil || !written {
		t.Fatalf("PrependPath on a key with no Path = %v, %v, want true, nil", written, err)
	}

	assertValue(t, key, pathValue, `C:\phpv\bin`, registry.EXPAND_SZ)
}

func TestPrependPath_PutsTheMissingFoldersAtTheFront(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		dirs []string
		want string
	}{
		{
			name: "in_the_order_given",
			path: `C:\Windows;C:\Tools`,
			dirs: []string{`C:\phpv\bin`, `C:\phpv\current`},
			want: `C:\phpv\bin;C:\phpv\current;C:\Windows;C:\Tools`,
		},
		{
			name: "empty_entries_dropped",
			path: `;C:\Windows;;C:\Tools;`,
			dirs: []string{`C:\phpv\bin`},
			want: `C:\phpv\bin;C:\Windows;C:\Tools`,
		},
		{
			name: "variables_kept_raw",
			path: `%USERPROFILE%\bin;C:\Windows`,
			dirs: []string{`C:\phpv\bin`},
			want: `C:\phpv\bin;%USERPROFILE%\bin;C:\Windows`,
		},
		{
			name: "only_the_missing_folder",
			path: `C:\phpv\bin;C:\Windows`,
			dirs: []string{`C:\phpv\bin`, `C:\phpv\current`},
			want: `C:\phpv\current;C:\phpv\bin;C:\Windows`,
		},
		{
			name: "a_folder_given_twice",
			path: `C:\Windows`,
			dirs: []string{`C:\phpv\bin`, `c:\PHPV\bin\`},
			want: `C:\phpv\bin;C:\Windows`,
		},
		{
			name: "spaces_and_non_ASCII_letters",
			path: `C:\Windows`,
			dirs: []string{`C:\Program Files\phpv ñandú\bin`},
			want: `C:\Program Files\phpv ñandú\bin;C:\Windows`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env, key := throwawayUserEnv(t)
			setValue(t, key, pathValue, tc.path, registry.EXPAND_SZ)

			if written, err := env.PrependPath(tc.dirs...); err != nil || !written {
				t.Fatalf("PrependPath(%q) on %q = %v, %v, want true, nil", tc.dirs, tc.path, written, err)
			}

			assertValue(t, key, pathValue, tc.want, registry.EXPAND_SZ)
		})
	}
}

func TestPrependPath_WritesNothingWhenTheFolderIsThere(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		dir  string
	}{
		{name: "same_text", path: `C:\Windows;C:\phpv\bin`, dir: `C:\phpv\bin`},
		{name: "other_case", path: `C:\Windows;C:\PHPV\BIN`, dir: `C:\phpv\bin`},
		{name: "trailing_backslash", path: `C:\Windows;C:\phpv\bin\`, dir: `C:\phpv\bin`},
		{name: "written_with_a_variable", path: `C:\Windows;%TEMP%\x`, dir: `C:\Temp\x`},
		{name: "non_ASCII_letters_in_other_case", path: `C:\PROGRAM FILES\PHPV ÑANDÚ\BIN`, dir: `C:\Program Files\phpv ñandú\bin`},
		{name: "entry_between_double_quotes", path: `C:\Windows;"C:\phpv\bin"`, dir: `C:\phpv\bin`},
		{name: "quoted_entry_with_spaces", path: `C:\Windows;"C:\Program Files\phpv\bin"`, dir: `C:\Program Files\phpv\bin`},
		{name: "folder_given_between_double_quotes", path: `C:\Windows;C:\phpv\bin`, dir: `"C:\phpv\bin"`},
		{name: "quoted_entry_with_a_variable", path: `C:\Windows;"%TEMP%\x"`, dir: `C:\Temp\x`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// A REG_SZ Path would turn REG_EXPAND_SZ on any write.
			env, key := throwawayUserEnv(t)
			setValue(t, key, pathValue, tc.path, registry.SZ)

			if written, err := env.PrependPath(tc.dir); err != nil || written {
				t.Errorf("PrependPath(%q) on %q = %v, %v, want false, nil", tc.dir, tc.path, written, err)
			}

			assertValue(t, key, pathValue, tc.path, registry.SZ)
		})
	}
}

func TestPrependPath_WritesARegSZPathBackAsRegExpandSZ(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)
	setValue(t, key, pathValue, `C:\Windows;%USERPROFILE%\bin`, registry.SZ)

	if written, err := env.PrependPath(`C:\phpv\bin`); err != nil || !written {
		t.Fatalf("PrependPath = %v, %v, want true, nil", written, err)
	}

	assertValue(t, key, pathValue, `C:\phpv\bin;C:\Windows;%USERPROFILE%\bin`, registry.EXPAND_SZ)
}

func TestPrependPath_LeavesAPathThatIsNotTextAlone(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)
	if err := key.SetBinaryValue(pathValue, []byte{1, 2, 3}); err != nil {
		t.Fatalf("write a binary Path: %v", err)
	}

	if written, err := env.PrependPath(`C:\phpv\bin`); err == nil || written {
		t.Errorf("PrependPath on a binary Path = %v, %v, want false and an error", written, err)
	}

	if _, valueType, err := key.GetBinaryValue(pathValue); err != nil || valueType != registry.BINARY {
		t.Errorf("Path after PrependPath is of type %d, %v, want the binary value untouched", valueType, err)
	}
}

func TestPrependPath_ExpandsWithTheEnvironmentOfPhpv(t *testing.T) {
	t.Parallel()

	// NewUserEnv expands with the environment of the process, which this
	// test reads and never changes.
	env, key := throwawayUserEnv(t)
	env = NewUserEnv(env.subkey)
	setValue(t, key, pathValue, `%SystemRoot%\phpv`, registry.SZ)

	dir := os.Getenv("SystemRoot") + `\phpv`
	if written, err := env.PrependPath(dir); err != nil || written {
		t.Errorf("PrependPath(%q) on %%SystemRoot%%\\phpv = %v, %v, want false, nil", dir, written, err)
	}
}

func TestRemoveFromPath_TakesOutEveryEntryThatNamesAFolder(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)
	setValue(t, key, pathValue,
		`C:\phpv\bin;%USERPROFILE%\bin;C:\PHPV\BIN\;;%TEMP%\x;C:\Windows;C:\Temp\x`, registry.SZ)

	if written, err := env.RemoveFromPath(`C:\phpv\bin`, `C:\Temp\x`); err != nil || !written {
		t.Fatalf("RemoveFromPath = %v, %v, want true, nil", written, err)
	}

	assertValue(t, key, pathValue, `%USERPROFILE%\bin;C:\Windows`, registry.EXPAND_SZ)
}

func TestRemoveFromPath_MissingFolderWritesNothing(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)
	setValue(t, key, pathValue, `C:\Windows;;C:\Tools`, registry.SZ)

	if written, err := env.RemoveFromPath(`C:\phpv\bin`); err != nil || written {
		t.Errorf("RemoveFromPath of a missing folder = %v, %v, want false, nil", written, err)
	}

	assertValue(t, key, pathValue, `C:\Windows;;C:\Tools`, registry.SZ)

	bare, _ := throwawayUserEnv(t)
	if written, err := bare.RemoveFromPath(`C:\phpv\bin`); err != nil || written {
		t.Errorf("RemoveFromPath on a key with no Path = %v, %v, want false, nil", written, err)
	}
}

func TestRemoveFromPath_TakesOutAQuotedEntry(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)
	setValue(t, key, pathValue, `"C:\phpv\bin";C:\Windows;"C:\phpv\current"`, registry.SZ)

	if written, err := env.RemoveFromPath(`C:\phpv\bin`, `C:\phpv\current`); err != nil || !written {
		t.Fatalf("RemoveFromPath = %v, %v, want true, nil", written, err)
	}

	assertValue(t, key, pathValue, `C:\Windows`, registry.EXPAND_SZ)
}

func TestHasPathFolder_ReadsTheUserPathAsPrependPathDoes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		dir  string
		want bool
	}{
		{name: "same_text", path: `C:\Windows;C:\phpv\current`, dir: `C:\phpv\current`, want: true},
		{name: "other_case_and_trailing_backslash", path: `C:\Windows;C:\PHPV\CURRENT\`, dir: `C:\phpv\current`, want: true},
		{name: "between_double_quotes", path: `C:\Windows;"C:\phpv\current"`, dir: `C:\phpv\current`, want: true},
		{name: "written_with_a_variable", path: `C:\Windows;%TEMP%\phpv\current`, dir: `C:\Temp\phpv\current`, want: true},
		{name: "another_folder", path: `C:\Windows;C:\phpv\bin`, dir: `C:\phpv\current`, want: false},
		{name: "a_folder_that_only_starts_the_same", path: `C:\phpv\current2`, dir: `C:\phpv\current`, want: false},
		{name: "empty_path", path: ``, dir: `C:\phpv\current`, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env, key := throwawayUserEnv(t)
			setValue(t, key, pathValue, tc.path, registry.SZ)

			got, err := env.HasPathFolder(tc.dir)
			if err != nil || got != tc.want {
				t.Errorf("HasPathFolder(%q) on %q = %v, %v, want %v, nil", tc.dir, tc.path, got, err, tc.want)
			}

			assertValue(t, key, pathValue, tc.path, registry.SZ)
		})
	}
}

func TestHasPathFolder_KeyWithoutPathHasNoFolder(t *testing.T) {
	t.Parallel()

	env, _ := throwawayUserEnv(t)

	if got, err := env.HasPathFolder(`C:\phpv\current`); err != nil || got {
		t.Errorf("HasPathFolder on a key with no Path = %v, %v, want false, nil", got, err)
	}
}

func TestHasPathFolder_MissingKeyIsAnError(t *testing.T) {
	t.Parallel()

	env := NewUserEnv(`Software\phpv-test-` + rand.Text())

	if _, err := env.HasPathFolder(`C:\phpv\current`); err == nil {
		t.Errorf("HasPathFolder on a missing key error = nil, want an error")
	}
}

func TestSetVariable_SavesTheValueRawAsRegExpandSZ(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)
	setValue(t, key, "PHPV_HOME", `C:\old`, registry.SZ)

	if err := env.SetVariable("PHPV_HOME", `%LOCALAPPDATA%\phpv ñandú`); err != nil {
		t.Fatalf("SetVariable error = %v", err)
	}

	assertValue(t, key, "PHPV_HOME", `%LOCALAPPDATA%\phpv ñandú`, registry.EXPAND_SZ)
}

func TestUserEnv_MissingKeyIsAnError(t *testing.T) {
	t.Parallel()

	subkey := `Software\phpv-test-` + rand.Text()
	env := NewUserEnv(subkey)

	if _, err := env.PrependPath(`C:\phpv\bin`); err == nil {
		t.Errorf("PrependPath on a missing key error = nil, want an error")
	}

	if _, err := env.RemoveFromPath(`C:\phpv\bin`); err == nil {
		t.Errorf("RemoveFromPath on a missing key error = nil, want an error")
	}

	if err := env.SetVariable("PHPV_HOME", `C:\phpv`); err == nil {
		t.Errorf("SetVariable on a missing key error = nil, want an error")
	}

	if key, err := registry.OpenKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE); err == nil {
		_ = key.Close()
		t.Errorf(`HKEY_CURRENT_USER\%s exists after the calls, want it never created`, subkey)
	}
}

// userEnvMethods is each method of a UserEnv that reads or writes the
// registry, called with arguments that a writing method would write.
func userEnvMethods() map[string]func(UserEnv) error {
	return map[string]func(UserEnv) error{
		"PrependPath":       func(e UserEnv) error { _, err := e.PrependPath(`C:\phpv\bin`); return err },
		"RemoveFromPath":    func(e UserEnv) error { _, err := e.RemoveFromPath(`C:\phpv\bin`); return err },
		"PathEntries":       func(e UserEnv) error { _, err := e.PathEntries(); return err },
		"HasPathFolder":     func(e UserEnv) error { _, err := e.HasPathFolder(`C:\phpv\bin`); return err },
		"SetVariable":       func(e UserEnv) error { return e.SetVariable("PHPV_HOME", `C:\phpv`) },
		"SetFolderVariable": func(e UserEnv) error { _, err := e.SetFolderVariable("PHPV_HOME", `C:\phpv`); return err },
	}
}

func TestUserEnv_EmptyKeyIsRefusedByEveryMethod(t *testing.T) {
	t.Parallel()

	for name, call := range userEnvMethods() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			if err := call(NewUserEnv("")); !errors.Is(err, ErrNoUserEnvKey) {
				t.Errorf("%s on a UserEnv with no key error = %v, want one that matches ErrNoUserEnvKey", name, err)
			}
		})
	}
}

func TestUserEnv_KeyOfSpacesIsAName(t *testing.T) {
	t.Parallel()

	for name, call := range userEnvMethods() {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			err := call(NewUserEnv("   "))
			if errors.Is(err, ErrNoUserEnvKey) || !errors.Is(err, registry.ErrNotExist) {
				t.Errorf("%s on a UserEnv whose key is three spaces error = %v, want the answer of Windows for a key it lacks", name, err)
			}
		})
	}
}

func TestUserEnv_EmptyKeyWritesNothing(t *testing.T) {
	t.Parallel()

	throwaway := platformtest.NewUserEnvKey(t)
	throwaway.Set("PHPV_HOME", `C:\phpv`)
	before := throwaway.Snapshot()

	root := hkcuValueNames(t)
	env := NewUserEnv("")

	for name, call := range userEnvMethods() {
		_ = call(env)

		if got := hkcuValueNames(t); !slices.Equal(root, got) {
			t.Fatalf("%s on a UserEnv with no key changed the values of HKEY_CURRENT_USER: had %q, has %q", name, root, got)
		}
	}

	if after := throwaway.Snapshot(); !maps.Equal(before, after) {
		t.Errorf("a value of the throwaway key changed: had %v, has %v", before, after)
	}
}

// hkcuValueNames returns the names of the values of HKEY_CURRENT_USER
// itself, which is where an empty key would write.
func hkcuValueNames(t *testing.T) []string {
	t.Helper()

	key, err := registry.OpenKey(registry.CURRENT_USER, "", registry.QUERY_VALUE)
	if err != nil {
		t.Fatalf("open HKEY_CURRENT_USER: %v", err)
	}

	defer func() { _ = key.Close() }()

	names, err := key.ReadValueNames(-1)
	if err != nil {
		t.Fatalf("list the values of HKEY_CURRENT_USER: %v", err)
	}

	slices.Sort(names)

	return names
}

func TestExpandVariables_UsesTheEnvironmentOfPhpv(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		entry string
		want  string
	}{
		{name: "defined", entry: `%SystemRoot%\System32`, want: os.Getenv("SystemRoot") + `\System32`},
		{name: "undefined", entry: `%PHPV_TEST_UNDEFINED%\x`, want: `%PHPV_TEST_UNDEFINED%\x`},
		{name: "not_expandable", entry: "C:\\a\x00b", want: "C:\\a\x00b"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := expandVariables(tc.entry); got != tc.want {
				t.Errorf("expandVariables(%q) = %q, want %q", tc.entry, got, tc.want)
			}
		})
	}
}

func TestBroadcastEnvironmentChange_ReturnsWithoutError(t *testing.T) {
	t.Parallel()

	if err := BroadcastEnvironmentChange(); err != nil {
		t.Errorf("BroadcastEnvironmentChange() error = %v", err)
	}
}

// throwawayUserEnv returns a UserEnv on a new key below
// HKEY_CURRENT_USER\Software, deleted when the test ends, and the key
// itself, to arrange and read its values. Its variables expand from
// expandFake, never from the environment of the machine.
func throwawayUserEnv(t *testing.T) (UserEnv, registry.Key) {
	t.Helper()

	subkey := `Software\phpv-test-` + rand.Text()

	key, _, err := registry.CreateKey(registry.CURRENT_USER, subkey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		t.Fatalf(`create HKEY_CURRENT_USER\%s: %v`, subkey, err)
	}

	t.Cleanup(func() {
		if err := key.Close(); err != nil {
			t.Errorf(`close HKEY_CURRENT_USER\%s: %v`, subkey, err)
		}

		if err := registry.DeleteKey(registry.CURRENT_USER, subkey); err != nil {
			t.Errorf(`delete HKEY_CURRENT_USER\%s: %v`, subkey, err)
		}
	})

	env := NewUserEnv(subkey)
	env.expand = expandFake

	return env, key
}

// expandFake expands the variables of a fixed environment.
func expandFake(entry string) string {
	return strings.NewReplacer(`%TEMP%`, `C:\Temp`, `%USERPROFILE%`, `C:\Users\me`).Replace(entry)
}

func setValue(t *testing.T, key registry.Key, name, value string, valueType uint32) {
	t.Helper()

	set := key.SetStringValue
	if valueType == registry.EXPAND_SZ {
		set = key.SetExpandStringValue
	}

	if err := set(name, value); err != nil {
		t.Fatalf("write the value %s: %v", name, err)
	}
}

func assertValue(t *testing.T, key registry.Key, name, want string, wantType uint32) {
	t.Helper()

	got, gotType, err := key.GetStringValue(name)
	if err != nil {
		t.Fatalf("read the value %s: %v", name, err)
	}

	if got != want || gotType != wantType {
		t.Errorf("value %s = %q of type %d, want %q of type %d", name, got, gotType, want, wantType)
	}
}
