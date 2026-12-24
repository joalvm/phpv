package screen

import (
	"testing"

	"github.com/joalvm/phpv/internal/download"
)

func TestFeed_NilHearsNothingAndAFeedWithoutAChangeDoesNotBlock(t *testing.T) {
	t.Parallel()

	var none *Feed

	none.Report(download.Progress{Received: 1, Total: 2})
	none.attach(&job{})
	none.detach(&job{})

	(&Feed{}).Report(download.Progress{Received: 1, Total: 2})
}

func TestFeed_OnlyTheChangeThatIsAttachedHearsAndOnlyItDetaches(t *testing.T) {
	t.Parallel()

	feed := &Feed{}
	first := newJob(t.Context(), 80)
	second := newJob(t.Context(), 80)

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

func TestJob_KeepsOnlyTheLastReportOfADownload(t *testing.T) {
	t.Parallel()

	j := newJob(t.Context(), 80)

	for received := int64(1); received <= 5; received++ {
		j.report(download.Progress{Received: received, Total: 10})
	}

	if got := (<-j.progress).Received; got != 5 {
		t.Errorf("the report that waits = %d bytes, want the last, 5", got)
	}
}
