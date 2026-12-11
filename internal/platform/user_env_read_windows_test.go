package platform

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"
	"golang.org/x/sys/windows/registry"
)

func TestPathEntries_ReturnsTheEntriesRawWithoutTheEmptyOnes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		want []string
	}{
		{
			name: "raw_and_in_order",
			path: `;C:\Windows;%USERPROFILE%\bin;;C:\Program Files\phpv ñandú\bin;`,
			want: []string{`C:\Windows`, `%USERPROFILE%\bin`, `C:\Program Files\phpv ñandú\bin`},
		},
		{name: "one_entry", path: `C:\Windows`, want: []string{`C:\Windows`}},
		{name: "empty_value", path: ``, want: nil},
		{name: "only_separators", path: `;;`, want: nil},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env, key := throwawayUserEnv(t)
			setValue(t, key, pathValue, tc.path, registry.EXPAND_SZ)

			got, err := env.PathEntries()
			if diff := cmp.Diff(tc.want, got, cmpopts.EquateEmpty()); err != nil || diff != "" {
				t.Errorf("PathEntries() on %q = %q, %v, (-want +got):\n%s", tc.path, got, err, diff)
			}
		})
	}
}

func TestPathEntries_ReadsNothingFromAKeyWithoutPath(t *testing.T) {
	t.Parallel()

	env, _ := throwawayUserEnv(t)

	got, err := env.PathEntries()
	if err != nil || len(got) != 0 {
		t.Errorf("PathEntries() on a key with no Path = %q, %v, want no entries and no error", got, err)
	}
}

func TestPathEntries_AgreesWithWhatPrependPathReads(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)
	setValue(t, key, pathValue, `;C:\Windows;;%USERPROFILE%\bin;`, registry.SZ)

	before, err := env.PathEntries()
	if err != nil {
		t.Fatal(err)
	}

	if written, err := env.PrependPath(`C:\phpv\bin`); err != nil || !written {
		t.Fatalf("PrependPath = %v, %v, want true, nil", written, err)
	}

	after, err := env.PathEntries()
	if want := append([]string{`C:\phpv\bin`}, before...); err != nil || cmp.Diff(want, after) != "" {
		t.Errorf("PathEntries() after PrependPath = %q, %v, want the folder before %q", after, err, before)
	}
}

func TestPathEntries_StopsOnAPathThatIsNotText(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)
	if err := key.SetBinaryValue(pathValue, []byte{1, 2, 3}); err != nil {
		t.Fatalf("write a binary Path: %v", err)
	}

	if got, err := env.PathEntries(); err == nil || len(got) != 0 {
		t.Errorf("PathEntries() on a binary Path = %q, %v, want no entries and an error", got, err)
	}

	missing := NewUserEnv(`Software\phpv-test-missing-` + t.Name())
	if _, err := missing.PathEntries(); err == nil {
		t.Errorf("PathEntries() on a missing key error = nil, want an error")
	}
}

func TestSetFolderVariable_SavesAMissingVariableRawAsRegExpandSZ(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)

	if written, err := env.SetFolderVariable("PHPV_HOME", `C:\Users\me\AppData\Local\phpv ñandú`); err != nil || !written {
		t.Fatalf("SetFolderVariable on a key with no PHPV_HOME = %v, %v, want true, nil", written, err)
	}

	assertValue(t, key, "PHPV_HOME", `C:\Users\me\AppData\Local\phpv ñandú`, registry.EXPAND_SZ)
}

func TestSetFolderVariable_ChangesAVariableThatNamesAnotherFolder(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)
	setValue(t, key, "PHPV_HOME", `C:\old`, registry.SZ)

	if written, err := env.SetFolderVariable("PHPV_HOME", `C:\phpv`); err != nil || !written {
		t.Fatalf("SetFolderVariable over another folder = %v, %v, want true, nil", written, err)
	}

	assertValue(t, key, "PHPV_HOME", `C:\phpv`, registry.EXPAND_SZ)
}

func TestSetFolderVariable_WritesNothingWhenTheVariableNamesTheFolder(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		value string
		dir   string
	}{
		{name: "same_text", value: `C:\phpv`, dir: `C:\phpv`},
		{name: "other_case", value: `C:\PHPV`, dir: `C:\phpv`},
		{name: "trailing_backslash", value: `C:\phpv\`, dir: `C:\phpv`},
		{name: "written_with_a_variable", value: `%TEMP%\phpv`, dir: `C:\Temp\phpv`},
		{name: "non_ASCII_letters_in_other_case", value: `C:\PHPV ÑANDÚ`, dir: `C:\phpv ñandú`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			// A REG_SZ value would turn REG_EXPAND_SZ on any write.
			env, key := throwawayUserEnv(t)
			setValue(t, key, "PHPV_HOME", tc.value, registry.SZ)

			if written, err := env.SetFolderVariable("PHPV_HOME", tc.dir); err != nil || written {
				t.Errorf("SetFolderVariable(%q) over %q = %v, %v, want false, nil", tc.dir, tc.value, written, err)
			}

			assertValue(t, key, "PHPV_HOME", tc.value, registry.SZ)
		})
	}
}

func TestSetFolderVariable_StopsOnAVariableThatIsNotText(t *testing.T) {
	t.Parallel()

	env, key := throwawayUserEnv(t)
	if err := key.SetBinaryValue("PHPV_HOME", []byte{1, 2, 3}); err != nil {
		t.Fatalf("write a binary PHPV_HOME: %v", err)
	}

	if written, err := env.SetFolderVariable("PHPV_HOME", `C:\phpv`); err == nil || written {
		t.Errorf("SetFolderVariable over a binary value = %v, %v, want false and an error", written, err)
	}

	missing := NewUserEnv(`Software\phpv-test-missing-` + t.Name())
	if written, err := missing.SetFolderVariable("PHPV_HOME", `C:\phpv`); err == nil || written {
		t.Errorf("SetFolderVariable on a missing key = %v, %v, want false and an error", written, err)
	}
}
