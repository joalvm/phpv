package project

import (
	"bytes"
	"errors"
	"io"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/phpbuild/phpbuildtest"
	"github.com/joalvm/phpv/internal/phpini"
	"github.com/joalvm/phpv/internal/versions"
)

// panelIn returns the panel of the project in dir, in the look l, and what it
// prints.
func (m machine) panelIn(t *testing.T, l consoletest.Look, dir string) (Panel, *bytes.Buffer) {
	t.Helper()

	var printed bytes.Buffer

	out, translator := newConsole(t, l, console.Options{
		Stdout: &printed, Stderr: io.Discard, Stdin: strings.NewReader(""), Width: func() int { return 80 },
	}, nil)

	changer := versions.NewChanger(translator, out, func() (*versions.Service, error) { return m.versions, nil }, errorTable())

	return NewPanel(translator, out, m.service, changer, dir), &printed
}

// reading returns what the project in dir says now.
func (m machine) reading(t *testing.T, dir string) Report {
	t.Helper()

	report, err := m.service.Inspect(t.Context(), Request{Dir: dir})
	if err != nil {
		t.Fatalf("Inspect(%q) error = %v", dir, err)
	}

	return report
}

// framed returns the lines of the first box that screen draws.
func framed(screen string) []string {
	var lines []string

	for line := range strings.SplitSeq(screen, "\n") {
		if strings.HasPrefix(line, " ┌") || len(lines) > 0 {
			lines = append(lines, line)
		}

		if strings.HasPrefix(line, " └") {
			break
		}
	}

	return lines
}

func TestPanel_HeaderPrintsTheLinesOfTheCommandUnderItsName(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	panel, printed := m.panelIn(t, english(), dir)

	if err := panel.Header(m.reading(t, dir)); err != nil {
		t.Fatalf("Header() error = %v", err)
	}

	command := m.run(t, english(), dir, "sync", "--dry-run").stdout
	want := strings.TrimLeft(printed.String(), "\n")

	if !strings.Contains(command, want) {
		t.Errorf("the lines of the header are\n%s\nwant them to be, as they are, in what phpv sync prints:\n%s", want, command)
	}

	if strings.Contains(printed.String(), "SYNC") {
		t.Errorf("the header is\n%s\nwant no name of the command: the screen has its own", printed)
	}
}

func TestPanel_HeaderSaysWhyThePHPDoesNotMeetTheProject(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{"8.5": {patch: "8.5.13"}})
	dir := projectIn(t, "app", composerWith("acme/old", "<8.5"), "")
	panel, printed := m.panelIn(t, english(), dir)

	if err := panel.Header(m.reading(t, dir)); err != nil {
		t.Fatalf("Header() error = %v", err)
	}

	if want := "PHP 8.5 is newer than the project admits"; !strings.Contains(consoletest.Collapsed(printed.String()), want) {
		t.Errorf("the header of a project that refuses PHP 8.5 is\n%s\nwant it to say %q", printed, want)
	}
}

func TestPanel_ExtensionsIsTheBoxOfTheCommandWithTheTitleOfTheTab(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	panel, _ := m.panelIn(t, english(), dir)

	user := m.sit(t, english(), dir, "sync")
	user.waitFor("esc leave")

	box := panel.Extensions(m.reading(t, dir), false, Left{}).Fit(80, 12)
	lines := box.Lines()

	if !strings.Contains(lines[0], "Project extensions") {
		t.Errorf("the top of the box is %q, want the title of the tab", lines[0])
	}

	if diff := cmp.Diff(framed(user.screen())[1:], lines[1:]); diff != "" {
		t.Errorf("the box of the tab differs from the box of the command below its title (-command +tab):\n%s", diff)
	}

	if got, want := box.Marked(), []int{0, 1}; !slices.Equal(got, want) {
		t.Errorf("Marked() = %v, want every pending extension, %v", got, want)
	}

	user.press(keyEsc)
	user.finish()
}

func TestPanel_ExtensionsKeepsTheCursorAndTheMarksByNameInANewReading(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	panel, _ := m.panelIn(t, english(), dir)
	report := m.reading(t, dir)

	box := panel.Extensions(report, false, Left{}).Move(1).Mark()
	left := report.Left(box)

	if want := (Left{Cursor: "intl", Marked: []string{"gd"}, Order: []string{"gd", "intl", "fileinfo", "mbstring", "openssl", "sodium", "zip", "redis"}}); !cmp.Equal(want, left) {
		t.Fatalf("Left() = %+v, want %+v", left, want)
	}

	again := panel.Extensions(report, false, left)
	if got, want := again.Cursor(), 1; got != want {
		t.Errorf("the cursor of the box over the same names is on row %d, want %d", got, want)
	}

	if got, want := again.Marked(), []int{0}; !slices.Equal(got, want) {
		t.Errorf("Marked() = %v, want %v: intl stays unmarked", got, want)
	}

	if got, want := report.Unmarked(again), []string{"intl"}; !slices.Equal(got, want) {
		t.Errorf("Unmarked() = %v, want %v", got, want)
	}

	gone := panel.Extensions(report, false, Left{Cursor: "nothing-asks-for-this", Marked: []string{"nothing-asks-for-this"}})
	if gone.Cursor() != 0 || len(gone.Marked()) != 0 {
		t.Errorf("a box left on an extension that is not there has the cursor on %d and %v marked, want row 0 and none", gone.Cursor(), gone.Marked())
	}
}

