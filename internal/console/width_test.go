package console

import (
	"testing"

	"github.com/google/go-cmp/cmp"
)

func TestWidth_CountsTheColumnsOfATerminal(t *testing.T) {
	t.Parallel()

	for text, want := range map[string]int{
		"": 0, "versión": 7, "王伟": 4, "📦 php": 6, "é": 1, "┌─█●→…": 6, "\x1b[36mgd\x1b[0m": 2,
	} {
		if got := Width(text); got != want {
			t.Errorf("Width(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestLeader_EndsAtTheLastColumnAfterAPathWithIdeographs(t *testing.T) {
	t.Parallel()

	line := leaderOutput(t, Options{}, Leader{Label: Value("phpv"), Datum: []Piece{Plain("console.value", `C:\Users\王伟\phpv`)}})
	if got := Width(line); got != lineWidth {
		t.Errorf("Leader() takes %d columns, want %d: %q", got, lineWidth, line)
	}
}

func TestWrap_BreaksBeforeTheColumnsThatDoNotFit(t *testing.T) {
	t.Parallel()

	var got []string
	for _, line := range literal("王伟王伟 王伟王伟 php", TonePlain).wrap(12) {
		got = append(got, string(line.runes))
	}

	if diff := cmp.Diff([]string{"王伟王伟", "王伟王伟 php"}, got); diff != "" {
		t.Errorf("wrap(12) (-want +got):\n%s", diff)
	}
}
