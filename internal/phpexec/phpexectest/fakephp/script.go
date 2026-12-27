package main

import (
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"
)

// defaultPatience is how long a script waits for a file before it gives
// up: long enough for a slow machine, short enough that a test whose file
// never comes fails on its own and does not hang the suite.
const defaultPatience = 20 * time.Second

// pollEvery is how often a script that waits looks for its file.
const pollEvery = 2 * time.Millisecond

// session is one run of a script: where it prints, what it reads, and what
// PHP started with.
type session struct {
	inv    invocation
	proc   process
	cfg    config
	stdout io.Writer
	stderr io.Writer
}

// runScript starts as PHP starts, then runs the script file of inv. The
// script is a text file, one directive on each line, which tells the fake
// what to do in place of the code of a PHP file:
//
//	stdout <text>    prints text and a line end on stdout
//	stderr <text>    prints text and a line end on stderr
//	quoted <string>  prints the text of a quoted Go string on stderr, with
//	                 its indent, and a line end
//	args             prints each argument after the script on its own line
//	env <name>       prints name=value, or "name is not set"
//	setting <name>   prints the value of a setting, as PHP runs with it
//	stdin            copies stdin to stdout
//	wait <path>      waits until the file at path exists
//	exit <code>      ends with the exit code
//
// A blank line, a line that starts with # and the spaces around a line
// are skipped. A line the fake does not know is a fatal error, which
// exits with 255, the code of one in PHP.
func runScript(inv invocation, proc process, stdout, stderr io.Writer) int {
	var out, errs strings.Builder

	cfg := configure(inv, proc, &errs)
	report(cfg.startup(proc).messages, cfg, &out, &errs)

	if deliver(0, &out, &errs, stdout, stderr) != 0 {
		return 1
	}

	data, err := os.ReadFile(inv.file)
	if err != nil {
		return refuse(stderr, "Could not open input file: "+inv.file+"\n", 1)
	}

	s := session{inv: inv, proc: proc, cfg: cfg, stdout: stdout, stderr: stderr}

	line := 0

	for text := range strings.Lines(string(data)) {
		line++

		text = strings.TrimSpace(text)
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}

		verb, arg, _ := strings.Cut(text, " ")

		if code, done := s.do(line, verb, strings.TrimSpace(arg)); done {
			return code
		}
	}

	return 0
}

// refuse prints message on stderr and returns code, or 1 when stderr
// fails.
func refuse(stderr io.Writer, message string, code int) int {
	if _, err := io.WriteString(stderr, message); err != nil {
		return 1
	}

	return code
}

// do runs the directive verb of the given line with arg. It returns the
// exit code and true when the script ends there.
func (s session) do(line int, verb, arg string) (int, bool) {
	switch verb {
	case "stdout":
		return s.say(s.stdout, arg+"\n")
	case "stderr":
		return s.say(s.stderr, arg+"\n")
	case "quoted":
		return s.quoted(line, arg)
	case "args":
		return s.say(s.stdout, lines(s.inv.args))
	case "env":
		return s.say(s.stdout, s.environment(arg)+"\n")
	case "setting":
		return s.say(s.stdout, s.cfg.value(arg)+"\n")
	case "stdin":
		return s.copyStdin()
	case "wait":
		return s.wait(line, arg)
	case "exit":
		return s.leave(line, arg)
	}

	return refuse(s.stderr, fmt.Sprintf("fakephp: line %d: unknown directive %q\n", line, verb), 255), true
}

// quoted writes on stderr the text of the quoted string that arg holds, which
// keeps the spaces that a directive loses.
func (s session) quoted(line int, arg string) (int, bool) {
	text, err := strconv.Unquote(arg)
	if err != nil {
		return refuse(s.stderr, fmt.Sprintf("fakephp: line %d: quoted needs a quoted string, not %q\n", line, arg), 255), true
	}

	return s.say(s.stderr, text+"\n")
}

// say writes text to w. It ends the script with 1 when w fails.
func (s session) say(w io.Writer, text string) (int, bool) {
	if _, err := io.WriteString(w, text); err != nil {
		return 1, true
	}

	return 0, false
}

// lines returns each of items followed by a line end.
func lines(items []string) string {
	var text strings.Builder

	for _, item := range items {
		text.WriteString(item + "\n")
	}

	return text.String()
}

// environment returns the line that tells the value of the variable name.
func (s session) environment(name string) string {
	if s.proc.env != nil {
		if value, found := s.proc.env(name); found {
			return name + "=" + value
		}
	}

	return name + " is not set"
}

// copyStdin copies stdin to stdout, as a script that echoes what it reads
// does. It ends the script with 1 when a stream fails.
func (s session) copyStdin() (int, bool) {
	if s.proc.stdin == nil {
		return 0, false
	}

	if _, err := io.Copy(s.stdout, s.proc.stdin); err != nil {
		return 1, true
	}

	return 0, false
}

// wait blocks until the file at path exists, and ends the script with 1
// when it is not there after the patience of the process.
func (s session) wait(line int, path string) (int, bool) {
	patience := s.proc.patience
	if patience == 0 {
		patience = defaultPatience
	}

	deadline := time.Now().Add(patience)

	for {
		if _, err := os.Stat(path); err == nil {
			return 0, false
		}

		if time.Now().After(deadline) {
			return refuse(s.stderr, fmt.Sprintf("fakephp: line %d: gave up waiting for %s\n", line, path), 1), true
		}

		time.Sleep(pollEvery)
	}
}

// leave ends the script with the exit code that arg holds.
func (s session) leave(line int, arg string) (int, bool) {
	code, err := strconv.Atoi(arg)
	if err != nil {
		return refuse(s.stderr, fmt.Sprintf("fakephp: line %d: exit needs a number, not %q\n", line, arg), 255), true
	}

	return code, true
}
