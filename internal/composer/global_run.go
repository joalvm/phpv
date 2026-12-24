package composer

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/joalvm/phpv/internal/phpexec"
)

// globalColumns makes Composer print each message on one line: it wraps a
// text at the width of the terminal, also in the middle of a word.
const globalColumns = "COLUMNS=4096"

// maxReasonLines is the most lines of a failure that phpv tells.
const maxReasonLines = 4

// exceptionHeader matches the line that Composer prints over the text of an
// error that stops it.
var exceptionHeader = regexp.MustCompile(`^In .+ line [0-9]+:$`)

// globalCommand is one run of composer global.
type globalCommand struct {
	// action is what the run is for, and pkg the package that it is about, or
	// "" for all of them.
	action globalAction
	pkg    string

	// args is what a user types after composer global to do the same, and
	// quiet holds the flags that only phpv adds.
	args  []string
	quiet []string
}

// argv returns the arguments of PHP for the composer.phar at phar.
func (c globalCommand) argv(phar string) []string {
	return slices.Concat([]string{phar, "global"}, c.args, c.quiet, []string{"--no-interaction", "--no-ansi"})
}

// failed returns the error of a run that ended with code after it said
// lines.
func (c globalCommand) failed(code int, lines []string) *GlobalError {
	said := failureReason(lines)
	if len(said) == 0 {
		return c.refused(ownReason(fmt.Sprintf("exit code %d", code), "composer.global_exit_code", code))
	}

	return c.refused(reason{words: strings.Join(said, "; ")})
}

// refused returns the error of c for why.
func (c globalCommand) refused(why reason) *GlobalError {
	return &GlobalError{action: c.action, pkg: c.pkg, command: "composer global " + strings.Join(c.args, " "), reason: why}
}

// runGlobal runs c with the PHP of the active version and the environment of
// the launcher, with no input, and returns what Composer printed on stdout.
// It takes no lock, as the launcher does. say, when not nil, gets each line of
// both streams as Composer prints it, without the characters that cannot be
// printed and without the empty ones, one call at a time.
//
// Its errors are those of Launch. A Composer that ends with a code other than
// 0 is a *GlobalError.
func (s *Service) runGlobal(ctx context.Context, c globalCommand, say func(string)) (string, error) {
	exe, phar, err := s.launchFiles()
	if err != nil {
		return "", err
	}

	var stdout bytes.Buffer

	said := &heard{say: say}
	out, errs := &lineWriter{hear: said.add}, &lineWriter{hear: said.add}

	// The folder of php.exe, not the one that phpv was started in, which may
	// be a project with a DLL of its own.
	php := phpexec.NewWithEnviron(exe, s.globalEnviron).WithDir(filepath.Dir(exe))
	code, err := php.Attach(ctx, c.argv(phar), phpexec.Streams{Stdout: io.MultiWriter(&stdout, out), Stderr: errs})

	out.flush()
	errs.flush()

	if ctxErr := ctx.Err(); ctxErr != nil {
		return "", fmt.Errorf("run composer global: %w", ctxErr)
	}

	if err != nil {
		return "", &phpFailedError{exe: exe, err: err}
	}

	if code != 0 {
		return "", c.failed(code, said.lines)
	}

	return stdout.String(), nil
}

// globalEnviron returns the environment of a run of composer global.
func (s *Service) globalEnviron() []string {
	return append(s.launchEnviron(), globalColumns)
}

// heard keeps the lines that Composer says on both of its streams.
type heard struct {
	mu    sync.Mutex
	say   func(string)
	lines []string
}

// add keeps the line raw and hands it on, unless nothing of it can be read.
func (h *heard) add(raw string) {
	line := strings.TrimRight(printable(raw), " ")
	if line == "" {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	h.lines = append(h.lines, line)

	if h.say != nil {
		h.say(line)
	}
}

// lineWriter hands each whole line of a stream to hear.
type lineWriter struct {
	hear func(string)
	rest []byte
}

// Write keeps the start of a line that has not ended yet.
func (w *lineWriter) Write(p []byte) (int, error) {
	w.rest = append(w.rest, p...)

	for {
		line, rest, found := bytes.Cut(w.rest, []byte("\n"))
		if !found {
			return len(p), nil
		}

		w.hear(string(line))
		w.rest = rest
	}
}

// flush hands on a last line with no line end.
func (w *lineWriter) flush() {
	w.hear(string(w.rest))
	w.rest = nil
}

// failureReason returns why Composer failed, from the lines that it said: the
// text of its error, or the causes of the requirements that it could not
// resolve, or else its last line. They are no more than maxReasonLines.
func failureReason(lines []string) []string {
	reason := exceptionText(lines)
	if len(reason) == 0 {
		reason = problemCauses(lines)
	}

	if len(reason) == 0 && len(lines) > 0 {
		reason = []string{strings.TrimSpace(lines[len(lines)-1])}
	}

	return reason[:min(len(reason), maxReasonLines)]
}

// exceptionText returns the indented lines under the header of an error of
// Composer, without their indent.
func exceptionText(lines []string) []string {
	start := slices.IndexFunc(lines, exceptionHeader.MatchString)
	if start < 0 {
		return nil
	}

	var text []string

	for _, line := range lines[start+1:] {
		if !strings.HasPrefix(line, " ") {
			break
		}

		text = append(text, strings.TrimSpace(line))
	}

	return text
}

// problemCauses returns the causes that Composer lists under its problems,
// without their bullet. The advice that follows them holds lists too, so it
// stops at the first line that is neither a cause nor another problem.
func problemCauses(lines []string) []string {
	start := slices.IndexFunc(lines, func(line string) bool { return strings.TrimSpace(line) == "Problem 1" })
	if start < 0 {
		return nil
	}

	var causes []string

	for _, line := range lines[start+1:] {
		line = strings.TrimSpace(line)

		cause, isCause := strings.CutPrefix(line, "- ")
		if isCause {
			causes = append(causes, cause)
		}

		if !isCause && !strings.HasPrefix(line, "Problem ") {
			break
		}
	}

	return causes
}
