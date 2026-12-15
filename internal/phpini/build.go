package phpini

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/joalvm/phpv/internal/phpexec"
)

// build is the PHP build in a folder: an installed version, or a new patch
// staged in versions\.tmp-<minor>.
type build struct {
	// minor is its minor version, like 8.5.
	minor string
	// dir is its folder.
	dir string
	// wait is how long a run of its PHP may take: zero means the default
	// of phpexec.
	wait time.Duration
}

// iniPath returns the path of the php.ini of b.
func (b build) iniPath() string {
	return filepath.Join(b.dir, "php.ini")
}

// extDir returns the ext folder of b, which holds its DLLs.
func (b build) extDir() string {
	return filepath.Join(b.dir, "ext")
}

// mergeLayers returns the base php.ini of b, its php.ini-development, and
// the merge of the layers global and version over the DLLs of its ext
// folder.
func (b build) mergeLayers(global, version Layer) ([]byte, mergeResult, error) {
	dlls, err := readDLLs(b.extDir())
	if err != nil {
		return nil, mergeResult{}, err
	}

	return b.mergeLayersOver(dlls, global, version)
}

// mergeLayersOver is mergeLayers over dlls, the extensions of the ext
// folder of b, which the caller already read.
func (b build) mergeLayersOver(dlls map[string]extensionKind, global, version Layer) ([]byte, mergeResult, error) {
	merged, err := merge(b.minor, global, version, dlls)
	if err != nil {
		return nil, mergeResult{}, err
	}

	base, err := os.ReadFile(filepath.Join(b.dir, "php.ini-development"))
	if err != nil {
		return nil, mergeResult{}, fmt.Errorf("read the base php.ini of %s: %w", b.minor, err)
	}

	return base, merged, nil
}

// stageIni writes text, a new php.ini, into a temporary file of the folder
// of b, and checks that the PHP of b starts cleanly with it (Writing
// safely, steps 4 and 5). It returns the path of the file, which the caller
// renames or removes; when the check fails, it removes the file itself.
func (b build) stageIni(ctx context.Context, text []byte) (string, error) {
	temp, err := writeTemp(b.dir, text)
	if err != nil {
		return "", err
	}

	if err := b.checkStartup(ctx, temp); err != nil {
		return "", errors.Join(err, os.Remove(temp))
	}

	return temp, nil
}

// php returns the PHP of b.
func (b build) php() phpexec.PHP {
	return phpexec.New(filepath.Join(b.dir, "php.exe")).WithWait(b.wait)
}

// settings returns the settings that the PHP of b knows, with the value it
// runs with under its php.ini, or under none when it has none. A PHP that
// does not run gives a *PHPError.
func (b build) settings(ctx context.Context) (map[string]string, error) {
	ini := b.iniPath()

	_, err := os.Stat(ini)

	switch {
	case errors.Is(err, fs.ErrNotExist):
		ini = ""
	case err != nil:
		return nil, fmt.Errorf("read the php.ini of %s: %w", b.minor, err)
	}

	settings, err := b.php().Settings(ctx, ini)
	if err != nil {
		return nil, &PHPError{Version: b.minor, Err: err}
	}

	return settings, nil
}

// checkStartup checks that the PHP of b starts cleanly with the php.ini at
// ini. A PHP that complains gives a *CheckError; one that does not run at
// all gives the error of the run.
func (b build) checkStartup(ctx context.Context, ini string) error {
	err := b.php().CheckStartup(ctx, ini)
	if startup, ok := errors.AsType[*phpexec.StartupError](err); ok {
		return &CheckError{Version: b.minor, Err: startup}
	}

	if err != nil {
		return fmt.Errorf("check the php.ini of %s: %w", b.minor, err)
	}

	return nil
}

// writeTemp writes text into a new file of dir whose name starts with
// .tmp-, synced to disk, so a rename over php.ini never leaves it empty
// after a crash, and home.Clean removes the file when a run stops before
// its rename. It returns the path of the file.
func writeTemp(dir string, text []byte) (string, error) {
	file, err := os.CreateTemp(dir, ".tmp-php.ini-*")
	if err != nil {
		return "", fmt.Errorf("create a temporary php.ini in %s: %w", dir, err)
	}

	if err := errors.Join(writeSynced(file, text), file.Close()); err != nil {
		return "", fmt.Errorf("write %s: %w", file.Name(), errors.Join(err, os.Remove(file.Name())))
	}

	return file.Name(), nil
}

// writeSynced writes text to file and syncs it to disk.
func writeSynced(file *os.File, text []byte) error {
	if _, err := file.Write(text); err != nil {
		return err
	}

	return file.Sync()
}
