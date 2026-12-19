package platform

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

// UserEnvironmentKey is the registry key, below HKEY_CURRENT_USER, where
// Windows keeps the user environment.
const UserEnvironmentKey = "Environment"

// pathValue is the registry value that holds the user PATH.
const pathValue = "Path"

// The message that tells every top-level window that the environment
// changed. x/sys/windows declares none of these.
const (
	hwndBroadcast   = 0xFFFF
	wmSettingChange = 0x001A
	smtoAbortIfHung = 0x0002
	// broadcastTimeout is how long, in milliseconds, each window may take
	// to answer before phpv stops waiting for it.
	broadcastTimeout = 1000
)

// UserEnv reads and changes the user environment that Windows keeps in a
// registry key below HKEY_CURRENT_USER.
type UserEnv struct {
	subkey string
	// expand expands the variables of a PATH entry, only to compare it.
	expand func(string) string
}

// NewUserEnv returns the user environment kept in
// HKEY_CURRENT_USER\<subkey>: UserEnvironmentKey in production, a
// throwaway key in tests. Every method of a UserEnv with an empty subkey
// returns ErrNoUserEnvKey; a subkey of spaces is a name, and Windows
// answers for it.
func NewUserEnv(subkey string) UserEnv {
	return UserEnv{subkey: subkey, expand: expandVariables}
}

// PrependPath adds each of dirs that the user PATH lacks, in the order
// given, right after the first entry that names the dir before it in that
// order, and at the front for the first dir, and reports whether it wrote.
// So the folders keep the order of dirs among themselves, and a folder that
// comes later never goes ahead of one that comes earlier. The PATH is read
// raw and written back as REG_EXPAND_SZ, so the variables of the other
// entries, like %USERPROFILE%, stay unexpanded, and its empty entries are
// dropped. A ; between double quotes belongs to its entry, which keeps its
// quotes. An entry names the same folder as a dir when both match without
// case, without a trailing \ and without double quotes, once their
// variables are expanded.
func (e UserEnv) PrependPath(dirs ...string) (bool, error) {
	return e.changePath(func(entries []string) ([]string, bool) {
		placed := slices.Clone(entries)

		for i, dir := range dirs {
			if e.hasFolder(placed, dir) {
				continue
			}

			// Every dir before this one is on the PATH by now, so the index
			// of the one right before it is always found. For the first dir
			// there is none, and -1 puts it at the front.
			before := -1
			if i > 0 {
				before = e.folderIndex(placed, dirs[i-1])
			}

			placed = slices.Insert(placed, before+1, dir)
		}

		return placed, len(placed) > len(entries)
	})
}

// RemoveFromPath takes out of the user PATH every entry that names one of
// dirs, with the comparison of PrependPath, keeps the others raw and in
// order, and reports whether it wrote.
func (e UserEnv) RemoveFromPath(dirs ...string) (bool, error) {
	return e.changePath(func(entries []string) ([]string, bool) {
		kept := slices.DeleteFunc(slices.Clone(entries), func(entry string) bool {
			return e.hasFolder(dirs, entry)
		})

		return kept, len(kept) < len(entries)
	})
}

// PathEntries returns the entries of the user PATH as the registry holds
// them, raw and in order, without the empty ones, as PrependPath reads
// them. A key with no PATH has no entries.
func (e UserEnv) PathEntries() (entries []string, err error) {
	key, err := e.open()
	if err != nil {
		return nil, err
	}

	defer func() { err = errors.Join(err, key.Close()) }()

	return readPath(key)
}

// HasPathFolder reports whether an entry of the user PATH names the
// folder dir, as PrependPath compares them, and writes nothing.
func (e UserEnv) HasPathFolder(dir string) (bool, error) {
	entries, err := e.PathEntries()
	if err != nil {
		return false, err
	}

	return e.hasFolder(entries, dir), nil
}

// SetVariable saves the user variable name as REG_EXPAND_SZ, like the
// PATH, so a value written with variables expands in new processes.
func (e UserEnv) SetVariable(name, value string) error {
	key, err := e.open()
	if err != nil {
		return err
	}

	return errors.Join(writeVariable(key, name, value), key.Close())
}

// SetFolderVariable saves the user variable name as SetVariable does,
// unless it names folder already, and reports whether it wrote. The
// variable names the folder when its value matches it as a PATH entry
// does: without case, without a trailing \, and with its variables
// expanded, so a value like %LOCALAPPDATA%\phpv stays as it is.
func (e UserEnv) SetFolderVariable(name, folder string) (written bool, err error) {
	key, err := e.open()
	if err != nil {
		return false, err
	}

	defer func() { err = errors.Join(err, key.Close()) }()

	raw, _, err := key.GetStringValue(name)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return false, fmt.Errorf("read the user variable %s: %w", name, err)
	}

	if err == nil && e.hasFolder([]string{raw}, folder) {
		return false, nil
	}

	if err := writeVariable(key, name, folder); err != nil {
		return false, err
	}

	return true, nil
}

