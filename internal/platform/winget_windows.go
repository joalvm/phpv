package platform

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// UninstallKey is the registry key, below HKEY_CURRENT_USER and below
// HKEY_LOCAL_MACHINE, where Windows lists the programs installed for one
// user and for every user. WinGet lists there each portable package it
// installs.
const UninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall`

// The values of the uninstall entry that WinGet writes for a portable
// package: the identifier of the package, and the folder it put the package
// in, which winget install --location may choose. For a zip, WinGet records
// the files of the package in that folder, and no value holds the path of
// the program.
const (
	wingetIDValue        = "WinGetPackageIdentifier"
	installLocationValue = "InstallLocation"
)

// WinGetPackages tells which WinGet package installed a program, from the
// uninstall entries that WinGet writes below a registry key.
type WinGetPackages struct {
	subkey string
}

// NewWinGetPackages returns the WinGet packages listed below subkey, in
// HKEY_CURRENT_USER and in HKEY_LOCAL_MACHINE: UninstallKey in production,
// a throwaway key in tests.
func NewWinGetPackages(subkey string) WinGetPackages {
	return WinGetPackages{subkey: subkey}
}

// uninstallView is one place where WinGet writes an uninstall entry: a root
// of the registry, in one of its views.
type uninstallView struct {
	root   registry.Key
	access uint32
	name   string
}

// uninstallViews returns where WinGet writes the uninstall entry of a
// portable package: below HKEY_CURRENT_USER for one user, and below
// HKEY_LOCAL_MACHINE for every user, in the 64-bit view for an x64 package
// and in the 32-bit view for any other.
func uninstallViews() []uninstallView {
	return []uninstallView{
		{root: registry.CURRENT_USER, access: registry.WOW64_64KEY, name: "HKEY_CURRENT_USER"},
		{root: registry.LOCAL_MACHINE, access: registry.WOW64_64KEY, name: "HKEY_LOCAL_MACHINE"},
		{root: registry.LOCAL_MACHINE, access: registry.WOW64_32KEY, name: "HKEY_LOCAL_MACHINE (32-bit)"},
	}
}

// Of returns the identifier of the WinGet package, like joalvm.phpv, whose
// folder holds the program at exe, and "" when no package's folder does.
// It follows first the symbolic link that WinGet's Links folder puts on
// the PATH. An entry whose values are not text is no package of WinGet,
// which writes both as text.
func (w WinGetPackages) Of(exe string) (string, error) {
	exe = longPath(exe)

	for _, view := range uninstallViews() {
		id, err := w.find(view, exe)
		if err != nil || id != "" {
			return id, err
		}
	}

	return "", nil
}

// find returns the identifier of the package whose folder holds exe, among
// the entries of view, and "" when view has no such key.
func (w WinGetPackages) find(view uninstallView, exe string) (id string, err error) {
	key, err := registry.OpenKey(view.root, w.subkey, registry.ENUMERATE_SUB_KEYS|view.access)
	if errors.Is(err, registry.ErrNotExist) {
		return "", nil
	}

	if err != nil {
		return "", fmt.Errorf(`open %s\%s: %w`, view.name, w.subkey, err)
	}

	defer func() { err = errors.Join(err, key.Close()) }()

	names, err := key.ReadSubKeyNames(-1)
	if err != nil {
		return "", fmt.Errorf(`list the entries of %s\%s: %w`, view.name, w.subkey, err)
	}

	for _, name := range names {
		entryID, location, err := readEntry(key, name, view.access)
		if err != nil {
			return "", fmt.Errorf(`read the entry %s of %s\%s: %w`, name, view.name, w.subkey, err)
		}

		if entryID != "" && folderHolds(location, exe) {
			return entryID, nil
		}
	}

	return "", nil
}

// readEntry returns the package identifier and the folder of the uninstall
// entry name below key, each "" when the entry lacks it as text. An entry
// that another program keeps from the user, or that went away between the
// listing and the read, reads as empty: WinGet installed no package of this
// user there.
func readEntry(key registry.Key, name string, access uint32) (id, location string, err error) {
	entry, err := registry.OpenKey(key, name, registry.QUERY_VALUE|access)
	if errors.Is(err, registry.ErrNotExist) || errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		return "", "", nil
	}

	if err != nil {
		return "", "", err
	}

	defer func() { err = errors.Join(err, entry.Close()) }()

	if id, err = textValue(entry, wingetIDValue); err != nil || id == "" {
		return "", "", err
	}

	location, err = textValue(entry, installLocationValue)

	return id, location, err
}

// textValue returns the text of the value name of key, and "" when key has
// no such value or holds no text in it.
func textValue(key registry.Key, name string) (string, error) {
	value, _, err := key.GetStringValue(name)
	if err != nil && !errors.Is(err, registry.ErrNotExist) && !errors.Is(err, registry.ErrUnexpectedType) {
		return "", err
	}

	return value, nil
}

// folderHolds reports whether folder holds the program at exe, at any
// depth. The paths compare without case, as Windows names them, the folder
// may end in a backslash, and either may use 8.3 short names, like
// RUNNER~1, since both compare as longPath returns them.
func folderHolds(folder, exe string) bool {
	if folder == "" {
		return false
	}

	folder = longPath(filepath.Clean(folder))

	for dir := filepath.Dir(exe); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if strings.EqualFold(dir, folder) {
			return true
		}
	}

	return false
}

// longPath returns path with its links followed and its 8.3 short names
// spelled out, as filepath.EvalSymlinks gives it, and path as it is when it
// does not resolve, like a folder that no longer exists.
func longPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return resolved
	}

	return path
}
