package selfupdate

import (
	"runtime"
	"testing"
)

func TestRun_ReportsTheSizeOfTheZipAndHowLongItsDownloadTook(t *testing.T) {
	t.Parallel()

	u := newUpdate(t, "v0.1.0", "v0.1.1")

	got, err := u.run(t)
	if err != nil {
		t.Fatal(err)
	}

	if want := int64(len(u.release.Zips[runtime.GOARCH])); got.size != want || got.took != downloadStep {
		t.Errorf("Run() = size %d, took %v, want the %d bytes of the zip and %v of the clock", got.size, got.took, want, downloadStep)
	}
}
