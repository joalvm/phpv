package doctor

import (
	"testing"

	"github.com/joalvm/phpv/internal/phpexec/phpexectest"
)

// pathCheck returns the result of the PATH check id, php_in_path or
// composer_in_path, and runs no other check. The php.exe of a PATH test is
// a text file, which the PHP checks would start: on Windows Server 2025,
// three or more text files started as programs at once make kernel32
// fail fast, and the whole test binary dies with 0xc0000409.
func pathCheck(t *testing.T, s *Service, id string) Result {
	t.Helper()

	switch id {
	case "php_in_path":
		return s.phpInPath()
	case "composer_in_path":
		return s.composerInPath()
	}

	t.Fatalf("no PATH check %q", id)

	return Result{}
}

// withPath returns the fixture whose terminal has the PATH path and no
// other variable.
func (f fixture) withPath(path string) fixture {
	env := map[string]string{"PATH": path}
	f.env = env
	f.options.Getenv = func(name string) string { return env[name] }

	return f
}

// withEnviron returns the fixture whose PHP starts with the variables vars,
// each as name=value, besides one that keeps the environment from being empty.
func (f fixture) withEnviron(vars ...string) fixture {
	environ := append([]string{"PHPV_TESTING=1"}, vars...)
	f.options.Environ = func() []string { return environ }

	return f
}

func TestRun_StartsPHPOnceForBothChecksThatReadIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		refuses bool
	}{
		{name: "a_php_that_starts"},
		{name: "a_php_that_does_not_start", refuses: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newFixture(t)
			dir := projectFake(t, f, []string{"json"})
			runs := phpexectest.WatchRuns(t, dir)

			if tc.refuses {
				phpexectest.Refuse(t, dir, 1, "VCRUNTIME140.dll was not found")
			}

			report := f.service().Run(t.Context())

			if got := runs(); len(got) != 1 {
				t.Errorf("Run started PHP %d times: %q; want once, for php_ini_read and project_extensions together", len(got), got)
			}

			for _, id := range []string{"php_ini_read", "project_extensions"} {
				got := result(t, report, id)
				if got.Err != nil || got.Status == StatusSkipped || tc.refuses != (got.Message.Key == "doctor.php_not_starting") {
					t.Errorf("%s = %+v, want a verdict that comes from the one start of PHP: not starting is %v", id, got, tc.refuses)
				}
			}
		})
	}
}

func TestRun_StartsPHPOnceWhenOnlyPhpIniReadReadsIt(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	dir := f.activateFake(t, "8.5")
	runs := phpexectest.WatchRuns(t, dir)

	report := f.service().Run(t.Context())

	// php_ini_read starts PHP, and project_extensions has no project to
	// read: the second never starts it again.
	if got := runs(); len(got) != 1 || result(t, report, "project_extensions").Status != StatusSkipped {
		t.Errorf("Run of a folder with no project started PHP %d times: %q; want once, for php_ini_read only", len(got), got)
	}
}
