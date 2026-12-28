package syncwindow

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/joalvm/phpv/internal/console/consoletest"
	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/i18n"
	"github.com/joalvm/phpv/internal/screen/window"
)

func TestModel_ShowsTheScreenOfTheBoxOfPHP(t *testing.T) {
	t.Parallel()

	got := press(open(t, tienda(t), spanish(19)), "v", "down", "down", "down")

	consoletest.Screen(t, "sync-choose-php", shown(got))
}

func TestModel_ShowsTheScreenOfTheBoxThatOpensByItself(t *testing.T) {
	t.Parallel()

	got := open(t, legacy(), spanish(23))

	consoletest.Screen(t, "sync-choose-php-refused", shown(got))
}

func TestModel_ShowsTheScreenOfTheDownloadInItsRow(t *testing.T) {
	t.Parallel()

	m := press(open(t, tienda(t), spanish(18)), "v")

	// The command of the change is not run: the test tells what it would.
	next, _ := m.Update(keyOf("enter"))
	m, _ = next.(Model)
	progress := window.ProgressMsg{Change: m.box.work.Change, Progress: download.Progress{Received: 56, Total: 100}}
	next, _ = m.Update(progress)
	m, _ = next.(Model)

	consoletest.Screen(t, "sync-installing", shown(m))
}

// thirty returns the published patches of thirty minor versions.
func thirty() []string {
	var published []string
	for _, minor := range strings.Fields("7.0 7.1 7.2 7.3 7.4 8.0 8.1 8.2 8.3 8.4 8.5 8.6 8.7 8.8 8.9 " +
		"9.0 9.1 9.2 9.3 9.4 9.5 9.6 9.7 9.8 9.9 10.0 10.1 10.2 10.3 10.4") {
		published = append(published, minor+".1")
	}

	return published
}

func TestModel_ScrollsTheVersionsThatDoNotFitWithTheCursorInSight(t *testing.T) {
	t.Parallel()

	m := tienda(t)
	m.stand.published = thirty()
	box := press(open(t, m, look{lang: i18n.English, width: 80, height: 24}), "v")

	for range 30 {
		box = press(box, "down")

		if got := shown(box); !strings.Contains(got, "›") {
			t.Fatalf("the cursor is out of sight:\n%s", got)
		}
	}

	got := shown(box)
	if !strings.Contains(got, "PHP 7.0") || strings.Contains(got, "PHP 10.4") {
		t.Errorf("at the last row the box does not show the oldest version:\n%s", got)
	}

	if first := press(box, "home"); !strings.Contains(shown(first), "PHP 10.4") {
		t.Errorf("home does not go back to the newest one:\n%s", shown(first))
	}
}

func TestModel_FitsEveryTerminalWithALongConstraint(t *testing.T) {
	t.Parallel()

	m := tienda(t)
	constraint := "^8.3" + strings.Repeat(" || ^8.3.0", 20)
	m.manifest = `{"name": "acme/tienda-api", "require": {"php": "` + constraint + `"}}`
	box := press(open(t, m, look{lang: "es", color: true, width: 80, height: 24}), "v", "down", "down", "down")

	for _, width := range []int{50, 80, 160} {
		for height := 8; height <= 40; height++ {
			checkFits(t, send(box, tea.WindowSizeMsg{Width: width, Height: height}), width, height)
		}
	}

	if got := ansi.Strip(shown(send(box, tea.WindowSizeMsg{Width: 50, Height: 40}))); !strings.Contains(got, "›") {
		t.Errorf("the box of 50 columns lost its cursor:\n%s", got)
	}
}

func TestModel_SaysWhyThereAreOnlyTheInstalledVersions(t *testing.T) {
	t.Parallel()

	m := tienda(t)
	m.stand.server = unreachable

	got := shown(press(open(t, m, plain()), "v"))
	for _, want := range []string{"could not read the list", "PHP 8.5", "PHP 8.4"} {
		if !strings.Contains(strings.ToLower(got), strings.ToLower(want)) {
			t.Errorf("without the index the box has no %q:\n%s", want, got)
		}
	}

	if strings.Contains(got, "PHP 8.3") {
		t.Errorf("without the index the box offers a version that is not installed:\n%s", got)
	}
}

func TestModel_DropsTheWarningOfAReadThatFailedWhileItReadsAgain(t *testing.T) {
	t.Parallel()

	m := tienda(t)
	m.stand.server = unreachable

	// The read of the second opening is not run, so the box still waits for it.
	next, _ := press(open(t, m, plain()), "v", "esc").Update(keyOf("v"))
	again, _ := next.(Model)

	if got := shown(again); strings.Contains(got, "could not read the list") {
		t.Errorf("the box that reads again says that it could not:\n%s", got)
	}
}
