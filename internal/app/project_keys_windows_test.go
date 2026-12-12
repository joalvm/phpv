package app_test

import (
	"strings"
	"testing"
)

func TestDoctor_SkipsAProjectKeyThatIsNoExtensionName(t *testing.T) {
	t.Parallel()

	// The project needs json, which PHP loads, and mbstring, whose DLL the
	// build has and PHP does not load, so the doctor has a problem to word.
	hostile := withProject(t, healthyDoctor(t),
		`{"require": {"ext-json": "*", "ext-mbstring": "*", "ext-x\u001b]0;OWNED\u0007\u001b[31mRED": "*"}}`, "mbstring")
	hostile.writeProject(t, map[string]string{"composer.lock": `{"platform": {"ext-ctype": "*", "ext-a\u001b[2Jb": "*"}}`})

	clean := withProject(t, healthyDoctor(t), `{"require": {"ext-json": "*", "ext-mbstring": "*"}}`, "mbstring")
	clean.writeProject(t, map[string]string{"composer.lock": `{"platform": {"ext-ctype": "*"}}`})

	for _, args := range [][]string{{"doctor"}, {"doctor", "--json"}} {
		got := hostile.run(args...)
		want := clean.run(args...)

		if got.code != 1 || got.stderr != "" || hostile.withoutTemp(got.stdout) != clean.withoutTemp(want.stdout) || got.code != want.code {
			t.Errorf("phpv %v with keys that are no extension name = %+v, want what a project without them prints: %+v", args, got, want)
		}

		if !strings.Contains(got.stdout, "mbstring") {
			t.Errorf("phpv %v = %q, want it to name mbstring, which the project needs", args, got.stdout)
		}

		assertNoControlCharacter(t, args, got)
	}
}
