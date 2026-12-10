package phpini

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"github.com/joalvm/phpv/internal/home"
)

// GenerateResult is what Generate did.
type GenerateResult struct {
	// Skipped are the extensions that the global layer turns on and the
	// build lacks.
	Skipped []SkippedExtension
}

// Generate writes dir\php.ini for the PHP build of minor in dir, a staging
// folder or the folder of an installed version, from the current layers.
// Its extension_dir is the final folder, versions\<minor>\ext, but the
// startup check runs on a copy whose extension_dir is dir\ext, so a staged
// build is checked against its own DLLs (phpv install, step 4.4). That copy
// is a .tmp- file of dir, removed after the check. When PHP does not start
// cleanly with it, Generate writes no php.ini and returns a *CheckError.
// The caller holds the lock, as install and update hold it for their whole
// run.
func (s *Service) Generate(ctx context.Context, minor, dir string) (GenerateResult, error) {
	final, err := s.home.VersionPath(minor)
	if err != nil {
		return GenerateResult{}, err
	}

	global, version, err := s.readLayers(minor)
	if err != nil {
		return GenerateResult{}, err
	}

	b := build{minor: minor, dir: dir}

	base, merged, err := b.mergeLayers(global, version)
	if err != nil {
		return GenerateResult{}, err
	}

	checked, err := b.stageIni(ctx, render(base, b.extDir(), merged))
	if err != nil {
		return GenerateResult{}, err
	}

	if err := os.Remove(checked); err != nil {
		return GenerateResult{}, fmt.Errorf("remove the checked copy of the php.ini of %s: %w", minor, err)
	}

	if err := home.WriteFile(b.iniPath(), render(base, filepath.Join(final, "ext"), merged)); err != nil {
		return GenerateResult{}, err
	}

	return GenerateResult{Skipped: merged.skipped}, nil
}

// readLayers reads the global layer and the layer of minor from their
// files.
func (s *Service) readLayers(minor string) (Layer, Layer, error) {
	path, err := s.home.LayerPath(minor)
	if err != nil {
		return Layer{}, Layer{}, err
	}

	global, err := ReadLayer(s.home.GlobalLayerPath())
	if err != nil {
		return Layer{}, Layer{}, err
	}

	version, err := ReadLayer(path)
	if err != nil {
		return Layer{}, Layer{}, err
	}

	return global, version, nil
}
