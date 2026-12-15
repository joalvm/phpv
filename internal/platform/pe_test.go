package platform

import (
	"bytes"
	"debug/pe"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform/platformtest"
)

// Offsets the attacks below change: where the DOS header keeps the offset
// of the PE signature, and two fields of the export directory.
const (
	dosPEOffset          = 0x3c
	exportNumberOfNames  = 24
	exportAddressOfNames = 32
)

func TestReadLinkerVersion_ReadsPE32AndPE32Plus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file platformtest.PE
		want LinkerVersion
	}{
		{
			name: "PE32_plus_14_44",
			file: platformtest.PE{LinkerMajor: 14, LinkerMinor: 44},
			want: LinkerVersion{Major: 14, Minor: 44},
		},
		{
			name: "PE32_plus_14_51",
			file: platformtest.PE{LinkerMajor: 14, LinkerMinor: 51},
			want: LinkerVersion{Major: 14, Minor: 51},
		},
		{
			name: "PE32_14_44",
			file: platformtest.PE{LinkerMajor: 14, LinkerMinor: 44, PE32: true},
			want: LinkerVersion{Major: 14, Minor: 44},
		},
		{
			name: "PE32_14_51",
			file: platformtest.PE{LinkerMajor: 14, LinkerMinor: 51, PE32: true},
			want: LinkerVersion{Major: 14, Minor: 51},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writePE(t, tc.file)

			if got, err := ReadLinkerVersion(path); err != nil || got != tc.want {
				t.Errorf("ReadLinkerVersion(%q) = %v, %v, want %v, nil", path, got, err, tc.want)
			}
		})
	}
}

func TestLinkerVersion_String(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		version LinkerVersion
		want    string
	}{
		{name: "two_digit_minor", version: LinkerVersion{Major: 14, Minor: 44}, want: "14.44"},
		{name: "zero_minor", version: LinkerVersion{Major: 14}, want: "14.0"},
		{name: "zero_value", want: "0.0"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := tc.version.String(); got != tc.want {
				t.Errorf("%#v.String() = %q, want %q", tc.version, got, tc.want)
			}
		})
	}
}

func TestReadExports_ReturnsTheNamesSorted(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file platformtest.PE
		want []string
	}{
		{
			name: "normal_extension",
			file: platformtest.PE{Exports: []string{"get_module"}},
			want: []string{"get_module"},
		},
		{
			name: "zend_extension",
			file: platformtest.PE{Exports: []string{"zend_extension_entry", "extension_version_info"}},
			want: []string{"extension_version_info", "zend_extension_entry"},
		},
		{
			name: "both_in_PE32",
			file: platformtest.PE{Exports: []string{"zend_extension_entry", "get_module"}, PE32: true},
			want: []string{"get_module", "zend_extension_entry"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writePE(t, tc.file)

			got, err := ReadExports(path)
			if err != nil {
				t.Fatalf("ReadExports(%q) error = %v", path, err)
			}

			if diff := cmp.Diff(tc.want, got); diff != "" {
				t.Errorf("ReadExports(%q) (-want +got):\n%s", path, diff)
			}
		})
	}
}

func TestReadExports_SortsANameTableOutOfOrder(t *testing.T) {
	t.Parallel()

	// The format keeps the name table sorted, but nothing forces a linker
	// to: swap its two names.
	path := writeChangedPE(t, func(data []byte, l peLayout) []byte {
		first := binary.LittleEndian.Uint32(data[l.nameTable:])
		copy(data[l.nameTable:], data[l.nameTable+4:l.nameTable+8])
		binary.LittleEndian.PutUint32(data[l.nameTable+4:], first)

		return data
	})

	got, err := ReadExports(path)
	if err != nil {
		t.Fatalf("ReadExports(%q) error = %v", path, err)
	}

	if want := []string{"get_module", "zend_extension_entry"}; !slices.Equal(got, want) {
		t.Errorf("ReadExports(%q) = %q, want %q", path, got, want)
	}
}

func TestReadExports_NoExportTableReturnsNoNames(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file platformtest.PE
	}{
		{name: "PE32_plus", file: platformtest.PE{LinkerMajor: 14, LinkerMinor: 44}},
		{name: "PE32", file: platformtest.PE{LinkerMajor: 14, LinkerMinor: 44, PE32: true}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writePE(t, tc.file)

			if names, err := ReadExports(path); err != nil || len(names) != 0 {
				t.Errorf("ReadExports(%q) = %q, %v, want no names and no error", path, names, err)
			}
		})
	}
}

func TestReadExports_ExportsByOrdinalOnlyHaveNoNames(t *testing.T) {
	t.Parallel()

	path := writeChangedPE(t, func(data []byte, l peLayout) []byte {
		binary.LittleEndian.PutUint32(data[l.directory+exportNumberOfNames:], 0)

		return data
	})

	if names, err := ReadExports(path); err != nil || len(names) != 0 {
		t.Errorf("ReadExports(%q) = %q, %v, want no names and no error", path, names, err)
	}
}

