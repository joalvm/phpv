package window

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/spinner"

	"github.com/joalvm/phpv/internal/download"
)

func TestBar_ShowsTheSpinnerUntilThereIsSomethingToMeasure(t *testing.T) {
	t.Parallel()

	look := lookOf(t, "en")
	work := Work{Spinner: spinner.New()}

	if got := look.Bar(work, 10); got != work.Spinner.View() {
		t.Errorf("without a size the row shows %q, want the spinner", got)
	}

	work.Progress = download.Progress{Received: 5, Total: 10}

	if got := look.Bar(work, 0); got != "50 %" {
		t.Errorf("with no room for a cell the row shows %q, want the percentage alone", got)
	}

	if got := look.Bar(work, 10); !strings.HasSuffix(got, " 50 %") || got == " 50 %" {
		t.Errorf("the row shows %q, want the bar and its percentage", got)
	}
}
