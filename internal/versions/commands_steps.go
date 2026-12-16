package versions

import (
	"cmp"
	"time"

	"github.com/joalvm/phpv/internal/console"
)

// installSteps prints each step of phpv install as it ends, as a leader line
// that ends in DONE, under the INFO that names the patch. A step that fails
// prints nothing: the error ends the command.
type installSteps struct {
	quiet

	c commands
}

func (st installSteps) installing(patch string) error {
	return st.c.out.Info("versions.install_info", patch)
}

func (st installSteps) source(url, failed string) error {
	return st.c.announceSource(url, failed)
}

func (st installSteps) downloaded(size int64, took time.Duration) error {
	return st.c.downloadStep("versions.step_download", size, took)
}

func (st installSteps) checked() error {
	return st.c.out.Leader(console.Leader{Label: console.Text{Key: "versions.step_checksum"}, State: console.Done()})
}

func (st installSteps) served(vc vcRuntimeResult) error {
	return st.c.runtimeStep(vc)
}

func (st installSteps) written(took time.Duration) error {
	return st.c.out.Leader(console.Leader{
		Label: console.Text{Key: "versions.step_ini"},
		Datum: []console.Piece{console.Faint("console.value", st.c.out.Elapsed(took))},
		State: console.Done(),
	})
}

// updateSteps prints what phpv update does as it goes: the INFO that opens
// it, the sources that fail, and the line of each version when it ends,
// newest first. The steps of a version print nothing.
type updateSteps struct {
	quiet

	c commands
}

func (st updateSteps) looking() error {
	return st.c.out.Info("versions.update_info")
}

func (st updateSteps) source(url, failed string) error {
	return st.c.announceSource(url, failed)
}

func (st updateSteps) served(vc vcRuntimeResult) error {
	if vc.Outcome != vcInstalled && vc.Outcome != vcRestartPending {
		return nil
	}

	return st.c.runtimeStep(vc)
}

func (st updateSteps) ended(update versionUpdate) error {
	return st.c.out.Leader(updateLeader(update))
}

// updateLeader returns the leader line of a version of phpv update: the
// patch that it moved from and to, or the patch that it keeps. A patch that
// cannot be read is never shown: the minor version stands for it.
func updateLeader(update versionUpdate) console.Leader {
	line := console.Leader{Label: console.Text{Key: "versions.update_label", Args: []any{update.Minor}}}

	switch update.Status {
	case statusUpdated:
		line.Datum, line.State = []console.Piece{movedPiece(update.From, update.To)}, console.Updated()
	case statusCurrent:
		line.Datum, line.State = []console.Piece{patchPiece(cmp.Or(update.To, update.Minor))}, console.UpToDate()
	case statusKept:
		line.Datum, line.State = []console.Piece{patchPiece(cmp.Or(update.From, update.Minor))}, console.Kept()
	default:
		line.Datum, line.State = []console.Piece{patchPiece(cmp.Or(update.From, update.Minor))}, console.Failed()
	}

	return line
}

// movedPiece returns the datum of something that moved from one version to
// another, which is the answer that the user asked for, or just the new one
// when the old is unknown.
func movedPiece(from, to string) console.Piece {
	if from == "" {
		return console.Piece{Text: console.Value(to), Tone: console.TonePlain}
	}

	return console.Plain("versions.update_moved", from, to)
}

// patchPiece returns the datum of a version that stays as it is.
func patchPiece(version string) console.Piece {
	return console.Piece{Text: console.Value(version), Tone: console.ToneFaint}
}

// downloadStep prints the step of a download of key, with its size and the
// time it took.
func (c commands) downloadStep(key string, size int64, took time.Duration) error {
	return c.out.Leader(console.Leader{
		Label: console.Text{Key: key},
		Datum: []console.Piece{console.Faint("versions.step_download_datum", c.out.Megabytes(size), c.out.Elapsed(took))},
		State: console.Done(),
	})
}

// runtimeStep prints the step of the VC++ runtime that serves the build:
// the version that serves it, and INSTALLED when this run installed it.
func (c commands) runtimeStep(vc vcRuntimeResult) error {
	state := console.Done()
	if vc.Outcome == vcInstalled || vc.Outcome == vcRestartPending {
		state = console.Installed()
	}

	return c.out.Leader(console.Leader{
		Label: console.Text{Key: "versions.step_runtime"},
		Datum: []console.Piece{patchPiece(cmp.Or(vc.Installed, vc.Needed))},
		State: state,
	})
}

// announceSource says, when the URL before this one failed, that it did and
// that phpv tries this one. The URL of a source that works shows only with
// --verbose.
func (c commands) announceSource(url, failed string) error {
	c.out.Trace("downloading %s", url)

	if failed == "" {
		return nil
	}

	if err := c.out.Warning("versions.download_failed_source", failed); err != nil {
		return err
	}

	return c.out.Detail("versions.download_trying", url)
}

// traceDownload shows with --verbose the URL that Composer downloads from.
func (c commands) traceDownload(url string) error {
	c.out.Trace("downloading %s", url)

	return nil
}