// BroadcastEnvironmentChange tells every top-level window that the user
// environment changed, so new terminals and Explorer read it again; open
// terminals keep their old PATH. Each window gets broadcastTimeout to
// answer and a hung one gets none, so no window blocks phpv.
func BroadcastEnvironmentChange() error {
	sendMessageTimeout := windows.NewLazySystemDLL("user32.dll").NewProc("SendMessageTimeoutW")
	if err := sendMessageTimeout.Find(); err != nil {
		return fmt.Errorf("broadcast the change of the user environment: %w", err)
	}

	area, err := windows.UTF16PtrFromString("Environment")
	if err != nil {
		return fmt.Errorf("broadcast the change of the user environment: %w", err)
	}

	var result uintptr

	sent, _, err := sendMessageTimeout.Call(hwndBroadcast, wmSettingChange, 0,
		uintptr(unsafe.Pointer(area)), smtoAbortIfHung, broadcastTimeout,
		uintptr(unsafe.Pointer(&result)))
	if sent == 0 {
		return fmt.Errorf("broadcast the change of the user environment: %w", err)
	}

	return nil
}

// changePath reads the user PATH raw, lets change edit its entries, and
// writes them back only when change reports that it changed them.
func (e UserEnv) changePath(change func(entries []string) ([]string, bool)) (written bool, err error) {
	key, err := e.open()
	if err != nil {
		return false, err
	}

	defer func() { err = errors.Join(err, key.Close()) }()

	current, err := readPath(key)
	if err != nil {
		return false, err
	}

	entries, changed := change(current)
	if !changed {
		return false, nil
	}

	if err := key.SetExpandStringValue(pathValue, strings.Join(entries, ";")); err != nil {
		return false, fmt.Errorf("write the user PATH: %w", err)
	}

	return true, nil
}

// readPath returns the raw entries of the PATH in key, without the empty
// ones.
func readPath(key registry.Key) ([]string, error) {
	raw, _, err := key.GetStringValue(pathValue)
	if err != nil && !errors.Is(err, registry.ErrNotExist) {
		return nil, fmt.Errorf("read the user PATH: %w", err)
	}

	return splitPathList(raw), nil
}

// writeVariable saves the variable name in key as REG_EXPAND_SZ.
func writeVariable(key registry.Key, name, value string) error {
	if err := key.SetExpandStringValue(name, value); err != nil {
		return fmt.Errorf("write the user variable %s: %w", name, err)
	}

	return nil
}

// open opens the key of the user environment. Every method reaches the
// registry through it, so it refuses an empty key, the root of
// HKEY_CURRENT_USER, before it opens anything.
func (e UserEnv) open() (registry.Key, error) {
	if e.subkey == "" {
		return 0, ErrNoUserEnvKey
	}

	key, err := registry.OpenKey(registry.CURRENT_USER, e.subkey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return 0, fmt.Errorf(`open HKEY_CURRENT_USER\%s: %w`, e.subkey, err)
	}

	return key, nil
}

// hasFolder reports whether one of entries names the folder dir.
func (e UserEnv) hasFolder(entries []string, dir string) bool {
	return e.folderIndex(entries, dir) >= 0
}

// folderIndex returns the index of the first of entries that names the
// folder dir, or -1 when none does.
func (e UserEnv) folderIndex(entries []string, dir string) int {
	want := e.folderKey(dir)

	return slices.IndexFunc(entries, func(entry string) bool {
		return strings.EqualFold(e.folderKey(entry), want)
	})
}

// folderKey is what two entries that name the same folder share, but for
// case: no double quote, which Windows drops when it reads the PATH, their
// variables expanded and no trailing \.
func (e UserEnv) folderKey(entry string) string {
	return filepath.Clean(e.expand(strings.ReplaceAll(entry, `"`, "")))
}

// splitPathList splits a PATH at the ; that no pair of double quotes holds,
// as Windows reads it, and drops its empty entries. Each entry keeps its
// quotes. An odd double quote opens a run that ends with the value.
func splitPathList(raw string) []string {
	var entries []string

	start, quoted := 0, false

	for i, char := range raw {
		switch {
		case char == '"':
			quoted = !quoted
		case char == ';' && !quoted:
			entries = append(entries, raw[start:i])
			start = i + len(";")
		}
	}

	entries = append(entries, raw[start:])

	return slices.DeleteFunc(entries, func(entry string) bool {
		return entry == ""
	})
}

// expandVariables expands the %VARIABLES% of a PATH entry with the
// environment of phpv. An entry that does not expand is compared as it is
// written.
func expandVariables(entry string) string {
	expanded, err := registry.ExpandString(entry)
	if err != nil {
		return entry
	}

	return expanded
}
