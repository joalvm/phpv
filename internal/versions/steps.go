package versions

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/joalvm/phpv/internal/download"
	"github.com/joalvm/phpv/internal/phpbuild"
	"github.com/joalvm/phpv/internal/phpini"
)

// steps is what a command hears from install and update while they work, in
// the order that it happens: which patch install is about to download, the
// source of each download, the end of the download with its bytes and its
// time, the SHA-256 that was checked, the VC++ runtime that serves the build,
// the php.ini that was written and checked with its time, and each version
// that update is done with. The Service never prints, so a command hands one
// in, and it prints what it chooses: update prints no step of a version, and
// install prints each one.
//
// A step that fails is not heard, but for the check of the SHA-256: its error
// ends the command, which reports it. An error of a method stops the work that called it.
type steps interface {
	// installing is called once the index gave the build, before anything is
	// downloaded, with its patch.
	installing(patch string) error

	// looking is called when update has read the index and found no php.ini
	// edited by hand, before the first download.
	looking() error

	// source is called before each URL that a download is tried from, with
	// the URL and the one that failed before it, empty for the first.
	source(url, failed string) error

	// downloaded is called when the zip of a build came whole from a source,
	// with its size in bytes and how long the download took, the sources that
	// failed and the retries included.
	downloaded(size int64, took time.Duration) error

	// checked is called when the zip has the SHA-256 that the PHP project
	// publishes.
	checked() error

	// mismatched is called instead of downloaded and checked when the zip
	// came whole, and every source that has it gave another SHA-256 than the
	// one that the PHP project publishes, with the size of the last one and
	// how long the download took.
	mismatched(size int64, took time.Duration) error

	// served is called when the VC++ runtime of Windows serves the staged
	// build, after the offer to install it when it did not.
	served(vc vcRuntimeResult) error

	// written is called when the php.ini of a build was generated from the
	// layers and PHP started with it, with how long that took.
	written(took time.Duration) error

	// ended is called when update is done with a version, and in the order
	// that update goes, oldest first.
	ended(update versionUpdate) error
}

// quiet is the steps that hear nothing. A command embeds it to hear only
// those it prints.
type quiet struct{}

func (quiet) installing(string) error               { return nil }
func (quiet) looking() error                        { return nil }
func (quiet) source(string, string) error           { return nil }
func (quiet) downloaded(int64, time.Duration) error { return nil }
func (quiet) checked() error                        { return nil }
func (quiet) mismatched(int64, time.Duration) error { return nil }
func (quiet) served(vcRuntimeResult) error          { return nil }
func (quiet) written(time.Duration) error           { return nil }
func (quiet) ended(versionUpdate) error             { return nil }

// tracking is steps that also record the last URL that a download is tried
// from, which, after a download that ends well, is the one that served the
// build.
type tracking struct {
	steps

	url string
}

func (t *tracking) source(url, failed string) error {
	t.url = url

	return t.steps.source(url, failed)
}

// fetched tells st that the zip at path came whole, after the download that
// began at started, and that its SHA-256 is the one of build, when the build
// has one: the download checks it as it saves the file.
func (s *Service) fetched(st steps, path string, started time.Time, build phpbuild.Build) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("look at the zip %s: %w", path, err)
	}

	if err := st.downloaded(info.Size(), s.now().Sub(started)); err != nil {
		return err
	}

	if build.SHA256 == "" {
		return nil
	}

	return st.checked()
}

// refused tells st that the zip of err came whole with another SHA-256, when
// that is why the download that began at started failed, and returns err.
func (s *Service) refused(st steps, started time.Time, err error) error {
	last, ok := mismatch(err)
	if !ok {
		return err
	}

	return errors.Join(err, st.mismatched(last.Size, s.now().Sub(started)))
}

// mismatch returns the last *download.ChecksumError of err when every source
// that has the file gave it with another SHA-256. A source that answers 404
// does not have it, like the archive, which gets a patch once a newer one is
// out. A download that failed another way from any source is no mismatch.
func mismatch(err error) (*download.ChecksumError, bool) {
	var last *download.ChecksumError

	failures := []download.SourceFailure{{Err: err}}
	if sources, ok := errors.AsType[*download.SourcesError](err); ok {
		failures = sources.Failures
	}

	for _, failure := range failures {
		if status, ok := errors.AsType[*download.StatusError](failure.Err); ok && status.NotFound() {
			continue
		}

		sum, ok := errors.AsType[*download.ChecksumError](failure.Err)
		if !ok {
			return nil, false
		}

		last = sum
	}

	return last, last != nil
}

// generate generates the php.ini of minor in dir, the folder of its build,
// and tells st how long it took, the check that PHP starts with it included.
func (s *Service) generate(ctx context.Context, st steps, minor, dir string) (phpini.GenerateResult, error) {
	started := s.now()

	generated, err := s.ini.Generate(ctx, minor, dir)
	if err != nil {
		return phpini.GenerateResult{}, err
	}

	return generated, st.written(s.now().Sub(started))
}
