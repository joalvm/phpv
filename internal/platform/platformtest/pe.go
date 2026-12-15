// Package platformtest writes the Windows binaries that tests read, so no
// binary enters the repository: the PE files of the tests of platform, and
// those of the fake PHP builds of later parts.
package platformtest

import (
	"cmp"
	"debug/pe"
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

// WritePE lays a file out the way a linker lays out a small image: the
// headers fill the first fileAlignment bytes, then comes one section,
// loaded at sectionAlignment.
const (
	fileAlignment    = 0x200
	sectionAlignment = 0x1000

	// dosHeaderSize is the size of the DOS header, which keeps the offset
	// of the PE signature at dosPEOffset. No DOS stub follows it.
	dosHeaderSize = 0x40
	dosPEOffset   = 0x3c

	magicPE32     = 0x10b
	magicPE32Plus = 0x20b

	// The image bases Visual C++ gives an executable.
	imageBasePE32     = 0x400000
	imageBasePE32Plus = 0x140000000

	numberOfDirectories = 16

	// bodySize is the code that starts the section, where every export
	// points: a ret, then int3 up to a 16-byte boundary. An export that
	// pointed inside the export table would forward to another DLL.
	bodySize = 16
)

// PE describes the file that WritePE writes. The zero value is a PE32+
// file for x64, built by linker 0.0, with no export table.
type PE struct {
	// LinkerMajor and LinkerMinor are the linker version of the optional
	// header: 14 and 44 for the 14.44 toolset of Visual Studio.
	LinkerMajor, LinkerMinor uint8
	// Exports are the names of the export table, which WritePE sorts as
	// the format needs. With none, the file has no export table.
	Exports []string
	// PE32 asks for a PE32 file for x86 instead of a PE32+ file for x64.
	PE32 bool
	// Machine is the machine of the file header, like
	// pe.IMAGE_FILE_MACHINE_ARM64. Zero keeps the machine of the format:
	// x64 for PE32+ and x86 for PE32. The optional header stays the one that
	// PE32 asks for.
	Machine uint16
}

// WritePE writes the file that p describes at path, and stops the test
// when it cannot.
func WritePE(tb testing.TB, path string, p PE) {
	tb.Helper()

	if err := os.WriteFile(path, p.Bytes(filepath.Base(path)), 0o600); err != nil {
		tb.Fatalf("write the PE file %s: %v", path, err)
	}
}

// Bytes returns the file that p describes, named dllName, like
// php_curl.dll, in its export table: what WritePE writes at a path with
// that name. A test puts it where it writes no file, like inside the zip
// of a fake build. The file holds its headers, then its section, which
// holds the body and, after it, the export table.
func (p PE) Bytes(dllName string) []byte {
	section := append([]byte{0xc3}, slices.Repeat([]byte{0xcc}, bodySize-1)...)

	var exports pe.DataDirectory
	if len(p.Exports) > 0 {
		exports.VirtualAddress = sectionAlignment + bodySize
		table := exportTable(exports.VirtualAddress, dllName, p.Exports)
		exports.Size = uint32(len(table))
		section = append(section, table...)
	}

	sectionSize := uint32(len(section))

	file := padTo(p.headers(sectionSize, exports), fileAlignment)
	file = append(file, section...)

	return padTo(file, fileAlignment+int(alignUp(sectionSize, fileAlignment)))
}

// headers returns the DOS header, the PE signature, the file header, the
// optional header and the section table.
func (p PE) headers(sectionSize uint32, exports pe.DataDirectory) []byte {
	machine, optional := p.optionalHeader(sectionSize, exports)

	file := make([]byte, dosHeaderSize)
	copy(file, "MZ")
	binary.LittleEndian.PutUint32(file[dosPEOffset:], dosHeaderSize)

	file = append(file, "PE\x00\x00"...)
	file = appendLE(file, &pe.FileHeader{
		Machine:              machine,
		NumberOfSections:     1,
		SizeOfOptionalHeader: uint16(binary.Size(optional)),
		Characteristics:      pe.IMAGE_FILE_EXECUTABLE_IMAGE,
	})
	file = appendLE(file, optional)

	return appendLE(file, &pe.SectionHeader32{
		Name:             [8]uint8{'.', 't', 'e', 'x', 't'},
		VirtualSize:      sectionSize,
		VirtualAddress:   sectionAlignment,
		SizeOfRawData:    alignUp(sectionSize, fileAlignment),
		PointerToRawData: fileAlignment,
		Characteristics:  pe.IMAGE_SCN_CNT_CODE | pe.IMAGE_SCN_MEM_EXECUTE | pe.IMAGE_SCN_MEM_READ,
	})
}

// optionalHeader returns the machine of the file header and the optional
// header that go with the format p asks for.
func (p PE) optionalHeader(sectionSize uint32, exports pe.DataDirectory) (uint16, any) {
	if p.PE32 {
		return cmp.Or(p.Machine, pe.IMAGE_FILE_MACHINE_I386), p.optionalHeader32(sectionSize, exports)
	}

	return cmp.Or(p.Machine, pe.IMAGE_FILE_MACHINE_AMD64), p.optionalHeader64(sectionSize, exports)
}

func (p PE) optionalHeader32(sectionSize uint32, exports pe.DataDirectory) *pe.OptionalHeader32 {
	return &pe.OptionalHeader32{
		Magic:               magicPE32,
		MajorLinkerVersion:  p.LinkerMajor,
		MinorLinkerVersion:  p.LinkerMinor,
		SizeOfCode:          alignUp(sectionSize, fileAlignment),
		BaseOfCode:          sectionAlignment,
		ImageBase:           imageBasePE32,
		SectionAlignment:    sectionAlignment,
		FileAlignment:       fileAlignment,
		SizeOfImage:         sectionAlignment + alignUp(sectionSize, sectionAlignment),
		SizeOfHeaders:       fileAlignment,
		Subsystem:           pe.IMAGE_SUBSYSTEM_WINDOWS_CUI,
		NumberOfRvaAndSizes: numberOfDirectories,
		DataDirectory:       [numberOfDirectories]pe.DataDirectory{pe.IMAGE_DIRECTORY_ENTRY_EXPORT: exports},
	}
}

func (p PE) optionalHeader64(sectionSize uint32, exports pe.DataDirectory) *pe.OptionalHeader64 {
	return &pe.OptionalHeader64{
		Magic:               magicPE32Plus,
		MajorLinkerVersion:  p.LinkerMajor,
		MinorLinkerVersion:  p.LinkerMinor,
		SizeOfCode:          alignUp(sectionSize, fileAlignment),
		BaseOfCode:          sectionAlignment,
		ImageBase:           imageBasePE32Plus,
		SectionAlignment:    sectionAlignment,
		FileAlignment:       fileAlignment,
		SizeOfImage:         sectionAlignment + alignUp(sectionSize, sectionAlignment),
		SizeOfHeaders:       fileAlignment,
		Subsystem:           pe.IMAGE_SUBSYSTEM_WINDOWS_CUI,
		NumberOfRvaAndSizes: numberOfDirectories,
		DataDirectory:       [numberOfDirectories]pe.DataDirectory{pe.IMAGE_DIRECTORY_ENTRY_EXPORT: exports},
	}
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

// exportTable returns the export table that starts at rva: its directory,
// its address, name and ordinal tables, then its strings. The names are
// sorted, as the binary search of the loader needs, and every export
// points at the body that starts the section.
func exportTable(rva uint32, dllName string, exports []string) []byte {
	names := slices.Sorted(slices.Values(exports))
	count := uint32(len(names))

	functions := rva + uint32(binary.Size(exportDirectory{}))
	nameTable := functions + 4*count
	ordinals := nameTable + 4*count
	text := ordinals + 2*count

	table := appendLE(nil, &exportDirectory{
		Name:                  text,
		Base:                  1,
		NumberOfFunctions:     count,
		NumberOfNames:         count,
		AddressOfFunctions:    functions,
		AddressOfNames:        nameTable,
		AddressOfNameOrdinals: ordinals,
	})

	for range names {
		table = binary.LittleEndian.AppendUint32(table, sectionAlignment)
	}

	next := text + uint32(len(dllName)) + 1
	for _, name := range names {
		table = binary.LittleEndian.AppendUint32(table, next)
		next += uint32(len(name)) + 1
	}

	for i := range names {
		table = binary.LittleEndian.AppendUint16(table, uint16(i))
	}

	for _, value := range slices.Concat([]string{dllName}, names) {
		table = append(append(table, value...), 0)
	}

	return table
}

// alignUp rounds size up to a multiple of alignment.
func alignUp(size, alignment uint32) uint32 {
	return (size + alignment - 1) / alignment * alignment
}

// padTo pads b with zeros up to size bytes.
func padTo(b []byte, size int) []byte {
	return append(b, make([]byte, size-len(b))...)
}

// appendLE appends the little-endian encoding of v. Only a value that is
// not fixed-size fails to encode, and this file passes none: a failure is
// a bug here, never a fault of the test.
func appendLE(b []byte, v any) []byte {
	b, err := binary.Append(b, binary.LittleEndian, v)
	if err != nil {
		panic(err)
	}

	return b
}
