// Package home owns the folder where phpv keeps everything,
// %LOCALAPPDATA%\phpv or PHPV_HOME: the paths below it, the lock that lets
// one writer in at a time, writes that never leave half a file, the
// installed and the active versions, the staging and set-aside folders of
// install, update and uninstall, and the cleanup of what an interrupted run
// left. A folder made by the PowerShell phpv is read where it is.
package home

import (
	"cmp"
	"fmt"
	"path/filepath"
	"time"

	"github.com/joalvm/phpv/internal/platform"
)

// defaultLockWait is how long a second writer waits for the lock before it
// stops.
const defaultLockWait = 10 * time.Second

// defaultTempAge is how old a temporary entry of bin must be before Clean
// removes it.
const defaultTempAge = time.Minute

// Home is the folder where phpv keeps everything. app builds it once from
// the environment and hands it down. Every method derives its paths from
// the root, so a test points a Home at a temporary folder.
type Home struct {
	root           string
	lockWait       time.Duration
	busyWait       time.Duration
	tempAge        time.Duration
	productVersion func(path string) (string, error)
	left           func(path string, reason error)
}

// Options tunes a Home.
type Options struct {
	// LockWait is how long Lock waits while another writer holds the lock.
	// Zero means 10 seconds; a test sets a few milliseconds.
	LockWait time.Duration

	// BusyWait is how long Rename tries again a rename that Windows
	// refuses because a program holds a file. Zero means
	// platform.BusyWait, 2 seconds; a test sets a few milliseconds.
	BusyWait time.Duration

	// ProductVersion reads the product version of an executable, like
	// 8.5.13 for a php.exe: Clean tells which of the old folders of a
	// version holds its highest patch. Nil means
	// platform.ReadProductVersion; a test gives one that reads a fake
	// php.exe.
	ProductVersion func(path string) (string, error)

	// TempAge is how old a .tmp- entry of bin must be before Clean removes
	// it: another phpv writes the copy of its launcher and its own new
	// phpv.exe there without the lock, and renames them into place a moment
	// later. Zero means one minute; a test sets an age that its files pass
	// or fail.
	TempAge time.Duration

	// Left is called once for each entry that Clean leaves, in any folder,
	// and for a folder that Aside.Remove leaves, with its path and the
	// reason: the error of a removal that Windows denied because another
	// program uses the entry, or a reason that says the temporary entry of
	// bin is too young. Nil means nobody is told.
	Left func(path string, reason error)
}

// New returns the Home at root, an absolute path like the one Resolve
// returns. It touches nothing on disk.
func New(root string, opts Options) Home {
	productVersion := opts.ProductVersion
	if productVersion == nil {
		productVersion = platform.ReadProductVersion
	}

	left := opts.Left
	if left == nil {
		left = func(string, error) {}
	}

	return Home{
		root:           root,
		lockWait:       cmp.Or(opts.LockWait, defaultLockWait),
		busyWait:       cmp.Or(opts.BusyWait, platform.BusyWait),
		tempAge:        cmp.Or(opts.TempAge, defaultTempAge),
		productVersion: productVersion,
		left:           left,
	}
}

// Root returns the folder of the Home.
func (h Home) Root() string {
	return h.root
}

// Resolve returns the root folder of phpv, made absolute, from the
// environment that getenv reads: PHPV_HOME when it is not empty, or else
// the phpv folder of LOCALAPPDATA, where the PowerShell phpv kept its
// files. With neither, it returns ErrNoRoot.
func Resolve(getenv func(string) string) (string, error) {
	root := rootFromEnv(getenv)
	if root == "" {
		return "", ErrNoRoot
	}

	abs, err := filepath.Abs(root)
	if err != nil {
		return "", fmt.Errorf("make the phpv folder %s absolute: %w", root, err)
	}

	return abs, nil
}

func rootFromEnv(getenv func(string) string) string {
	if root := getenv("PHPV_HOME"); root != "" {
		return root
	}

	if local := getenv("LOCALAPPDATA"); local != "" {
		return filepath.Join(local, "phpv")
	}

	return ""
}
