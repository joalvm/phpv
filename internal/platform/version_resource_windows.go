package platform

import (
	"encoding/binary"
	"errors"
	"fmt"
	"unsafe"

	"golang.org/x/sys/windows"
)

// readVersionString reads the string called name, like ProductVersion, from
// the version resource of the file at path, in the language that the
// resource lists first, as Windows shows it in the properties of the file.
func readVersionString(path, name string) (string, error) {
	size, err := windows.GetFileVersionInfoSize(path, nil)
	if err != nil {
		return "", err
	}

	info := make([]byte, size)
	if err := windows.GetFileVersionInfo(path, 0, size, unsafe.Pointer(&info[0])); err != nil {
		return "", err
	}

	translation, err := queryValue(info, `\VarFileInfo\Translation`, 1)
	if err != nil {
		return "", err
	}

	if len(translation) < 4 {
		return "", errors.New("the version resource names no language")
	}

	language, codePage := binary.LittleEndian.Uint16(translation), binary.LittleEndian.Uint16(translation[2:])

	value, err := queryValue(info, fmt.Sprintf(`\StringFileInfo\%04x%04x\%s`, language, codePage, name), 2)
	if err != nil {
		return "", err
	}

	return utf16String(value), nil
}

// queryValue returns the bytes of the value at subBlock of info, a version
// resource that GetFileVersionInfo filled. unit is the size of what the
// length that VerQueryValue gives counts: 1 for bytes, 2 for UTF-16
// characters.
func queryValue(info []byte, subBlock string, unit uintptr) ([]byte, error) {
	var (
		value  unsafe.Pointer
		length uint32
	)

	block := unsafe.Pointer(&info[0])
	if err := windows.VerQueryValue(block, subBlock, unsafe.Pointer(&value), &length); err != nil {
		return nil, fmt.Errorf("find %s: %w", subBlock, err)
	}

	// VerQueryValue points inside info, but takes the length from the
	// resource: a broken one must not make phpv read past info.
	start := uintptr(value) - uintptr(block)
	end := start + uintptr(length)*unit

	if start > uintptr(len(info)) || end > uintptr(len(info)) || end < start {
		return nil, fmt.Errorf("%s runs past the version resource", subBlock)
	}

	return info[start:end], nil
}

// utf16String decodes b, little-endian UTF-16, up to its first NUL.
func utf16String(b []byte) string {
	units := make([]uint16, len(b)/2)
	for i := range units {
		units[i] = binary.LittleEndian.Uint16(b[2*i:])
	}

	return windows.UTF16ToString(units)
}
