package app_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console/consoletest"
)

func TestGroups_ARefuseAWordThatIsNoCommandOfTheirs(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		env     map[string]string
		args    []string
		message string
		hint    string
	}{
		{
			name: "ext_in_english", args: []string{"ext", "enabel", "gd"},
			message: `Unknown command "enabel" in "phpv ext"`, hint: "Run phpv ext --help",
		},
		{
			name: "ini_in_english", args: []string{"ini", "sett", "memory_limit", "1G"},
			message: `Unknown command "sett" in "phpv ini"`, hint: "Run phpv ini --help",
		},
		{
			name: "ext_in_spanish", env: spanish(), args: []string{"ext", "enabel"},
			message: `Comando desconocido "enabel" en "phpv ext"`, hint: "Ejecuta phpv ext --help",
		},
		{
			name: "ini_in_spanish", env: spanish(), args: []string{"ini", "sett"},
			message: `Comando desconocido "sett" en "phpv ini"`, hint: "Ejecuta phpv ini --help",
		},
		{
			name: "after_a_flag", args: []string{"ext", "--php", "8.5", "enabel"},
			message: `Unknown command "enabel" in "phpv ext"`, hint: "Run phpv ext --help",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name+"_as_text", func(t *testing.T) {
			t.Parallel()

			got := runPhpv(t, tc.env, tc.args...)

			want := run{stderr: consoletest.ErrorBlock(tc.message, tc.hint), code: 2}
			if got != want {
				t.Errorf("phpv %s = exit %d, stdout %q, stderr %q, want exit 2, no stdout, stderr %q",
					strings.Join(tc.args, " "), got.code, got.stdout, got.stderr, want.stderr)
			}
		})

		t.Run(tc.name+"_as_json", func(t *testing.T) {
			t.Parallel()

			got := runPhpv(t, tc.env, append(tc.args, "--json")...)

			var document map[string]any
			if err := json.Unmarshal([]byte(got.stdout), &document); err != nil {
				t.Fatalf("phpv %s --json printed %q: %v", strings.Join(tc.args, " "), got.stdout, err)
			}

			want := map[string]any{"error": map[string]any{"code": "usage", "message": tc.message, "hint": tc.hint}}
			if diff := cmp.Diff(want, document); got.code != 2 || got.stderr != "" || diff != "" {
				t.Errorf("phpv %s --json = exit %d, stderr %q, want exit 2 and nothing on stderr; (-want +got):\n%s",
					strings.Join(tc.args, " "), got.code, got.stderr, diff)
			}
		})
	}
}

func TestGroups_PrintTheirHelpWhenNoWordFollows(t *testing.T) {
	t.Parallel()

	for _, group := range []string{"ext", "ini"} {
		alone := runPhpv(t, nil, group)
		asked := runPhpv(t, nil, group, "--help")

		if alone.code != 0 || alone.stderr != "" || alone.stdout == "" || alone != asked {
			t.Errorf("phpv %s = exit %d, stdout %q, stderr %q, want exit 0 and the help that phpv %s --help prints: %q",
				group, alone.code, alone.stdout, alone.stderr, group, asked.stdout)
		}
	}
}

func TestGroups_PrintTheirHelpInEnglish(t *testing.T) {
	t.Parallel()

	for _, group := range []string{"ext", "ini"} {
		t.Run(group, func(t *testing.T) {
			t.Parallel()

			got := runPhpv(t, nil, group, "--help")
			if got.code != 0 || got.stderr != "" {
				t.Errorf("phpv %s --help = exit %d, stderr %q, want exit 0 and nothing on stderr", group, got.code, got.stderr)
			}

			assertGolden(t, got.stdout)
		})
	}
}

func TestGroups_PrintTheirHelpInSpanish(t *testing.T) {
	t.Parallel()

	for _, group := range []string{"ext", "ini"} {
		t.Run(group, func(t *testing.T) {
			t.Parallel()

			got := runPhpv(t, spanish(), group, "--help")
			if got.code != 0 || got.stderr != "" {
				t.Errorf("phpv %s --help in Spanish = exit %d, stderr %q, want exit 0 and nothing on stderr", group, got.code, got.stderr)
			}

			assertGolden(t, got.stdout)
		})
	}
}
