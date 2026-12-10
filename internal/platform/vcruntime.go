package platform

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
)

// vcRuntimeDLL is the file of the VC++ runtime whose linker version tells
// which runtime is installed.
const vcRuntimeDLL = "vcruntime140.dll"

// VCRuntime compares the VC++ runtime that a php.exe needs with the one
// installed.
type VCRuntime struct {
	// Needed is the runtime php.exe needs: its linker version, with the
	// minor version rounded down to its ten, like 14.40 for 14.44.
	Needed LinkerVersion
	// Installed is the linker version of vcruntime140.dll in the system
	// folder, zero when the file is missing.
	Installed LinkerVersion
	// Enough reports whether Installed serves Needed.
	Enough bool
}

// CheckVCRuntime reads the runtime that phpExe needs and the one installed
// in systemDir, and compares them as PHP does at startup: the runtime is
// enough when its major version is the same and its minor version, rounded
// down to its ten, is not lower. So a 14.50 runtime serves a PHP linked
// with 14.51, and a 14.44 runtime does not. A missing runtime is not
// enough, and no error.
func CheckVCRuntime(phpExe, systemDir string) (VCRuntime, error) {
	linker, err := ReadLinkerVersion(phpExe)
	if err != nil {
		return VCRuntime{}, fmt.Errorf("check the VC++ runtime: %w", err)
	}

	installed, err := ReadLinkerVersion(filepath.Join(systemDir, vcRuntimeDLL))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return VCRuntime{}, fmt.Errorf("check the VC++ runtime: %w", err)
	}

	needed := linker.roundDown()

	return VCRuntime{
		Needed:    needed,
		Installed: installed,
		Enough:    installed.Major == needed.Major && installed.roundDown().Minor >= needed.Minor,
	}, nil
}

// CheckSystemVCRuntime is CheckVCRuntime with the Windows system folder,
// where Windows keeps the runtime that every program loads. Outside
// Windows it returns an error that matches errors.ErrUnsupported.
func CheckSystemVCRuntime(phpExe string) (VCRuntime, error) {
	dir, err := SystemDir()
	if err != nil {
		return VCRuntime{}, fmt.Errorf("check the VC++ runtime: %w", err)
	}

	return CheckVCRuntime(phpExe, dir)
}

// roundDown returns v with its minor version rounded down to its ten, the
// precision at which PHP compares a runtime with its build: 14.44 becomes
// 14.40.
func (v LinkerVersion) roundDown() LinkerVersion {
	return LinkerVersion{Major: v.Major, Minor: v.Minor / 10 * 10}
}
