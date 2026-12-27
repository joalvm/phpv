package screen

import (
	"context"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/doctor"
	"github.com/joalvm/phpv/internal/i18n"
)

// slowDoctor is a Doctor whose reads end when the test lets them, or when
// their context ends. Each read finds a machine whose PHP is "read N", N
// being the number of the read, so a screen shows which read it took.
type slowDoctor struct {
	reads   atomic.Int32
	started chan context.Context
	allow   chan struct{}
	ended   chan struct{}
}

// newSlowDoctor returns a slowDoctor that no read has used.
func newSlowDoctor() *slowDoctor {
	return &slowDoctor{
		started: make(chan context.Context, 8),
		allow:   make(chan struct{}),
		ended:   make(chan struct{}, 8),
	}
}

// Run tells the test that a read started, and ends it when the test allows it
// or when ctx ends.
func (s *slowDoctor) Run(ctx context.Context) doctor.Report {
	n := s.reads.Add(1)
	s.started <- ctx

	defer func() { s.ended <- struct{}{} }()

	select {
	case <-s.allow:
	case <-ctx.Done():
	}

	return readNumber(int(n))
}

// readNumber returns the report that the read number n finds.
func readNumber(n int) doctor.Report {
	report := soundReport()
	report.Checks[0].Datum = valueOf(fmt.Sprintf("read %d", n))

	return report
}

// countingDoctor returns a Doctor that finds readNumber of each read, and
// the count of its reads.
func countingDoctor() (doctorFunc, *atomic.Int32) {
	var reads atomic.Int32

	return func(context.Context) doctor.Report { return readNumber(int(reads.Add(1))) }, &reads
}

// readsShown returns the numbers of the reads whose report the screen shows.
func readsShown(m Model) []int {
	var numbers []int

	for n := 1; n <= 3; n++ {
		if strings.Contains(text(m), fmt.Sprintf("read %d", n)) {
			numbers = append(numbers, n)
		}
	}

	return numbers
}

// receive returns what ch gives, or fails the test when it gives nothing in
// time: the wait runs out only when the screen never does what the test
// expects.
func receive[T any](t *testing.T, ch <-chan T) T {
	t.Helper()

	select {
	case got := <-ch:
		return got
	case <-t.Context().Done():
		t.Fatal("the test ended while it waited")
	case <-time.After(testWait):
		t.Fatalf("nothing came in %s", testWait)
	}

	panic("unreachable")
}

// allow lets the read that waits end.
func allow(t *testing.T, s *slowDoctor) {
	t.Helper()

	select {
	case s.allow <- struct{}{}:
	case <-time.After(testWait):
		t.Fatal("no read waited to be allowed")
	}
}

// startedBy runs cmd in a goroutine, so a read that waits holds nothing, and
// returns the channel of the messages that it gives.
func startedBy(cmd tea.Cmd) <-chan []tea.Msg {
	out := make(chan []tea.Msg, 1)

	go func() { out <- messagesOf(cmd) }()

	return out
}

// given gives m every message of msgs.
func given(m Model, msgs []tea.Msg) Model {
	for _, msg := range msgs {
		m = updated(m, msg)
	}

	return m
}

func TestDiagnosis_ReadsWhenTheTabOpensForTheFirstTimeAndNotBefore(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)
	doctorOf, reads := countingDoctor()
	f.options.Doctor = doctorOf

	m := pressed(t, f.on(t, Extensions), "r", "tab", "shift+tab")
	if got := reads.Load(); got != 0 {
		t.Fatalf("the doctor ran %d times before the tab opened, want 0", got)
	}

	m = pressed(t, m, "5")
	if got, text := reads.Load(), text(m); got != 1 || !strings.Contains(text, "read 1") {
		t.Errorf("after 5 the doctor ran %d times, and the tab shows:\n%s\nwant 1 and read 1", got, text)
	}
}

func TestDiagnosis_ReadsAgainWithRAndAfterAChangeButNotWhenTheTabOpensAgain(t *testing.T) {
	t.Parallel()

	f := newFixture(t, i18n.English)
	doctorOf, reads := countingDoctor()
	f.options.Doctor = doctorOf

	steps := []struct {
		name  string
		keys  []string
		reads int32
		shows string
	}{
		{"the first time the tab opens", []string{"5"}, 1, "read 1"},
		{"the tab opens again", []string{"2", "5"}, 1, "read 1"},
		{"a change that writes a layer", append([]string{"2"}, turnsOnGD("ctrl+s", "5")...), 2, "read 2"},
		{"the tab opens again after it", []string{"1", "5"}, 2, "read 2"},
		{"r", []string{"r"}, 3, "read 3"},
	}

	m := f.on(t, Extensions)

	for _, step := range steps {
		m = pressed(t, m, step.keys...)
		if got, text := reads.Load(), text(m); got != step.reads || !strings.Contains(text, step.shows) {
			t.Fatalf("%s: the doctor ran %d times, and the tab shows:\n%s\nwant %d and %q", step.name, got, text, step.reads, step.shows)
		}
	}
}

