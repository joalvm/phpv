package screen

import (
	"testing"

	"github.com/google/go-cmp/cmp"
	"github.com/google/go-cmp/cmp/cmpopts"

	"github.com/joalvm/phpv/internal/download"
)

func TestAfterSteps_KeepsWhatAChangePrintedAfterItsLastStep(t *testing.T) {
	t.Parallel()

	steps := "\n  INFO  Looking for updates.\n\n  PHP 8.5 ................ FAILED\n  Composer ............... DONE\n\n"

	tests := []struct {
		name   string
		output string
		want   []string
	}{
		{name: "no_output", output: ""},
		{name: "only_steps", output: steps},
		{name: "a_result_after_the_steps", output: steps + "  DONE  1 update installed.\n", want: []string{"  DONE  1 update installed."}},
		{
			name:   "a_failure_and_a_result_after_the_steps",
			output: steps + "  ERROR  PHP 8.5 failed.\n\n  → Run it again.\n\n  DONE  1 update installed.\n",
			want:   []string{"  ERROR  PHP 8.5 failed.", "", "  → Run it again.", "", "  DONE  1 update installed."},
		},
		{
			name:   "no_steps_at_all",
			output: "\n  DONE  PHP 8.4 is the active version.\n",
			want:   []string{"  DONE  PHP 8.4 is the active version."},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if diff := cmp.Diff(tt.want, afterSteps(tt.output), cmpopts.EquateEmpty()); diff != "" {
				t.Errorf("afterSteps() (-want +got):\n%s", diff)
			}
		})
	}
}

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
