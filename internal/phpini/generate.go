package phpini

import (
	"context"
	"errors"
	"fmt"
	"os"
)

// GenerateResult is what Generate did.
type GenerateResult struct {
	// Skipped are the extensions that the global layer turns on and the
	// build lacks.
	Skipped []SkippedExtension
}

// Generate writes dir\php.ini for the PHP build of minor in dir, a staging
// folder or the folder of an installed version, from the current layers.
// Its extension_dir is ext, which PHP reads beside the php.exe of dir, so
// a staged build is checked against its own DLLs, and the same php.ini
// serves the version folder once the build takes its place (phpv install,
// step 4). Generate writes the file to a .tmp- file of dir, checks it, and
// renames it to php.ini. When PHP does not start cleanly with it, Generate
// writes no php.ini and returns a *CheckError. The caller holds the lock,
// as install and update hold it for their whole run.
func (s *Service) Generate(ctx context.Context, minor, dir string) (GenerateResult, error) {
	global, version, err := s.readLayers(minor)
	if err != nil {
		return GenerateResult{}, err
	}

	b := build{minor: minor, dir: dir, wait: s.phpWait}

	base, merged, err := b.mergeLayers(global, version)
	if err != nil {
		return GenerateResult{}, err
	}

	skipped, err := b.withoutBuiltIn(ctx, merged.skipped)
	if err != nil {
		return GenerateResult{}, err
	}

	checked, err := b.stageIni(ctx, render(base, merged))
	if err != nil {
		return GenerateResult{}, err
	}

	if err := s.home.Rename(checked, b.iniPath()); err != nil {
		return GenerateResult{}, fmt.Errorf("write the php.ini of %s: %w", minor, errors.Join(err, os.Remove(checked)))
	}

	return GenerateResult{Skipped: skipped}, nil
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