// askedThrice presses 5 and then r twice, each after the read that the key
// asked for began, and returns the screen, the messages that each read gives
// and the context of each.
func askedThrice(t *testing.T, slow *slowDoctor, m Model) (Model, [3]<-chan []tea.Msg, [3]context.Context) {
	t.Helper()

	var runs [3]<-chan []tea.Msg

	var contexts [3]context.Context

	for i, name := range []string{"5", "r", "r"} {
		next, cmd := m.step(press(name))
		m, runs[i] = next, startedBy(cmd)
		contexts[i] = receive(t, slow.started)
	}

	return m, runs, contexts
}

func TestDiagnosis_RTwiceBeforeTheFirstReadEndsShowsTheLastReportOnly(t *testing.T) {
	t.Parallel()

	slow := newSlowDoctor()
	f := newFixture(t, i18n.English)
	f.options.Doctor = slow

	m, runs, contexts := askedThrice(t, slow, f.on(t, Extensions))

	ended := []bool{contexts[0].Err() != nil, contexts[1].Err() != nil, contexts[2].Err() != nil}
	if diff := cmp.Diff([]bool{true, true, false}, ended); diff != "" {
		t.Errorf("after 5, r and r the reads whose context ended differ: the first two ended and the last one lives (-want +got):\n%s", diff)
	}

	receive(t, slow.ended)
	receive(t, slow.ended)

	early := [][]tea.Msg{receive(t, runs[0]), receive(t, runs[1])}
	for _, msgs := range early {
		m = given(m, msgs)
	}

	if got := text(m); !strings.Contains(got, "Checking this machine") {
		t.Errorf("the answers of the reads that r left took the place of the one that runs:\n%s", got)
	}

	allow(t, slow)

	m = given(m, receive(t, runs[2]))
	for _, msgs := range early {
		m = given(m, msgs)
	}

	if diff := cmp.Diff([]int{3}, readsShown(m)); diff != "" {
		t.Errorf("the reads that the tab shows differ (-want +got):\n%s", diff)
	}

	if got := slow.reads.Load(); got != 3 {
		t.Errorf("the doctor ran %d times, want 3", got)
	}
}

func TestDiagnosis_AReadThatTakesLongDoesNotHoldTheScreen(t *testing.T) {
	t.Parallel()

	slow := newSlowDoctor()
	f := newFixture(t, i18n.English)
	f.options.Doctor = slow

	next, cmd := f.on(t, Extensions).step(press("5"))
	run := startedBy(cmd)

	receive(t, slow.started)

	if got := text(next); !strings.Contains(got, "Checking this machine") {
		t.Errorf("while the doctor runs the tab does not show the spinner:\n%s", got)
	}

	away := pressed(t, next, "2")
	if got := text(away); !strings.Contains(got, "extension") || strings.Contains(got, "Checking this machine") {
		t.Errorf("a screen that the read holds, on the tab of the extensions:\n%s", got)
	}

	back := pressed(t, away, "5")
	if got := text(back); !strings.Contains(got, "Checking this machine") || slow.reads.Load() != 1 {
		t.Errorf("back on the tab, with the read still running (reads = %d), the tab shows:\n%s", slow.reads.Load(), got)
	}

	allow(t, slow)

	done := given(back, receive(t, run))
	if got := text(done); !strings.Contains(got, "read 1") || strings.Contains(got, "Checking this machine") {
		t.Errorf("once the read ends the tab shows:\n%s", got)
	}

	if again := pressed(t, pressed(t, done, "2"), "5"); !strings.Contains(text(again), "read 1") || slow.reads.Load() != 1 {
		t.Errorf("a tab that opens again reads again: reads = %d", slow.reads.Load())
	}
}

func TestRun_QuittingTheScreenWhileTheDoctorRunsEndsItsRead(t *testing.T) {
	t.Parallel()

	slow := newSlowDoctor()
	f := newFixture(t, i18n.English)
	f.options.Doctor = slow

	keys, typed := io.Pipe()

	t.Cleanup(func() { _ = typed.Close() })

	f.options.Stdin = keys
	f.options.Stdout = io.Discard

	ended := make(chan error, 1)

	go func() { ended <- Run(t.Context(), f.options) }()

	go func() { _, _ = typed.Write([]byte("5")) }()

	receive(t, slow.started)

	go func() { _, _ = typed.Write([]byte("q")) }()

	if err := receive(t, ended); err != nil {
		t.Errorf("Run() error = %v, want none", err)
	}

	// The read waits for nothing but its context, so it ends only because
	// Run ended that.
	receive(t, slow.ended)
}
