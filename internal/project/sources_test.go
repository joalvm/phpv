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
		code int
		// want are what phpv sync prints, and hidden what it must not.
		want   []string
		hidden []string
	}{
		{
			name: "after_a_run",
			args: []string{"sync", "--yes"},
			want: []string{
				"redis does not come in the PHP builds for Windows.",
				"Its DLL is downloaded from PECL and goes in the ext folder of PHP 8.5:" +
					" https://downloads.php.net/~windows/pecl/releases/redis/",
				"pcntl does not exist on Windows.",
				"phpv does not know the extension noexiste: check its name.",
				"imap does not come in the builds of PHP 8.5 for Windows.",
			},
			hidden: []string{"imap does not come in the PHP builds"},
		},
		{
			name: "in_a_check",
			args: []string{"sync", "--check"},
			code: 1,
			want: []string{
				"imap missing composer.json", "noexiste unknown composer.json", "pcntl not on Windows composer.json",
				"redis missing composer.json", "imap and redis come from PECL.",
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := lackingMachine(t).run(t, english(), projectIn(t, "shop", lackingProject(), ""), tc.args...)
			said := consoletest.Collapsed(consoletest.Shown(got.stdout + got.stderr))

			if got.code != tc.code {
				t.Errorf("phpv %v exit code = %d, want %d", tc.args, got.code, tc.code)
			}

			assertHoldsOnly(t, said, tc.want, tc.hidden)
		})
	}
}

// assertHoldsOnly fails the test unless said holds every one of want and none
// of hidden.
func assertHoldsOnly(t *testing.T, said string, want, hidden []string) {
	t.Helper()

	for _, line := range want {
		if !strings.Contains(said, line) {
			t.Errorf("phpv sync showed:\n%s\nwant %q", said, line)
		}
	}

	for _, line := range hidden {
		if strings.Contains(said, line) {
			t.Errorf("phpv sync showed:\n%s\nwant no %q", said, line)
		}
	}
}

func TestSync_PrintsWhereAnExtensionThatPHPLacksComesFromInItsDocument(t *testing.T) {
	t.Parallel()

	missing := func(name, source, url string) any {
		return map[string]any{"name": name, "versions": []any{"8.5"}, "source": source, "url": url}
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
