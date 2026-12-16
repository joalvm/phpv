package platform

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"

	"golang.org/x/sys/windows"
)

// ntPathPrefix starts the substitute name of a junction: the NT form of an
// absolute path, which Windows follows without parsing it again.
const ntPathPrefix = `\??\`

// mountPointHeaderSize is the size of mountPointHeader: the names of a
// junction start there.
const mountPointHeaderSize = 16

// mountPointHeader is the fixed start of a junction's reparse data, as
// Windows lays it out. The names follow it, each ended by a NUL: the
// substitute name, which Windows follows, then the print name, which tools
// like dir show. Offsets and lengths count bytes, and offsets start where
// the names start.
type mountPointHeader struct {
	Tag uint32
	// DataLength counts the bytes after Reserved.
	DataLength       uint16
	Reserved         uint16
	SubstituteOffset uint16
	SubstituteLength uint16
	PrintOffset      uint16
	PrintLength      uint16
}

// SetJunction points the junction link at target, the absolute path of an
// existing folder. A missing link is created. An existing junction gets
// its target rewritten in place, in one step, so link never goes missing
// while it switches. An empty folder becomes the junction: it holds nothing
// to lose, and a phpv that ended while it created current leaves one. When
// link is a folder that holds something, a file or a symbolic link,
// SetJunction returns a *NotJunctionError and touches nothing.
func SetJunction(link, target string) error {
	if err := checkJunctionTarget(target); err != nil {
		return fmt.Errorf("set the junction %s: %w", link, err)
	}

	data, err := mountPointData(filepath.Clean(target))
	if err != nil {
		return fmt.Errorf("set the junction %s: %w", link, err)
	}

	err = rewriteJunction(link, data)
	if errors.Is(err, fs.ErrNotExist) {
		err = createJunction(link, data)
	}

	if err != nil {
		return fmt.Errorf("set the junction %s: %w", link, err)
	}

	return nil
}

// ReadJunction returns the target of the junction link. A missing link is
// an error that matches fs.ErrNotExist, and anything but a junction is a
// *NotJunctionError.
func ReadJunction(link string) (string, error) {
	target, err := readJunction(link)
	if err != nil {
		return "", fmt.Errorf("read the junction %s: %w", link, err)
	}

	return target, nil
}

func readJunction(link string) (target string, err error) {
	handle, err := openReparsePoint(link, 0)
	if err != nil {
		return "", err
	}

	defer func() { err = errors.Join(err, windows.CloseHandle(handle)) }()

	return readMountPoint(handle, link)
}

// rewriteJunction gives link, a junction or an empty folder, new reparse
// data. It checks what link is through the handle it writes with, so
// nothing can take its place in between. Windows itself refuses the data
// for anything else: a folder that holds something, a file, and a reparse
// point of another kind.
func rewriteJunction(link string, data []byte) (err error) {
	handle, err := openReparsePoint(link, windows.GENERIC_WRITE)
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, windows.CloseHandle(handle)) }()

	_, err = readMountPoint(handle, link)

	notJunction, isNotJunction := errors.AsType[*NotJunctionError](err)
	if err != nil && !isNotJunction {
		return err
	}

	if err := setReparseData(handle, data); err != nil && !isNotJunction {
		return err
	} else if err != nil {
		return notJunction
	}

	return nil
}

// createJunction creates link as an empty folder and turns it into a
// junction. When that fails, it removes the folder, so nothing is left.
func createJunction(link string, data []byte) error {
	if err := os.Mkdir(link, 0o750); err != nil {
		return err
	}

	if err := writeNewJunction(link, data); err != nil {
		return errors.Join(err, os.Remove(link))
	}

	return nil
}

func writeNewJunction(link string, data []byte) (err error) {
	handle, err := openReparsePoint(link, windows.GENERIC_WRITE)
	if err != nil {
		return err
	}

	defer func() { err = errors.Join(err, windows.CloseHandle(handle)) }()

	return setReparseData(handle, data)
}

// openReparsePoint opens path itself, never the folder it points to, and
// lets other processes keep reading, writing and deleting it.
func openReparsePoint(path string, access uint32) (windows.Handle, error) {
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}

	const share = windows.FILE_SHARE_READ | windows.FILE_SHARE_WRITE | windows.FILE_SHARE_DELETE

	const flags = windows.FILE_FLAG_OPEN_REPARSE_POINT | windows.FILE_FLAG_BACKUP_SEMANTICS

	return windows.CreateFile(name, access, share, nil, windows.OPEN_EXISTING, flags, 0)
}

// readMountPoint returns the target of the junction open at handle, or a
// *NotJunctionError for link when it is anything else.
func readMountPoint(handle windows.Handle, link string) (string, error) {
	data := make([]byte, windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE)

	var size uint32

	err := windows.DeviceIoControl(handle, windows.FSCTL_GET_REPARSE_POINT, nil, 0,
		&data[0], uint32(len(data)), &size, nil)
	if errors.Is(err, windows.ERROR_NOT_A_REPARSE_POINT) {
		return "", &NotJunctionError{Path: link}
	}

	if err != nil {
		return "", err
	}

	data = data[:size]
	if len(data) < 4 || binary.LittleEndian.Uint32(data) != windows.IO_REPARSE_TAG_MOUNT_POINT {
		return "", &NotJunctionError{Path: link}
	}

	return mountPointTarget(data)
}

func setReparseData(handle windows.Handle, data []byte) error {
	var size uint32

	return windows.DeviceIoControl(handle, windows.FSCTL_SET_REPARSE_POINT,
		&data[0], uint32(len(data)), nil, 0, &size, nil)
}

// mountPointData returns the reparse data of a junction to target.
func mountPointData(target string) ([]byte, error) {
	substitute := utf16.Encode([]rune(ntPathPrefix + target + "\x00"))
	printName := utf16.Encode([]rune(target + "\x00"))
	names := append(substitute, printName...)

	header := mountPointHeader{
		Tag:              windows.IO_REPARSE_TAG_MOUNT_POINT,
		DataLength:       uint16(mountPointHeaderSize - 8 + 2*len(names)),
		SubstituteLength: uint16(2 * (len(substitute) - 1)),
		PrintOffset:      uint16(2 * len(substitute)),
		PrintLength:      uint16(2 * (len(printName) - 1)),
	}

	data, err := binary.Append(nil, binary.LittleEndian, header)
	if err != nil {
		return nil, err
	}

	return binary.Append(data, binary.LittleEndian, names)
}

// mountPointTarget returns the target that the reparse data of a junction
// names, in the form a user writes: \??\C:\phpv becomes C:\phpv.
func mountPointTarget(data []byte) (string, error) {
	var header mountPointHeader
	if _, err := binary.Decode(data, binary.LittleEndian, &header); err != nil {
		return "", fmt.Errorf("decode the reparse data: %w", err)
	}

	names := data[mountPointHeaderSize:]

	start := int(header.SubstituteOffset)
	if start+int(header.SubstituteLength) > len(names) {
		return "", errors.New("the substitute name runs past the reparse data")
	}

	units := make([]uint16, header.SubstituteLength/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(names[start+2*i:])
	}

	return strings.TrimPrefix(string(utf16.Decode(units)), ntPathPrefix), nil
}
