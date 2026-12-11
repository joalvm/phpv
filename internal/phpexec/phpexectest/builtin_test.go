package phpexectest

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildIn_MakesOneFakePHPListModulesThatAnotherLacks(t *testing.T) {
	t.Parallel()

	fake := Build(t)
	plain, holder := t.TempDir(), t.TempDir()

	for _, folder := range []string{plain, holder} {
		if err := os.Link(fake, filepath.Join(folder, filepath.Base(fake))); err != nil {
			t.Fatalf("link the fake PHP into %s: %v", folder, err)
		}
	}

	BuildIn(t, holder, "redis", "Zend Foo")

	listed := func(folder string) string {
		out, err := exec.CommandContext(t.Context(), filepath.Join(folder, filepath.Base(fake)), "-n", "-m").Output()
		if err != nil {
			t.Fatalf("php -n -m in %s: %v", folder, err)
		}

		return string(out)
	}

	for _, module := range []string{"redis", "Zend Foo"} {
		if got := listed(holder); !strings.Contains(got, "\n"+module+"\n") {
			t.Errorf("php -n -m after BuildIn(%q) = %q, want it to list %s", module, got, module)
		}

		if got := listed(plain); strings.Contains(got, "\n"+module+"\n") {
			t.Errorf("php -n -m of a fake with no BuildIn = %q, want it without %s", got, module)
		}
	}
}

func TestLeaveOut_MakesOneFakePHPLackAModuleThatAnotherHas(t *testing.T) {
	t.Parallel()

	fake := Build(t)
	plain, lacking := t.TempDir(), t.TempDir()

	for _, folder := range []string{plain, lacking} {
		if err := os.Link(fake, filepath.Join(folder, filepath.Base(fake))); err != nil {
			t.Fatalf("link the fake PHP into %s: %v", folder, err)
		}
	}

	LeaveOut(t, lacking, "Zend OPcache")

	listed := func(folder string) string {
		out, err := exec.CommandContext(t.Context(), filepath.Join(folder, filepath.Base(fake)), "-n", "-m").Output()
		if err != nil {
			t.Fatalf("php -n -m in %s: %v", folder, err)
		}

		return string(out)
	}

	if got := listed(plain); !strings.Contains(got, "\nZend OPcache\n") {
		t.Errorf("php -n -m of a fake with no LeaveOut = %q, want it to list Zend OPcache", got)
	}

	if got := listed(lacking); strings.Contains(got, "OPcache") || !strings.Contains(got, "\nCore\n") {
		t.Errorf("php -n -m after LeaveOut(Zend OPcache) = %q, want it without Zend OPcache and with Core", got)
	}
}
