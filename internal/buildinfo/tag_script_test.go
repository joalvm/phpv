package buildinfo

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// tagScript is the check of the tag that .goreleaser.yaml runs before a
// release builds anything, relative to this package.
const tagScript = "../../.github/scripts/check-tag.sh"

// runTagScript runs the check of the tag with a POSIX shell and returns
// its exit code and what it printed. It skips the test where no sh is
// installed.
func runTagScript(t *testing.T, tag, snapshot string) (code int, output string) {
	t.Helper()

	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh to run the check of the tag with")
	}

	// The sh of Windows splits its command line at a newline, so the tag
	// would reach the script as two arguments. Git refuses a newline in a
	// tag, and the Linux and macOS runs of CI still try it.
	if runtime.GOOS == "windows" && strings.Contains(tag, "\n") {
		t.Skip("the sh of Windows cannot take a newline in an argument")
	}

	if _, err := os.Stat(filepath.FromSlash(tagScript)); err != nil {
		t.Fatalf("the check of the tag: %v", err)
	}

	out, err := exec.CommandContext(t.Context(), sh, tagScript, tag, snapshot).CombinedOutput()
	if exit, ok := errors.AsType[*exec.ExitError](err); ok {
		return exit.ExitCode(), string(out)
	}

	if err != nil {
		t.Fatalf("run the check of the tag %q: %v", tag, err)
	}

	return 0, string(out)
}

func TestCheckTagScript_AgreesWithIsReleaseOnEveryTag(t *testing.T) {
	t.Parallel()

	for _, tc := range releaseCases() {
		t.Run("tag_"+nameOf(tc.version), func(t *testing.T) {
			t.Parallel()

			code, output := runTagScript(t, tc.version, "false")

			if accepted := code == 0; accepted != tc.want {
				t.Errorf("check-tag.sh %q false exited %d, want it to accept the tag: %t (IsRelease says %t)\n%s",
					tc.version, code, tc.want, IsRelease(tc.version), output)
			}

			if !tc.want && !strings.Contains(output, tc.version) {
				t.Errorf("check-tag.sh %q false printed %q, want the refusal to name the tag", tc.version, output)
			}
		})
	}
}

func TestCheckTagScript_AcceptsAnyTagOfASnapshot(t *testing.T) {
	t.Parallel()

	// A snapshot publishes nothing, and its tag is whatever the last one is.
	for _, tag := range []string{"v0.1.0-rc.1", "v0.1.0-SNAPSHOT", "", "(devel)"} {
		t.Run("tag_"+nameOf(tag), func(t *testing.T) {
			t.Parallel()

			if code, output := runTagScript(t, tag, "true"); code != 0 {
				t.Errorf("check-tag.sh %q true exited %d, want a snapshot to pass whatever the tag:\n%s", tag, code, output)
			}
		})
	}
}

func TestCheckTagScript_RefusesAnythingButTheTwoModes(t *testing.T) {
	t.Parallel()

	// A hook that passes the template of another version of GoReleaser
	// must stop the release, not publish a tag nobody checked.
	for _, mode := range []string{"", "yes", "TRUE", "1"} {
		t.Run("mode_"+nameOf(mode), func(t *testing.T) {
			t.Parallel()

			if code, output := runTagScript(t, "v0.1.0", mode); code == 0 {
				t.Errorf("check-tag.sh v0.1.0 %q exited 0, want it to refuse a mode that is neither true nor false:\n%s", mode, output)
			}
		})
	}
}

func TestGoreleaserConfig_RunsTheCheckOfTheTagBeforeItBuildsAnything(t *testing.T) {
	t.Parallel()

	config, err := os.ReadFile(filepath.FromSlash("../../.goreleaser.yaml"))
	if err != nil {
		t.Fatalf("read the config of GoReleaser: %v", err)
	}

	text := string(config)
	hook := `sh .github/scripts/check-tag.sh "{{ .Tag }}" "{{ .IsSnapshot }}"`

	// A hook of the build runs once the build has begun, and a later pipe
	// publishes: only a hook of the run stops a tag before all of them.
	before := strings.Index(text, "\nbefore:\n")
	built := strings.Index(text, "\nbuilds:\n")
	at := strings.Index(text, hook)

	if before < 0 || built < 0 || at < before || at > built {
		t.Errorf(".goreleaser.yaml runs %q at %d, want it under before:, at %d, ahead of builds:, at %d", hook, at, before, built)
	}
}