func TestPanel_ApplyTurnsOnWhatTheBoxMarksAndNothingElse(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	panel, printed := m.panelIn(t, english(), dir)
	report := m.reading(t, dir)

	if err := panel.Apply(t.Context(), report, []string{"intl"}, false); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}

	if want := "gd: active in the global configuration."; !strings.Contains(consoletest.Collapsed(printed.String()), want) {
		t.Errorf("Apply() printed\n%s\nwant %q", printed, want)
	}

	if got, want := globalOn(t, m), []string{"fileinfo", "gd", "mbstring", "openssl", "sodium", "zip"}; !slices.Equal(got, want) {
		t.Errorf("the global layer turns on %v after the apply, want %v: intl was left out", got, want)
	}

	if got := m.reading(t, dir).Pending(); got != 1 {
		t.Errorf("Pending() after the apply = %d, want 1: intl", got)
	}
}

func TestPanel_ApplyPrintsWhatItTurnedOnAndReturnsTheHeldPHPIni(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	panel, printed := m.panelIn(t, english(), dir)
	report := m.reading(t, dir)

	version, err := m.home.VersionPath("8.4")
	if err != nil {
		t.Fatalf("VersionPath(8.4) error = %v", err)
	}

	holdFile(t, filepath.Join(version, "php.ini"))

	err = panel.Apply(t.Context(), report, []string{"intl"}, false)
	if _, ok := errors.AsType[*phpini.RenameError](err); !ok {
		t.Fatalf("Apply() error = %v, want a *phpini.RenameError", err)
	}

	if want := "gd: active in the global configuration."; !strings.Contains(consoletest.Collapsed(printed.String()), want) {
		t.Errorf("Apply() printed\n%s\nwant %q", printed, want)
	}
}

func TestPanel_ApplyNamesWhatAnotherPHPVTurnedOnFirstAsNothingToTurnOn(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	panel, printed := m.panelIn(t, english(), dir)
	report := m.reading(t, dir)

	m.turnOn(t, "gd", "intl")

	if err := panel.Apply(t.Context(), report, nil, false); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}

	if got := consoletest.Collapsed(printed.String()); !strings.Contains(got, "Nothing to turn on.") || strings.Contains(got, "active in the global") {
		t.Errorf("Apply() of extensions that another phpv turned on printed\n%s\nwant nothing turned on, as the command says it", got)
	}
}

func TestPanel_ApplyNamesWhatPHPCannotLoadAndTurnsOnTheRest(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{
		"8.5": {patch: "8.5.13", dlls: []string{"gd", "intl", "pdo_firebird"}, cannotLoad: []string{"pdo_firebird"}},
	})
	dir := projectIn(t, "app", composerWith("acme/reportes", "^8.4", "gd", "intl", "pdo_firebird"), "")
	panel, printed := m.panelIn(t, english(), dir)

	err := panel.Apply(t.Context(), m.reading(t, dir), nil, false)
	if !errors.Is(err, console.ErrIncomplete) {
		t.Fatalf("Apply() error = %v, want console.ErrIncomplete, as the command ends", err)
	}

	got := consoletest.Collapsed(printed.String())
	if !strings.Contains(got, "gd and intl: active in the global configuration.") || !strings.Contains(got, "PHP 8.5 cannot load pdo_firebird.") {
		t.Errorf("Apply() printed\n%s\nwant the extensions that are on, and the one that PHP cannot load", got)
	}
}

func TestPanel_ApplyOfWhatPHPCannotLoadSaysOnlyThat(t *testing.T) {
	t.Parallel()

	m := newMachine(t, "8.5", map[string]build{
		"8.5": {patch: "8.5.13", dlls: []string{"pdo_firebird"}, cannotLoad: []string{"pdo_firebird"}},
	})
	dir := projectIn(t, "app", composerWith("acme/reportes", "^8.4", "pdo_firebird"), "")
	panel, printed := m.panelIn(t, english(), dir)

	if err := panel.Apply(t.Context(), m.reading(t, dir), nil, false); !errors.Is(err, console.ErrIncomplete) {
		t.Fatalf("Apply() error = %v, want console.ErrIncomplete", err)
	}

	got := consoletest.Collapsed(printed.String())
	if !strings.Contains(got, "PHP 8.5 cannot load pdo_firebird.") || strings.Contains(got, "Nothing to turn on") {
		t.Errorf("Apply() printed\n%s\nwant what PHP cannot load, and not that there was nothing to turn on", got)
	}
}

