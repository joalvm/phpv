package platform

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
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

// ErrNotPE is what ReadArchitecture, ReadLinkerVersion and ReadExports
// report, wrapped, for a file that is no PE file: one that has no DOS
// header, no PE signature, no file header or no optional header, or that
// is cut inside them.
var ErrNotPE = errors.New("not a PE file")

// Where the headers of a PE file keep what ReadArchitecture reads: the DOS
// header holds the offset of the PE signature at peOffsetField, and the
// file header, which comes right after the signature, starts with the
// machine.
const (
	dosHeaderSize = 0x40
	peOffsetField = 0x3c
	peSignature   = "PE\x00\x00"
	machineSize   = 2
)

// ReadArchitecture returns the architecture of the PE file at path, named
// the way GOARCH names it: amd64, arm64 or 386. Any other machine comes as
// its number in hexadecimal, like 0x01c4. A file that is no PE file is an
// error that matches ErrNotPE.
//
// It reads the DOS and file headers by hand, because debug/pe refuses a
// machine it does not know, and a file for such a machine is still a PE file.
func ReadArchitecture(path string) (string, error) {
	machine, err := readMachine(path)
	if err != nil {
		return "", fmt.Errorf("read the architecture of %s: %w", path, err)
	}

	switch machine {
	case pe.IMAGE_FILE_MACHINE_AMD64:
		return "amd64", nil
	case pe.IMAGE_FILE_MACHINE_ARM64:
		return "arm64", nil
	case pe.IMAGE_FILE_MACHINE_I386:
		return "386", nil
	default:
		return fmt.Sprintf("0x%04x", machine), nil
	}
}

// readMachine returns the machine of the file header of the PE file at path.
func readMachine(path string) (machine uint16, err error) {
	file, err := os.Open(path)
	if err != nil {
		return 0, err
	}

	defer func() { err = errors.Join(err, file.Close()) }()

	var dos [dosHeaderSize]byte
	if err := readAt(file, dos[:], 0); err != nil {
		return 0, err
	}

	if !bytes.HasPrefix(dos[:], []byte("MZ")) {
		return 0, ErrNotPE
	}

	header := make([]byte, len(peSignature)+machineSize)
	if err := readAt(file, header, int64(binary.LittleEndian.Uint32(dos[peOffsetField:]))); err != nil {
		return 0, err
	}

	if !bytes.HasPrefix(header, []byte(peSignature)) {
		return 0, ErrNotPE
	}

	return binary.LittleEndian.Uint16(header[len(peSignature):]), nil
}

// readAt fills buf from file at offset. A file that ends first is no PE
// file.
func readAt(file *os.File, buf []byte, offset int64) error {
	_, err := file.ReadAt(buf, offset)
	if errors.Is(err, io.EOF) {
		return ErrNotPE
	}

	return err
}

// readImage opens the PE file at path and hands it to read. A file that
// debug/pe cannot parse is an error that matches ErrNotPE; one that cannot be
// opened is not.
func readImage[T any](path string, read func(file *pe.File) (T, error)) (result T, err error) {
	source, err := os.Open(path)
	if err != nil {
		return result, err
	}

	defer func() { err = errors.Join(err, source.Close()) }()

	file, err := pe.NewFile(source)
	if err != nil {
		return result, fmt.Errorf("%w: %w", ErrNotPE, err)
	}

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
		return optionalHeader{}, fmt.Errorf("no optional header: %w", ErrNotPE)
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
