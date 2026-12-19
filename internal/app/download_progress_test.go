package app_test

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/app"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
)

// A showing is one time that the line of progress shows and goes: each text
// that it rewrote in place, and then the erase, which covers the last text
// with spaces. A text is the bar, the percentage, and the megabytes received
// and those of the file.
var (
	showing    = regexp.MustCompile(`(?:\r  [█░]{52}  \d+ %  \d+\.\d of \d+\.\d MB *)+\r +\r`)
	shownText  = regexp.MustCompile(`\r  ([█░]{52}  \d+ %  \d+\.\d of \d+\.\d MB) *`)
	percentage = regexp.MustCompile(`  (\d+) %  `)
)

// onTerminal returns the machine with stderr a terminal.
func (m machine) onTerminal() machine {
	m.stderrTerminal = true

	return m
}

// together runs phpv args with stdout and stderr in one buffer, as one
// terminal shows them in the order they were written, and returns that
// buffer with the exit code.
func (m machine) together(args ...string) (string, int) {
	var screen bytes.Buffer

	deps := m.deps(args)
	deps.Stdout, deps.Stderr = &screen, &screen
	code := app.Run(deps)

	return screen.String(), code
}

// showings returns the percentages that each showing of the line of
// progress in screen reached, in order.
func showings(t *testing.T, screen string) [][]int {
	t.Helper()

	var all [][]int

	for _, one := range showing.FindAllString(screen, -1) {
		var reached []int

		for _, text := range shownText.FindAllStringSubmatch(one, -1) {
			number, err := strconv.Atoi(percentage.FindStringSubmatch(text[1])[1])
			if err != nil {
				t.Fatalf("the percentage of %q: %v", text[1], err)
			}

			reached = append(reached, number)
		}

		all = append(all, reached)
	}

	return all
}

// withoutProgress returns screen with each showing of the line replaced by
// <progress>, so what stays is what a log would hold.
func withoutProgress(screen string) string {
	return showing.ReplaceAllString(screen, "<progress>")
}

// assertWholeFile fails unless reached counts a file up to all of it.
func assertWholeFile(t *testing.T, reached []int) {
	t.Helper()

	if len(reached) == 0 || !slices.IsSorted(reached) || reached[len(reached)-1] != 100 {
		t.Errorf("a download showed the percentages %v, want them to count up to 100", reached)
	}
}

func TestInstall_ShowsTheDownloadAsOneLineThatIsGoneBeforeTheNextLine(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "")
	m, _ := newMachine(t, nil).serve(t, build)

	screen, code := m.onTerminal().together("install", "8.5")

	want := "\n  INFO  Installing PHP 8.5.13 for Windows x64.\n<progress>\n  Download the zip"
	lines := withoutProgress(screen)

	if code != 0 || !strings.HasPrefix(lines, want) || strings.Contains(lines, "\r") || !strings.Contains(lines, "DONE  PHP 8.5.13 installed.") {
		t.Fatalf("phpv install 8.5 on a terminal = exit %d and %q, want exit 0, the line of progress gone before the step of the download, and the end of the install after %q", code, screen, want)
	}

	shown := showings(t, screen)
	if len(shown) != 1 {
		t.Fatalf("phpv install 8.5 showed the line of progress %d times, want once: %q", len(shown), screen)
	}

	assertWholeFile(t, shown[0])
}

func TestInstall_ShowsNoProgressWithJSONOrWithoutATerminalOnStderr(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name       string
		terminal   bool
		args       []string
		wantStdout string
	}{
		{
			name:       "stderr_is_no_terminal",
			args:       []string{"install", "8.5"},
			wantStdout: "DONE  PHP 8.5.13 installed.\n",
		},
		{name: "json_on_a_terminal", terminal: true, args: []string{"install", "8.5", "--json"}, wantStdout: `"patch": "8.5.13"`},
		{name: "json_and_no_terminal", args: []string{"install", "8.5", "--json"}, wantStdout: `"patch": "8.5.13"`},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			m, _ := newMachine(t, nil).serve(t, fakeBuild(t, "8.5.13", ""))
			m.stderrTerminal = tc.terminal

			got := m.run(tc.args...)
			if got.code != 0 || got.stderr != "" || !strings.Contains(got.stdout, tc.wantStdout) || strings.Contains(got.stdout, "\r") {
				t.Errorf("phpv %v = exit %d, stdout %q, stderr %q, want exit 0, stdout with %q and no carriage return, nothing on stderr",
					tc.args, got.code, got.stdout, got.stderr, tc.wantStdout)
			}
		})
	}
}

func TestUpdate_EachDownloadShowsAndErasesItsOwnLine(t *testing.T) {
	t.Parallel()

	m, _, _ := outdatedMachine(t)

	screen, code := m.onTerminal().together("update")

	// The versions update oldest first, and each line of a version comes
	// after the progress of its own download.
	order := regexp.MustCompile(`(?s)^\n  INFO  Looking for new patches\.\n<progress>\n  PHP 8\.4 [. ]*8\.4\.15 → 8\.4\.16 UPDATED\n<progress>  PHP 8\.5 `)
	lines := withoutProgress(screen)

	if code != 0 || !order.MatchString(lines) || strings.Contains(lines, "\r") {
		t.Fatalf("phpv update on a terminal = exit %d and %q, want exit 0, the line of each download gone before the next line, and no other carriage return", code, screen)
	}

	shown := showings(t, screen)
	if len(shown) != 2 {
		t.Fatalf("phpv update of two versions showed the line of progress %d times, want twice: %q", len(shown), screen)
	}

	for _, reached := range shown {
		assertWholeFile(t, reached)
	}

	// The second file counts from its own first bytes, not from the end of
	// the first.
	if shown[1][0] == 100 {
		t.Errorf("the second download of phpv update started at 100%%: %v", shown)
	}
}

