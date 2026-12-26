package project

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

// lackingProject asks for an extension of each source, and for imap, which
// only the 8.4 of lackingMachine has.
func lackingProject() string {
	return composerWith("acme/shop", "^8.2", "Redis", "pcntl", "noexiste", "imap")
}

// lackingMachine is a machine whose active 8.5 lacks what lackingProject asks
// for.
func lackingMachine(t *testing.T) machine {
	t.Helper()

	return newMachine(t, "8.5", map[string]build{
		"8.4": {patch: "8.4.9", dlls: []string{"imap"}},
		"8.5": {patch: "8.5.13"},
	})
}

func TestSync_SaysWhereAnExtensionThatPHPLacksComesFrom(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		args []string
		// want are what phpv sync prints, and hidden what it must not.
		want   []string
		hidden []string
	}{
		{
			name: "in_no_installed_version",
			args: []string{"sync", "--yes"},
			want: []string{
				"redis does not come in the PHP builds for Windows.",
				"Its DLL is downloaded from PECL and goes in the ext folder of PHP 8.4 and 8.5.",
				"pcntl does not exist on Windows.",
				"phpv does not know the extension noexiste: check its name.",
				"imap does not come in the builds of PHP 8.5 for Windows.",
			},
			hidden: []string{"imap does not come in the PHP builds"},
		},
		{
			name:   "in_another_installed_version",
			args:   []string{"sync", "--yes", "--php", "8.5"},
			want:   []string{"imap does not come in the builds of PHP 8.5 for Windows."},
			hidden: []string{"imap does not come in the PHP builds"},
		},
		{
			name: "in_the_table",
			args: []string{"sync", "--dry-run"},
			want: []string{"is in PECL", "not on Windows", "unknown"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := lackingMachine(t).run(t, english(), projectIn(t, "shop", lackingProject(), ""), tc.args...)
			said := consoletest.Collapsed(consoletest.Shown(got.stdout))

			for _, want := range tc.want {
				if !strings.Contains(said, want) {
					t.Errorf("phpv %v showed:\n%s\nwant %q", tc.args, said, want)
				}
			}

			for _, hidden := range tc.hidden {
				if strings.Contains(said, hidden) {
					t.Errorf("phpv %v showed:\n%s\nwant no %q", tc.args, said, hidden)
				}
			}
		})
	}
}

func TestSync_PrintsWhereAnExtensionThatPHPLacksComesFromInItsDocument(t *testing.T) {
	t.Parallel()

	missing := func(name, source, url string) any {
		return map[string]any{"name": name, "versions": []any{"8.4", "8.5"}, "source": source, "url": url}
	}
	want := []any{
		map[string]any{
			"name": "imap", "versions": []any{"8.5"}, "source": "pecl",
			"url": "https://downloads.php.net/~windows/pecl/releases/imap/",
		},
		missing("noexiste", "unknown", ""),
		missing("pcntl", "not_on_windows", ""),
		missing("redis", "pecl", "https://downloads.php.net/~windows/pecl/releases/redis/"),
	}

	got := lackingMachine(t).run(t, english(), projectIn(t, "shop", lackingProject(), ""), "sync", "--yes", "--json")
	if diff := cmp.Diff(want, decoded(t, got)["needs_pecl"]); diff != "" {
		t.Errorf("needs_pecl of the document (-want +got):\n%s", diff)
	}
}
