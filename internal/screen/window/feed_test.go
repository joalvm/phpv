package window

import (
	"testing"

	"github.com/joalvm/phpv/internal/download"
)

func TestFeed_NilHearsNothingAndAFeedWithoutAChangeDoesNotBlock(t *testing.T) {
	t.Parallel()

	var none *Feed

	none.Report(download.Progress{Received: 1, Total: 2})
	none.attach(&Change{})
	none.detach(&Change{})

	if none.Attached() {
		t.Error("a nil feed has a change attached")
	}

	(&Feed{}).Report(download.Progress{Received: 1, Total: 2})
}

func TestFeed_OnlyTheChangeThatIsAttachedHearsAndOnlyItDetaches(t *testing.T) {
	t.Parallel()

	feed := &Feed{}
	first := newChange(t.Context(), Setup{Columns: 80})
	second := newChange(t.Context(), Setup{Columns: 80})

	feed.attach(first)
	feed.detach(second)
	feed.Report(download.Progress{Received: 3, Total: 10})

	if got := (<-first.progress).Received; got != 3 {
		t.Errorf("the change that was attached heard %d bytes, want 3", got)
	}

	feed.detach(first)
	feed.Report(download.Progress{Received: 4, Total: 10})

	select {
	case got := <-first.progress:
		t.Errorf("a change that was detached heard %v", got)
	default:
	}
}