func TestInstall_ASourceThatFailsHalfWayStartsEachAttemptAtZeroAndLeavesTheWarningOnAFreshLine(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "")
	m, server := newMachine(t, nil).serve(t, build)
	mirror := phpbuildtest.NewMirror(t, build)
	m.mirrors = []phpbuild.Mirror{{BaseURL: mirror.PerMinorURL, PerMinor: true}}

	// The build is not in releases/archives/, so its second source fails
	// with no body at all, and the third, a mirror, serves it whole.
	server.Fail(build.Path(), phpbuildtest.CutBody)

	official, archive, copied := server.URL+build.Path(), server.URL+"releases/archives/"+build.File(), mirror.PerMinorURL+"php8.5/"+build.File()
	screen, code := m.onTerminal().together("install", "8.5")

	cut, _, found := strings.Cut(screen, "\n  WARNING  Could not download from")
	if !found {
		t.Fatalf("phpv install 8.5 with a cut download = exit %d and %q, want the warning that %s failed", code, screen, official)
	}

	attempts := assertAttemptsStartAtZero(t, cut)

	// Each warning starts on a fresh line, after the line of progress is gone.
	lines := withoutProgress(screen)
	prefix := "\n  INFO  Installing PHP 8.5.13 for Windows x64.\n" + strings.Repeat("<progress>", attempts) + "\n  WARNING  Could not download from"

	if code != 0 || !strings.HasPrefix(lines, prefix) || strings.Contains(lines, "\r") {
		t.Errorf("phpv install 8.5 with a cut first source = exit %d and %q, want exit 0 and %q at its start, with no carriage return left", code, lines, prefix)
	}

	read := consoletest.Collapsed(lines)
	for _, line := range []string{
		"WARNING Could not download from " + official + ". Trying " + archive + ".",
		"WARNING Could not download from " + archive + ". Trying " + copied + ".",
		"Download the zip",
	} {
		if !strings.Contains(read, line) {
			t.Errorf("phpv install 8.5 with a cut first source printed %q, want %q", read, line)
		}
	}

	// The last showing is the one of the mirror, which sends the whole file.
	if shown := showings(t, screen); len(shown) > 0 {
		assertWholeFile(t, shown[len(shown)-1])
	}
}

// assertAttemptsStartAtZero fails unless the screen of a download that was cut
// shows the line of progress once for each attempt, at least two, and none
// of them past half of the file. It returns how many attempts it showed.
func assertAttemptsStartAtZero(t *testing.T, screen string) int {
	t.Helper()

	attempts := showings(t, screen)
	if len(attempts) < 2 {
		t.Errorf("the cut download showed its line %d times, want one for each attempt, at least two: %q", len(attempts), screen)
	}

	for _, reached := range attempts {
		// The server sends half of the file under all of its length: an
		// attempt that counted from the end of the one before would pass it.
		if reached[len(reached)-1] > 50 {
			t.Errorf("an attempt at the cut download reached %v%%, want at most 50: every attempt counts from zero", reached[len(reached)-1])
		}
	}

	return len(attempts)
}

func TestInstall_ADownloadThatFailsLeavesNoLineBehindTheError(t *testing.T) {
	t.Parallel()

	build := fakeBuild(t, "8.5.13", "")
	m, server := newMachine(t, nil).serve(t, build)
	server.Fail(build.Path(), phpbuildtest.CutBody)

	screen, code := m.onTerminal().together("install", "8.5")
	lines := withoutProgress(screen)

	if code != 1 || strings.Contains(lines, "\r") || !strings.Contains(lines, "\n\n  ERROR  Could not download") {
		t.Errorf("phpv install 8.5 of a download that fails = exit %d and %q, want exit 1, the error on a fresh line and no carriage return left", code, screen)
	}

	if len(showings(t, screen)) == 0 {
		t.Errorf("phpv install 8.5 of a download that fails showed no line of progress: %q", screen)
	}
}

func TestComposerInstall_ShowsTheProgressOfItsDownload(t *testing.T) {
	t.Parallel()

	m, _ := composerMachine(t)

	screen, code := m.onTerminal().together("install", "composer")

	want := "INFO Installing Composer. <progress> Download composer.phar 2.11.4 0.0 MB in 100 ms DONE Check its SHA-256 checksum DONE DONE Composer 2.11.4 installed: composer works now."
	if got := consoletest.Collapsed(withoutProgress(screen)); code != 0 || got != want || len(showings(t, screen)) != 1 {
		t.Errorf("phpv install composer on a terminal = exit %d and %q, want exit 0 and %q, with one line of progress", code, got, want)
	}
}

func TestSelfUpdate_ShowsTheProgressOfItsDownload(t *testing.T) {
	t.Parallel()

	m, _, _ := releaseMachine(t, "v0.1.0", "v0.1.1")

	screen, code := m.onTerminal().together("self-update")

	want := "<progress> Download phpv v0.1.1 0.0 MB in 100 ms DONE DONE phpv updated from v0.1.0 to v0.1.1."
	if got := consoletest.Collapsed(withoutProgress(screen)); code != 0 || got != want || len(showings(t, screen)) != 1 {
		t.Errorf("phpv self-update on a terminal = exit %d and %q, want exit 0 and %q, with one line of progress", code, got, want)
	}
}