func TestPEReaders_RefuseAFileCutInsideAHeader(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		at   func(l peLayout) int
		// noMachine marks a cut before the machine of the file header, which
		// is all that ReadArchitecture reads: a cut after it still names the
		// machine.
		noMachine bool
	}{
		{name: "empty", at: func(peLayout) int { return 0 }, noMachine: true},
		{name: "DOS_header", at: func(peLayout) int { return dosPEOffset }, noMachine: true},
		{name: "PE_signature", at: func(l peLayout) int { return l.signature + 2 }, noMachine: true},
		{name: "file_header", at: func(l peLayout) int { return l.signature + 14 }},
		{name: "optional_header", at: func(l peLayout) int { return l.optionalHeader + 50 }},
		{name: "data_directories", at: func(l peLayout) int { return l.exportEntry + 4 }},
		{name: "section_table", at: func(l peLayout) int { return l.sectionTable + 20 }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writeChangedPE(t, func(data []byte, l peLayout) []byte { return data[:tc.at(l)] })

			assertNotRead(t, path)
			assertReadersSayNotPE(t, path)

			if tc.noMachine {
				assertNotPE(t, path)
			}
		})
	}
}

func TestPEReaders_RefuseAFileThatIsNotPE(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		change func(data []byte, l peLayout) []byte
	}{
		{name: "PHP_script", change: func([]byte, peLayout) []byte {
			return []byte(strings.Repeat("<?php echo 'phpv';\n", 10))
		}},
		{name: "zeros_read_as_a_COFF_object", change: func(data []byte, _ peLayout) []byte {
			return make([]byte, len(data))
		}},
		{name: "MZ_with_a_bad_PE_signature", change: func(data []byte, l peLayout) []byte {
			data[l.signature+1] = 'X'

			return data
		}},
		{name: "PE_signature_past_the_end", change: func(data []byte, _ peLayout) []byte {
			binary.LittleEndian.PutUint32(data[dosPEOffset:], 0x7ffffff0)

			return data
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writeChangedPE(t, tc.change)

			assertNotRead(t, path)
			assertReadersSayNotPE(t, path)
			assertNotPE(t, path)
		})
	}
}

func TestReadExports_RefusesAFileCutInsideItsSection(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		at   func(data []byte, l peLayout) int
	}{
		{name: "export_directory", at: func(_ []byte, l peLayout) int { return l.directory + 20 }},
		{name: "name", at: func(_ []byte, l peLayout) int { return l.firstName + 3 }},
		{name: "last_byte", at: func(data []byte, _ peLayout) int { return len(data) - 1 }},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writeChangedPE(t, func(data []byte, l peLayout) []byte { return data[:tc.at(data, l)] })

			if names, err := ReadExports(path); err == nil {
				t.Errorf("ReadExports(%q) = %q, want an error", path, names)
			}
		})
	}
}

func TestReadExports_RefusesTablesOutsideTheFile(t *testing.T) {
	t.Parallel()

	const outside = 0x7fff0000

	tests := []struct {
		name   string
		change func(data []byte, l peLayout)
	}{
		{name: "directory_outside_every_section", change: func(data []byte, l peLayout) {
			binary.LittleEndian.PutUint32(data[l.exportEntry:], outside)
		}},
		{name: "directory_past_the_end_of_its_section", change: func(data []byte, l peLayout) {
			binary.LittleEndian.PutUint32(data[l.exportEntry:], l.sectionEnd-8)
		}},
		{name: "name_table_outside_every_section", change: func(data []byte, l peLayout) {
			binary.LittleEndian.PutUint32(data[l.directory+exportAddressOfNames:], outside)
		}},
		{name: "name_count_past_the_end_of_the_section", change: func(data []byte, l peLayout) {
			binary.LittleEndian.PutUint32(data[l.directory+exportNumberOfNames:], 0xffffffff)
		}},
		{name: "name_outside_every_section", change: func(data []byte, l peLayout) {
			binary.LittleEndian.PutUint32(data[l.nameTable+4:], outside)
		}},
		{name: "name_without_its_end", change: func(data []byte, l peLayout) {
			copy(data[l.firstName:], bytes.Repeat([]byte("x"), len(data)-l.firstName))
		}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := writeChangedPE(t, func(data []byte, l peLayout) []byte {
				tc.change(data, l)

				return data
			})

			if names, err := ReadExports(path); err == nil {
				t.Errorf("ReadExports(%q) = %q, want an error", path, names)
			}
		})
	}
}

