package platform

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"slices"
	"strconv"
)

// LinkerVersion is the version of the linker that built a PE file. A
// Visual C++ build carries the version of its toolset, like 14.44, which
// is also the VC++ runtime the file needs.
type LinkerVersion struct {
	Major int
	Minor int
}

// String returns the version the way Visual Studio names its toolsets,
// like 14.44.
func (v LinkerVersion) String() string {
	return strconv.Itoa(v.Major) + "." + strconv.Itoa(v.Minor)
}

// ReadLinkerVersion returns the linker version that the optional header of
// the PE32 or PE32+ file at path holds.
func ReadLinkerVersion(path string) (LinkerVersion, error) {
	version, err := readImage(path, linkerVersion)
	if err != nil {
		return LinkerVersion{}, fmt.Errorf("read the linker version of %s: %w", path, err)
	}

	return version, nil
}

// ReadExports returns the names of the export table of the PE file at
// path, sorted. A file with no export table has no names; a table that
// points outside the file is an error.
func ReadExports(path string) ([]string, error) {
	names, err := readImage(path, exportNames)
	if err != nil {
		return nil, fmt.Errorf("read the exports of %s: %w", path, err)
	}

	// The format keeps the name table sorted, but nothing forces a linker
	// to.
	slices.Sort(names)

	return names, nil
}

// readImage opens the PE file at path and hands it to read.
func readImage[T any](path string, read func(file *pe.File) (T, error)) (result T, err error) {
	file, err := pe.Open(path)
	if err != nil {
		return result, err
	}

	defer func() { err = errors.Join(err, file.Close()) }()

	return read(file)
}

// optionalHeader holds what phpv reads from the optional header, which a
// PE32 and a PE32+ file keep at different offsets.
type optionalHeader struct {
	linker  LinkerVersion
	exports pe.DataDirectory
}

// readOptionalHeader returns the optional header of file. debug/pe also
// opens a COFF object file, which has none: it is no PE image.
func readOptionalHeader(file *pe.File) (optionalHeader, error) {
	switch header := file.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		return newOptionalHeader(header.MajorLinkerVersion, header.MinorLinkerVersion, header.DataDirectory), nil
	case *pe.OptionalHeader64:
		return newOptionalHeader(header.MajorLinkerVersion, header.MinorLinkerVersion, header.DataDirectory), nil
	default:
		return optionalHeader{}, errors.New("no optional header: not a PE image")
	}
}

func newOptionalHeader(major, minor uint8, directories [16]pe.DataDirectory) optionalHeader {
	return optionalHeader{
		linker:  LinkerVersion{Major: int(major), Minor: int(minor)},
		exports: directories[pe.IMAGE_DIRECTORY_ENTRY_EXPORT],
	}
}

func linkerVersion(file *pe.File) (LinkerVersion, error) {
	header, err := readOptionalHeader(file)
	if err != nil {
		return LinkerVersion{}, err
	}

	return header.linker, nil
}

// exportDirectory is IMAGE_EXPORT_DIRECTORY, the start of an export table.
type exportDirectory struct {
	Characteristics       uint32
	TimeDateStamp         uint32
	MajorVersion          uint16
	MinorVersion          uint16
	Name                  uint32
	Base                  uint32
	NumberOfFunctions     uint32
	NumberOfNames         uint32
	AddressOfFunctions    uint32
	AddressOfNames        uint32
	AddressOfNameOrdinals uint32
}

// exportNames returns the names of the export table of file, in the order
// of its name table.
func exportNames(file *pe.File) ([]string, error) {
	header, err := readOptionalHeader(file)
	if err != nil {
		return nil, err
	}

	if header.exports.VirtualAddress == 0 {
		return nil, nil
	}

	image := newImageData(file.Sections)

	var directory exportDirectory
	if err := image.decode(header.exports.VirtualAddress, &directory); err != nil {
		return nil, fmt.Errorf("read the export directory: %w", err)
	}

	pointers, err := image.uint32s(directory.AddressOfNames, directory.NumberOfNames)
	if err != nil {
		return nil, fmt.Errorf("read the export name table: %w", err)
	}

	names := make([]string, 0, len(pointers))

	for _, pointer := range pointers {
		name, err := image.cString(pointer)
		if err != nil {
			return nil, fmt.Errorf("read an export name: %w", err)
		}

		names = append(names, name)
	}

	return names, nil
}

// imageData reads a PE image by RVA, the address a byte has once the image
// is loaded, from the raw data of the section that holds it. Every read
// stays inside that section, so a table that points elsewhere is an error,
// never a panic.
type imageData struct {
	sections []*pe.Section
	// raw holds the raw data of each section, read on first use.
	raw [][]byte
}

func newImageData(sections []*pe.Section) *imageData {
	return &imageData{sections: sections, raw: make([][]byte, len(sections))}
}

// from returns the raw data from rva to the end of its section.
func (d *imageData) from(rva uint32) ([]byte, error) {
	for i, section := range d.sections {
		if rva < section.VirtualAddress || rva-section.VirtualAddress >= section.Size {
			continue
		}

		raw, err := d.sectionData(i)
		if err != nil {
			return nil, err
		}

		// Data reads the whole raw data or fails; min keeps a short read
		// from panicking anyway.
		return raw[min(int64(rva-section.VirtualAddress), int64(len(raw))):], nil
	}

	return nil, fmt.Errorf("RVA %#x is outside every section", rva)
}

func (d *imageData) sectionData(i int) ([]byte, error) {
	if d.raw[i] != nil {
		return d.raw[i], nil
	}

	raw, err := d.sections[i].Data()
	if err != nil {
		return nil, fmt.Errorf("read the section %s: %w", d.sections[i].Name, err)
	}

	d.raw[i] = raw

	return raw, nil
}

// decode reads the fixed-size value v at rva.
func (d *imageData) decode(rva uint32, v any) error {
	raw, err := d.from(rva)
	if err != nil {
		return err
	}

	if _, err := binary.Decode(raw, binary.LittleEndian, v); err != nil {
		return fmt.Errorf("the data at RVA %#x runs past its section: %w", rva, err)
	}

	return nil
}

// uint32s reads count values at rva. It checks count against the section
// before it allocates, so a count that no file holds costs nothing.
func (d *imageData) uint32s(rva, count uint32) ([]uint32, error) {
	raw, err := d.from(rva)
	if err != nil {
		return nil, err
	}

	if uint64(count) > uint64(len(raw))/4 {
		return nil, fmt.Errorf("%d entries at RVA %#x run past their section", count, rva)
	}

	values := make([]uint32, count)
	for i := range values {
		values[i] = binary.LittleEndian.Uint32(raw[4*i:])
	}

	return values, nil
}

// cString reads the string at rva, which ends with a NUL inside its
// section.
func (d *imageData) cString(rva uint32) (string, error) {
	raw, err := d.from(rva)
	if err != nil {
		return "", err
	}

	end := bytes.IndexByte(raw, 0)
	if end < 0 {
		return "", fmt.Errorf("the string at RVA %#x runs past its section", rva)
	}

	return string(raw[:end]), nil
}
