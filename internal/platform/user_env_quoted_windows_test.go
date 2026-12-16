package platform

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"golang.org/x/sys/windows/registry"
)

func TestPathEntries_KeepsASemicolonBetweenDoubleQuotesInItsEntry(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		want []string
	}{
		{name: "a_quoted_entry", path: `"C:\a;b";C:\c`, want: []string{`"C:\a;b"`, `C:\c`}},
		{name: "quotes_inside_an_entry", path: `C:\a"b;c"d;C:\e`, want: []string{`C:\a"b;c"d`, `C:\e`}},
		{name: "a_quoted_entry_at_the_end", path: `C:\c;"C:\a;b"`, want: []string{`C:\c`, `"C:\a;b"`}},
		{name: "empty_entries_around_it", path: `;"C:\a;b";;`, want: []string{`"C:\a;b"`}},
		{name: "an_odd_quote_runs_to_the_end", path: `C:\a;"C:\b;c;d`, want: []string{`C:\a`, `"C:\b;c;d`}},
		{name: "quotes_with_no_semicolon", path: `"C:\a";"C:\b"`, want: []string{`"C:\a"`, `"C:\b"`}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env, key := throwawayUserEnv(t)
			setValue(t, key, pathValue, tc.path, registry.EXPAND_SZ)

			got, err := env.PathEntries()
			if diff := cmp.Diff(tc.want, got); err != nil || diff != "" {
				t.Errorf("PathEntries() on %q = %q, %v, (-want +got):\n%s", tc.path, got, err, diff)
			}
		})
	}
}

func TestPrependPath_WritesAQuotedEntryBackAsItWasRead(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		path string
		want string
	}{
		{name: "a_quoted_entry", path: `"C:\a;b";C:\c`, want: `C:\phpv\bin;"C:\a;b";C:\c`},
		{name: "an_odd_quote_loses_no_character", path: `C:\a;"C:\b;c;d`, want: `C:\phpv\bin;C:\a;"C:\b;c;d`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			env, key := throwawayUserEnv(t)
			setValue(t, key, pathValue, tc.path, registry.EXPAND_SZ)

			if written, err := env.PrependPath(`C:\phpv\bin`); err != nil || !written {
				t.Fatalf("PrependPath on %q = %v, %v, want true, nil", tc.path, written, err)
			}

			assertValue(t, key, pathValue, tc.want, registry.EXPAND_SZ)
		})
	}
}

func TestPrependPath_FindsAFolderWithASemicolonBetweenQuotes(t *testing.T) {
	t.Parallel()

	for _, dir := range []string{`C:\a;b`, `"C:\a;b"`} {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()

			env, key := throwawayUserEnv(t)
			setValue(t, key, pathValue, `C:\x;"C:\a;b";C:\c`, registry.EXPAND_SZ)

			if written, err := env.PrependPath(dir); err != nil || written {
				t.Errorf("PrependPath(%q) on a PATH that holds it = %v, %v, want false, nil", dir, written, err)
			}
		})
	}
}

func TestRemoveFromPath_TakesOutAFolderWithASemicolonBetweenQuotes(t *testing.T) {
	t.Parallel()

	for _, dir := range []string{`C:\a;b`, `"C:\a;b"`} {
		t.Run(dir, func(t *testing.T) {
			t.Parallel()

			env, key := throwawayUserEnv(t)
			setValue(t, key, pathValue, `C:\x;"C:\a;b";C:\c`, registry.EXPAND_SZ)

			if written, err := env.RemoveFromPath(dir); err != nil || !written {
				t.Fatalf("RemoveFromPath(%q) = %v, %v, want true, nil", dir, written, err)
			}

			assertValue(t, key, pathValue, `C:\x;C:\c`, registry.EXPAND_SZ)
		})
	}
}

func TestHasPathFolder_FindsAFolderWithASemicolonBetweenQuotes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		dir  string
		want bool
	}{
		{dir: `C:\a;b`, want: true},
		{dir: `"C:\a;b"`, want: true},
		// The two halves of the folder are no entries of their own.
		{dir: `C:\a`, want: false},
		{dir: `b`, want: false},
	}

	for _, tc := range tests {
		t.Run(tc.dir, func(t *testing.T) {
			t.Parallel()

			env, key := throwawayUserEnv(t)
			setValue(t, key, pathValue, `C:\x;"C:\a;b";C:\c`, registry.EXPAND_SZ)

			if got, err := env.HasPathFolder(tc.dir); err != nil || got != tc.want {
				t.Errorf("HasPathFolder(%q) = %v, %v, want %v, nil", tc.dir, got, err, tc.want)
			}
		})
	}
}
