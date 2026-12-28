package window

import (
	"fmt"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/console"
)

// escape is the key that answers no.
func escape() tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: tea.KeyEscape}
}

func TestStrip_AQuestionWhoseChangeWasCancelledStillTakesItsAnswer(t *testing.T) {
	t.Parallel()

	look := lookOf(t, "en")
	work := Work{Change: newChange(t.Context(), Setup{Columns: 80})}
	reply := make(chan bool, 1)
	work.Asked = &AskMsg{Change: work.Change, Text: console.Text{Key: "screen.quit_working"}, Reply: reply}

	strip, work := Strip{}.Relay(work)
	work.Stop()

	if !strip.Asking() || work.Asked != nil {
		t.Fatalf("asking = %t and asked = %v, want the question on the screen", strip.Asking(), work.Asked)
	}

	strip, cmd := strip.Answer(look, escape())
	if strip.Asking() || cmd == nil {
		t.Fatalf("esc leaves the question open = %t with a command = %t", strip.Asking(), cmd != nil)
	}

	within(t, cmd)

	if <-reply {
		t.Error("esc answered yes")
	}
}

func TestStrip_AMessageNeverTakesThePlaceOfAQuestion(t *testing.T) {
	t.Parallel()

	asked := Strip{}.Ask(Question{Text: console.Text{Key: "screen.quit_working"}})
	told := asked.Tell(&Notice{Say: NoticeMsg{Text: console.Text{Key: "screen.nothing_changed"}}})

	if !told.Asking() || told.HidesText() {
		t.Fatal("a message took the place of the question")
	}

	after, _ := told.Clear().Relay(Work{})
	if after.Asking() || !after.HidesText() {
		t.Error("the message does not show once the question is gone")
	}
}

func TestStrip_ANoticeTallerThanTheWindowIsCutFromItsFirstMessage(t *testing.T) {
	t.Parallel()

	look := lookOf(t, "en")

	var printed []string
	for line := range 40 {
		printed = append(printed, fmt.Sprintf("  warning %d", line))
	}

	strip := Strip{}.Tell(&Notice{Printed: printed, Say: NoticeMsg{
		Kind: Problem,
		Err:  fmt.Errorf("busy"),
	}})

	done, rest := strip.Lines(look, 80)
	layout := Place([]string{"head"}, done, rest, []string{"", "rule", "foot"}, 20)

	got := strings.Join(layout.Notice, "\n")
	if len(layout.Notice) != 16 || layout.Room != 0 {
		t.Errorf("the notice takes %d rows and leaves %d, want 16 and 0", len(layout.Notice), layout.Room)
	}

	if strings.Contains(got, "warning 0\n") || !strings.Contains(got, "warning 39") || !strings.Contains(got, "ERROR") {
		t.Errorf("the notice kept its first block and cut what came last:\n%s", got)
	}
}

func TestStrip_AQuestionHasTheAnswersOfItsLanguage(t *testing.T) {
	t.Parallel()

	strip := Strip{}.Ask(Question{Text: console.Text{Key: "screen.quit_working"}})

	for lang, want := range map[string]string{"en": "y yes   n no", "es": "s sí   n no"} {
		_, rest := strip.Lines(lookOf(t, "en"), 120)
		if lang == "es" {
			_, rest = strip.Lines(lookOf(t, "es"), 120)
		}

		if diff := cmp.Diff(true, len(rest) == 1 && strings.HasSuffix(rest[0], want)); diff != "" {
			t.Errorf("the question in %s is %q, want it to end in %q", lang, rest, want)
		}
	}
}
