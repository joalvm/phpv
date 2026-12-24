package versions

import (
	"cmp"
	"time"

	"github.com/joalvm/phpv/internal/console"
)

// installSteps prints each step of phpv install as it ends, as a leader line
// that ends in DONE, under the INFO that names the patch. A step that fails
// prints nothing, because the error ends the command, but for the check of
// the SHA-256: its line says that the zip came whole.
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
	return st.c.checkedStep()
}

func (st installSteps) mismatched(size int64, took time.Duration) error {
	if err := st.downloaded(size, took); err != nil {
		return err
	}

	return st.c.out.Leader(console.Leader{Label: console.Text{Key: "versions.step_checksum"}, State: console.Failed()})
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
// it, the sources that fail, and the line of each version when it ends. The
// steps of a version print nothing.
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
// patch that it moved from and to, the patch that a repair installed, or the
// patch that it keeps. A patch that
// cannot be read is never shown: the minor version stands for it.
func updateLeader(update versionUpdate) console.Leader {
	line := console.Leader{Label: console.Text{Key: "versions.update_label", Args: []any{update.Minor}}}

	switch update.Status {
	case statusUpdated:
		line.Datum, line.State = console.Moved(update.From, update.To), console.Updated()
		if update.Repaired {
			line.Datum, line.State = []console.Piece{patchPiece(update.To)}, console.Installed()
		}
	case statusCurrent:
		line.Datum, line.State = []console.Piece{patchPiece(cmp.Or(update.To, update.Minor))}, console.UpToDate()
	case statusKept:
		line.Datum, line.State = []console.Piece{patchPiece(cmp.Or(update.From, update.Minor))}, console.Kept()
	default:
		line.Datum, line.State = []console.Piece{patchPiece(cmp.Or(update.From, update.Minor))}, console.Failed()
	}

	return line
}

// patchPiece returns the datum of a version that stays as it is.
func patchPiece(version string) console.Piece {
	return console.Piece{Text: console.Value(version), Tone: console.ToneFaint}
}

// checkedStep prints the step that says that the download matched its
// SHA-256 checksum.
func (c commands) checkedStep() error {
	return c.out.Leader(console.Leader{Label: console.Text{Key: "versions.step_checksum"}, State: console.Done()})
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

// announceComposer opens phpv install composer when its download is about to
// start: the INFO that names the topic, then the URL with --verbose. A
// composer.phar that is there already downloads nothing, so it prints neither.
func (c commands) announceComposer(url string) error {
	if err := c.out.Info("versions.composer_installing"); err != nil {
		return err
	}

	return c.traceDownload(url)
}
