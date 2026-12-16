package platformtest

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

// consoleWait bounds every wait of a PseudoConsole. A wait runs out only when
// the program never writes what the test expects, which fails the test.
const consoleWait = 60 * time.Second

// What a pseudo console asks of its terminal when it opens, and the answer of
// one that knows color. Without it, the console of Windows 11 waits before it
// shows anything.
const (
	askAttributes    = "\x1b[c"
	answerAttributes = "\x1b[?62;22c"
)

// PseudoConsole is a program that runs in a console of Windows with no
// window: it gets a real console, as in a terminal, and the test reads what
// that terminal would get and types on it.
type PseudoConsole struct {
	tb      testing.TB
	console windows.Handle
	process windows.Handle
	keys    *os.File
	closed  chan struct{}

	mu      sync.Mutex
	written strings.Builder
	seen    int
	more    chan struct{}
}

// StartInConsole starts program, which no one started, in a PseudoConsole of
// columns by rows, which ends with the test. It takes the path, the arguments,
// the folder and the environment of program, and nothing else.
func StartInConsole(tb testing.TB, program *exec.Cmd, columns, rows int16) *PseudoConsole {
	tb.Helper()

	var typed, keys, shown, output windows.Handle

	must(tb, windows.CreatePipe(&typed, &keys, nil, 0), "create the pipe of the keys")
	must(tb, windows.CreatePipe(&shown, &output, nil, 0), "create the pipe of the output")

	p := &PseudoConsole{
		tb:     tb,
		keys:   os.NewFile(uintptr(keys), "keys"),
		closed: make(chan struct{}),
		more:   make(chan struct{}),
	}

	must(tb, windows.CreatePseudoConsole(windows.Coord{X: columns, Y: rows}, typed, output, 0, &p.console), "create the pseudo console")

	p.process = startProcess(tb, program, p.console)

	// The console has its own handles of these ends.
	must(tb, errors.Join(windows.CloseHandle(typed), windows.CloseHandle(output)), "close the ends of the console")

	go p.read(os.NewFile(uintptr(shown), "output"))

	tb.Cleanup(p.close)

	return p
}

// startProcess starts program on console, and returns its handle.
func startProcess(tb testing.TB, program *exec.Cmd, console windows.Handle) windows.Handle {
	tb.Helper()

	attributes, err := windows.NewProcThreadAttributeList(1)
	must(tb, err, "prepare the attributes of the process")

	defer attributes.Delete()

	// The value of this attribute is the handle itself, not a pointer to it.
	must(tb, attributes.Update(windows.PROC_THREAD_ATTRIBUTE_PSEUDOCONSOLE, *(*unsafe.Pointer)(unsafe.Pointer(&console)), unsafe.Sizeof(console)),
		"give the process its console")

	line, err := windows.UTF16PtrFromString(windows.ComposeCommandLine(program.Args))
	must(tb, err, "write the command line")

	dir, err := windows.UTF16PtrFromString(program.Dir)
	must(tb, err, "write the folder")

	// Environ keeps the last value of a variable that is there twice, as the
	// PHPV_HOME of a test after the one of the user. Windows would take the first.
	env := utf16.Encode([]rune(strings.Join(program.Environ(), "\x00") + "\x00\x00"))

	// No standard handle: the program must not get the ones of the test.
	startup := &windows.StartupInfoEx{ProcThreadAttributeList: attributes.List()}
	startup.Cb = uint32(unsafe.Sizeof(*startup))
	startup.Flags = windows.STARTF_USESTDHANDLES

	var process windows.ProcessInformation

	must(tb, windows.CreateProcess(nil, line, nil, nil, false,
		windows.EXTENDED_STARTUPINFO_PRESENT|windows.CREATE_UNICODE_ENVIRONMENT, &env[0], dir, &startup.StartupInfo, &process), "start "+program.Path)
	must(tb, windows.CloseHandle(process.Thread), "close the thread of the process")

	return process.Process
}

// read keeps what the console writes, until it closes, and answers what it
// asks of its terminal.
func (p *PseudoConsole) read(output io.ReadCloser) {
	defer close(p.closed)
	defer func() { _ = output.Close() }()

	buffer := make([]byte, 4096)

	for {
		n, err := output.Read(buffer)
		if err != nil {
			return
		}

		if strings.Contains(string(buffer[:n]), askAttributes) {
			_, _ = p.keys.WriteString(answerAttributes)
		}

		p.mu.Lock()
		p.written.Write(buffer[:n])
		close(p.more)
		p.more = make(chan struct{})
		p.mu.Unlock()
	}
}

// WaitFor waits until the program writes text after what the last WaitFor
// found. A console moves its cursor over an empty space instead of writing it,
// so text is one word.
func (p *PseudoConsole) WaitFor(text string) {
	p.tb.Helper()

	deadline := time.After(consoleWait)

	for {
		p.mu.Lock()
		at := strings.Index(p.written.String()[p.seen:], text)
		more := p.more

		if at >= 0 {
			p.seen += at + len(text)
		}
		p.mu.Unlock()

		if at >= 0 {
			return
		}

		select {
		case <-more:
		case <-deadline:
			p.tb.Fatalf("the program never wrote %q after what it had written:\n%q", text, p.Written())
		}
	}
}

// Written returns everything that the console wrote so far, its sequences
// included.
func (p *PseudoConsole) Written() string {
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.written.String()
}

// Type types keys, as the bytes that a terminal sends for them.
func (p *PseudoConsole) Type(keys string) {
	p.tb.Helper()

	_, err := p.keys.WriteString(keys)
	must(p.tb, err, "type on the console")
}

// Resize gives the window another size.
func (p *PseudoConsole) Resize(columns, rows int16) {
	p.tb.Helper()

	must(p.tb, windows.ResizePseudoConsole(p.console, windows.Coord{X: columns, Y: rows}), "resize the console")
}

// ExitCode waits until the program ends, and returns its exit code.
func (p *PseudoConsole) ExitCode() int {
	p.tb.Helper()

	state, err := windows.WaitForSingleObject(p.process, uint32(consoleWait.Milliseconds()))
	if err != nil || state != windows.WAIT_OBJECT_0 {
		p.tb.Fatalf("the program did not end (state %d, %v) after it wrote:\n%q", state, err, p.Written())
	}

	var code uint32

	must(p.tb, windows.GetExitCodeProcess(p.process, &code), "read the exit code")

	return int(code)
}

// close ends the program, if it still runs, and its console.
func (p *PseudoConsole) close() {
	// A program that ended already cannot be ended again.
	_ = windows.TerminateProcess(p.process, 1)
	_, _ = windows.WaitForSingleObject(p.process, uint32(consoleWait.Milliseconds()))
	_ = windows.CloseHandle(p.process)

	windows.ClosePseudoConsole(p.console)

	<-p.closed

	_ = p.keys.Close()
}

// must stops the test when err says that it could not do what.
func must(tb testing.TB, err error, what string) {
	tb.Helper()

	if err != nil {
		tb.Fatalf("%s: %v", what, err)
	}
}