func TestPEReaders_MissingFileMatchesErrNotExist(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "vcruntime140.dll")

	if _, err := ReadLinkerVersion(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadLinkerVersion(%q) error = %v, want one that matches fs.ErrNotExist", path, err)
	}

	if _, err := ReadExports(path); !errors.Is(err, fs.ErrNotExist) {
		t.Errorf("ReadExports(%q) error = %v, want one that matches fs.ErrNotExist", path, err)
	}

	if _, err := ReadArchitecture(path); !errors.Is(err, fs.ErrNotExist) || errors.Is(err, ErrNotPE) {
		t.Errorf("ReadArchitecture(%q) error = %v, want one that matches fs.ErrNotExist and not ErrNotPE", path, err)
	}
}

// writePE writes the file that file describes in a new temporary folder,
// and returns its path.
func writePE(t *testing.T, file platformtest.PE) string {
	t.Helper()

	path := filepath.Join(t.TempDir(), "php_test.dll")
	platformtest.WritePE(t, path, file)

	return path
}

// writeChangedPE writes a PE32+ file that exports get_module and
// zend_extension_entry, lets change edit its bytes, and returns its path.
func writeChangedPE(t *testing.T, change func(data []byte, l peLayout) []byte) string {
	t.Helper()

	path := writePE(t, platformtest.PE{
		LinkerMajor: 14,
		LinkerMinor: 44,
		Exports:     []string{"get_module", "zend_extension_entry"},
	})

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}

	if err := os.WriteFile(path, change(data, readLayout(t, data)), 0o600); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}

	return path
}

// peLayout holds where a PE32+ file of writeChangedPE keeps what the
// attacks change: offsets in the file, and the RVA where the raw data of
// its only section ends.
type peLayout struct {
	signature      int
	optionalHeader int
	exportEntry    int
	sectionTable   int
	directory      int
	nameTable      int
	firstName      int
	sectionEnd     uint32
}

// readLayout finds the layout of data with debug/pe alone, so a mistake of
// the readers under test cannot hide in it.
func readLayout(t *testing.T, data []byte) peLayout {
	t.Helper()

	file, err := pe.NewFile(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("debug/pe cannot read the file WritePE wrote: %v", err)
	}

	header, ok := file.OptionalHeader.(*pe.OptionalHeader64)
	if !ok || len(file.Sections) != 1 {
		t.Fatalf("WritePE wrote a %T header and %d sections, want a PE32+ header and one section",
			file.OptionalHeader, len(file.Sections))
	}

	section := file.Sections[0]
	offset := func(rva uint32) int { return int(section.Offset + rva - section.VirtualAddress) }

	l := peLayout{
		signature:  int(binary.LittleEndian.Uint32(data[dosPEOffset:])),
		sectionEnd: section.VirtualAddress + section.Size,
	}
	l.optionalHeader = l.signature + 4 + binary.Size(file.FileHeader)
	l.exportEntry = l.optionalHeader + binary.Size(header) - binary.Size(header.DataDirectory)
	l.sectionTable = l.optionalHeader + int(file.SizeOfOptionalHeader)
	l.directory = offset(header.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_EXPORT].VirtualAddress)
	l.nameTable = offset(binary.LittleEndian.Uint32(data[l.directory+exportAddressOfNames:]))
	l.firstName = offset(binary.LittleEndian.Uint32(data[l.nameTable:]))

	return l
}

// assertNotPE fails unless ReadArchitecture says that the file at path is no
// PE file, and names the path.
func assertNotPE(t *testing.T, path string) {
	t.Helper()

	arch, err := ReadArchitecture(path)
	if !errors.Is(err, ErrNotPE) || !strings.Contains(err.Error(), path) {
		t.Errorf("ReadArchitecture(%q) = %q, %v, want an ErrNotPE that names the path", path, arch, err)
	}
}

// assertReadersSayNotPE fails unless both ReadLinkerVersion and ReadExports
// report, for the file at path, an error that matches ErrNotPE.
func assertReadersSayNotPE(t *testing.T, path string) {
	t.Helper()

	if version, err := ReadLinkerVersion(path); !errors.Is(err, ErrNotPE) {
		t.Errorf("ReadLinkerVersion(%q) = %v, %v, want an ErrNotPE", path, version, err)
	}

	if names, err := ReadExports(path); !errors.Is(err, ErrNotPE) {
		t.Errorf("ReadExports(%q) = %q, %v, want an ErrNotPE", path, names, err)
	}
}

// assertNotRead fails unless both ReadLinkerVersion and ReadExports refuse
// the file at path.
func assertNotRead(t *testing.T, path string) {
	t.Helper()

	if version, err := ReadLinkerVersion(path); err == nil {
		t.Errorf("ReadLinkerVersion(%q) = %v, want an error", path, version)
	}

	if names, err := ReadExports(path); err == nil {
		t.Errorf("ReadExports(%q) = %q, want an error", path, names)
	}
}