func TestPanel_OfferListsWhatTheCommandLists(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	panel, _ := m.panelIn(t, english(), dir)

	user := m.sit(t, english(), dir, "sync")
	user.waitFor("esc leave")
	user.press("v")
	user.waitFor("esc back")

	choice, offered, err := panel.Offer(t.Context(), m.reading(t, dir), false)
	if err != nil || !offered {
		t.Fatalf("Offer() = %v, %v, want a choice that has rows and no error", offered, err)
	}

	if diff := cmp.Diff(framed(user.screen()), choice.Box(false).Fit(80, 12).Lines()); diff != "" {
		t.Errorf("the box of the choice differs from the box of the command (-command +tab):\n%s", diff)
	}

	if got, want := choice.Leave(), "esc back"; got != want {
		t.Errorf("Leave() = %q, want %q", got, want)
	}

	if !choice.Active(1) || choice.Active(3) || choice.Minor(3) != "8.3" {
		t.Errorf("the rows are %q, %q, %q, %q and the active one is not the second", choice.Minor(0), choice.Minor(1), choice.Minor(2), choice.Minor(3))
	}

	user.press(keyEsc)
	user.waitFor("esc leave")
	user.press(keyEsc)
	user.finish()
}

func TestPanel_ChangeInstallsAndActivatesWhatTheChoiceNames(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	panel, printed := m.panelIn(t, english(), dir)

	choice, offered, err := panel.Offer(t.Context(), m.reading(t, dir), false)
	if err != nil || !offered {
		t.Fatalf("Offer() = %v, %v, want a choice that has rows and no error", offered, err)
	}

	if err := panel.Change(t.Context(), choice, 3); err != nil {
		t.Fatalf("Change() error = %v", err)
	}

	if got := m.reading(t, dir).PHP.Minor; got != "8.3" {
		t.Errorf("the active PHP after Change() is %s, want 8.3", got)
	}

	if want := "PHP 8.3.37 installed and active."; !strings.Contains(consoletest.Collapsed(printed.String()), want) {
		t.Errorf("Change() printed\n%s\nwant it to end with %q", printed, want)
	}
}

func TestPanel_OfferSaysWhatTheCommandSaysWhenThePublishedVersionsCannotBeRead(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)

	// Whatever the machine publishes, the list of releases is what fails.
	server := phpbuildtest.NewServer(t)
	server.Fail("releases/", phpbuildtest.ServerError)
	server.Fail("releases/releases.json", phpbuildtest.ServerError)
	m.versions = versionsOf(m.home, sourcesOf(server))
	panel, printed := m.panelIn(t, english(), dir)

	choice, offered, err := panel.Offer(t.Context(), m.reading(t, dir), false)
	if err != nil || !offered {
		t.Fatalf("Offer() = %v, %v, want the installed versions that meet the project", offered, err)
	}

	if want := "phpv could not read the list of PHP versions"; !strings.Contains(consoletest.Collapsed(printed.String()), want) {
		t.Errorf("Offer() printed\n%s\nwant it to say %q", printed, want)
	}

	if got := choice.Minor(0); got != "8.5" {
		t.Errorf("the first version offered is %s, want 8.5, the newest that is installed", got)
	}
}

func TestReport_SaysWhenItNeedsAnotherPHPAndHowManyExtensionsArePending(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)

	if report := m.reading(t, dir); report.NeedsAnotherPHP() || report.Pending() != 2 {
		t.Errorf("the project that 8.5 meets says it needs another PHP: %v, with %d pending, want false and 2", report.NeedsAnotherPHP(), report.Pending())
	}

	refused := m.reading(t, projectIn(t, "old", composerWith("acme/old", "<8.5"), ""))
	if !refused.NeedsAnotherPHP() {
		t.Error("the project that refuses 8.5 says it does not need another PHP")
	}
}

func TestReport_PlacedKeepsTheRowsWhereTheyWereAfterAChange(t *testing.T) {
	t.Parallel()

	m, dir := theMachineOfTheBoxes(t)
	panel, _ := m.panelIn(t, english(), dir)
	before := m.reading(t, dir)
	box := panel.Extensions(before, false, Left{})
	left := before.Left(box)

	if err := panel.Apply(t.Context(), before, nil, false); err != nil {
		t.Fatalf("Apply() error = %v", err)
	}

	after := m.reading(t, dir)
	if got, want := after.Left(panel.Extensions(after, false, Left{})).Order[0], "fileinfo"; got != want {
		t.Fatalf("the first row of a table that nothing placed is %q, want %q: nothing is pending now", got, want)
	}

	placed := after.Placed(left)
	if got, want := placed.Left(panel.Extensions(placed, false, left)).Order, left.Order; !slices.Equal(got, want) {
		t.Errorf("the rows of the table after the change are %v, want %v: where they were", got, want)
	}
}
