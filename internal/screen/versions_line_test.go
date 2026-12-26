package screen

import (
	"strings"
	"testing"
)

// datesScene is a machine with nothing installed, whose published versions
// give some of the days that their support ends, none, or one badly written.
func datesScene() scene {
	s := emptyScene()
	s.published = []release{
		{patch: "8.6.0", state: "stable"},
		{patch: "8.5.13", state: "stable", active: "2027-12-31"},
		{patch: "8.4.28", state: "security", security: "2028-12-31"},
		{patch: "8.3.37", state: "security", security: "31/12/2027"},
		{patch: "8.2.36", state: "eol", security: "2024-12-31"},
		{patch: "8.1.34", state: "eol"},
		{patch: "8.0.30", state: "future", active: "2027-12-31", security: "2029-12-31"},
	}

	return s
}

func TestVersionsLine_SaysNoMoreThanTheDaysThatPHPGives(t *testing.T) {
	t.Parallel()

	open := versionsOpen(t, newMachine(t, spanish, datesScene()), 100, 30)

	tests := []struct {
		row, text string
	}{
		{row: "8.6      8.6.0   completo                         se puede instalar"},
		{row: "completo hasta 2027-12-31"},
		{row: "solo seguridad hasta 2028-12-31", text: "8.4: soporte de seguridad hasta el 2028-12-31."},
		{row: "8.3.37  solo seguridad   "},
		{row: "sin soporte", text: "8.2: su soporte terminó el 2024-12-31."},
		{row: "8.1.34  sin soporte"},
		{row: "8.0.30                   "},
	}

	for i, tt := range tests {
		got := open
		for range i {
			got = pressed(t, got, "down")
		}

		lines := shown(got)
		row, said := "", ""

		for _, line := range lines {
			if strings.HasPrefix(line, "  › ") {
				row = strings.Join(strings.Fields(line), " ")
			}

			if strings.HasPrefix(line, "  8.") {
				said = strings.TrimSpace(line)
			}
		}

		if want := strings.Join(strings.Fields(tt.row), " "); !strings.Contains(row, want) || said != tt.text {
			t.Errorf("row %d is %q with the text %q, want %q with %q:\n%s", i, row, said, want, tt.text, on(got))
		}
	}
}

func TestVersionsLine_ShowsEveryVersionThatNobodySupports(t *testing.T) {
	t.Parallel()

	s := emptyScene()
	s.published = s.published[5:]

	got := versionsOpen(t, newMachine(t, spanish, s), 80, 30)

	for _, patch := range []string{"8.1.34", "8.0.30", "7.4.33", "7.3.33", "7.2.34", "7.1.33"} {
		mustSay(t, got, patch)
	}
}
