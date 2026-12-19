package platform

import (
	"strings"
	"testing"

	"golang.org/x/sys/windows/registry"
)

func TestPrependPath_PutsAMissingFolderRightAfterTheOneBeforeIt(t *testing.T) {
	t.Parallel()

	const (
		bin     = `C:\phpv\bin`
		current = `C:\phpv\current`
		globals = `C:\phpv\composer\vendor\bin`
	)

	tests := []struct {
		name string
		path string
		dirs []string
		want string
	}{
		{
			name: "all_three_at_the_front_in_order",
			path: `C:\Windows`,
			dirs: []string{bin, current, globals},
			want: bin + ";" + current + ";" + globals + `;C:\Windows`,
		},
		{
			name: "only_the_last_one_missing",
			path: bin + ";" + current + `;C:\Windows`,
			dirs: []string{bin, current, globals},
			want: bin + ";" + current + ";" + globals + `;C:\Windows`,
		},
		{
			name: "after_the_folder_before_it_and_not_at_the_front",
			path: `C:\Windows;` + bin,
			dirs: []string{bin, current},
			want: `C:\Windows;` + bin + ";" + current,
		},
		{
			name: "a_folder_between_the_two_that_it_goes_after",
			path: bin + `;C:\Windows;` + current + `;C:\Tools`,
			dirs: []string{bin, current, globals},
			want: bin + `;C:\Windows;` + current + ";" + globals + `;C:\Tools`,
		},
		{
			name: "the_first_one_missing_goes_to_the_front",
			path: `C:\Windows;` + current,
			dirs: []string{bin, current},
			want: bin + `;C:\Windows;` + current,
		},
		{
			name: "the_folder_before_it_is_spelled_with_a_variable",
			path: `C:\Windows;%PHPV_HOME%\current;C:\Tools`,
			dirs: []string{bin, current, globals},
			want: bin + `;C:\Windows;%PHPV_HOME%\current;` + globals + `;C:\Tools`,
		},
		{
			name: "the_folder_before_it_is_spelled_with_other_case_and_quotes",
			path: `"C:\PHPV\Current\";C:\Windows`,
			dirs: []string{bin, current, globals},
			want: bin + `;"C:\PHPV\Current\";` + globals + `;C:\Windows`,
		},
		{
			name: "right_after_the_first_entry_that_names_the_folder",
			path: current + `;C:\Windows;` + strings.ToUpper(current),
			dirs: []string{current, globals},
			want: current + ";" + globals + `;C:\Windows;` + strings.ToUpper(current),
		},
		{
			name: "a_folder_given_twice_is_added_once",
			path: `C:\Windows`,
			dirs: []string{bin, `c:\PHPV\bin\`, current},
			want: bin + ";" + current + `;C:\Windows`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env, key := throwawayUserEnv(t)
			env.expand = func(entry string) string { return strings.ReplaceAll(entry, `%PHPV_HOME%`, `C:\phpv`) }
			setValue(t, key, pathValue, tc.path, registry.EXPAND_SZ)

			if written, err := env.PrependPath(tc.dirs...); err != nil || !written {
				t.Fatalf("PrependPath(%q) on %q = %v, %v, want true, nil", tc.dirs, tc.path, written, err)
			}

			assertValue(t, key, pathValue, tc.want, registry.EXPAND_SZ)
		})
	}
}

func TestPrependPath_WritesNothingWhenEveryFolderIsThere(t *testing.T) {
	t.Parallel()

	// The folders sit in another order than the one given, and one is
	// spelled with a variable: a folder that is there stays where it is.
	const path = `C:\phpv\composer\vendor\bin;C:\Windows;%PHPV_HOME%\CURRENT;"C:\phpv\bin\"`

	env, key := throwawayUserEnv(t)
	env.expand = func(entry string) string { return strings.ReplaceAll(entry, `%PHPV_HOME%`, `C:\phpv`) }
	setValue(t, key, pathValue, path, registry.SZ)

	dirs := []string{`C:\phpv\bin`, `C:\phpv\current`, `C:\phpv\composer\vendor\bin`}
	if written, err := env.PrependPath(dirs...); err != nil || written {
		t.Errorf("PrependPath(%q) on %q = %v, %v, want false, nil", dirs, path, written, err)
	}

	assertValue(t, key, pathValue, path, registry.SZ)
}
