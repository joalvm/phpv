package platformtest_test

import (
	"bytes"
	"debug/pe"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/platform"
	"github.com/joalvm/phpv/internal/platform/platformtest"
)

func TestWritePE_WritesTheFormatAndLinkerVersionAsked(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		file    platformtest.PE
		machine uint16
		pe32    bool
	}{
		{
			name:    "PE32_plus_by_default",
			file:    platformtest.PE{LinkerMajor: 14, LinkerMinor: 44},
			machine: pe.IMAGE_FILE_MACHINE_AMD64,
		},
		{
			name:    "PE32",
			file:    platformtest.PE{LinkerMajor: 14, LinkerMinor: 51, PE32: true},
			machine: pe.IMAGE_FILE_MACHINE_I386,
			pe32:    true,
		},
		{
			name:    "machine_asked_in_PE32_plus",
			file:    platformtest.PE{Machine: pe.IMAGE_FILE_MACHINE_ARM64},
			machine: pe.IMAGE_FILE_MACHINE_ARM64,
		},
		{
			name:    "machine_asked_in_PE32",
			file:    platformtest.PE{Machine: pe.IMAGE_FILE_MACHINE_ARMNT, PE32: true},
			machine: pe.IMAGE_FILE_MACHINE_ARMNT,
			pe32:    true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			file := openPE(t, tc.file)
			got := readHeader(t, file)

			if file.Machine != tc.machine || got.pe32 != tc.pe32 {
				t.Errorf("WritePE(%+v) wrote machine %#x, PE32 %v, want %#x, %v",
					tc.file, file.Machine, got.pe32, tc.machine, tc.pe32)
			}

			if got.linkerMajor != tc.file.LinkerMajor || got.linkerMinor != tc.file.LinkerMinor {
				t.Errorf("WritePE(%+v) wrote linker %d.%d, want %d.%d",
					tc.file, got.linkerMajor, got.linkerMinor, tc.file.LinkerMajor, tc.file.LinkerMinor)
			}
		})
	}
}

func TestWritePE_KeepsEveryTableInsideTheFile(t *testing.T) {
	t.Parallel()

	exports := []string{"get_module", "zend_extension_entry"}

	tests := []struct {
		name string
		file platformtest.PE
	}{
		{name: "PE32_plus", file: platformtest.PE{Exports: exports}},
		{name: "PE32", file: platformtest.PE{Exports: exports, PE32: true}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			file := openPE(t, tc.file)
			header := readHeader(t, file)

			for _, section := range file.Sections {
				if _, err := section.Data(); err != nil {
					t.Errorf("the raw data of section %s cannot be read whole: %v", section.Name, err)
				}

				if section.VirtualAddress+section.VirtualSize > header.imageSize {
					t.Errorf("section %s ends past SizeOfImage %#x", section.Name, header.imageSize)
				}
			}

			if !insideASection(file, header.exports) {
				t.Errorf("the export table %+v is not inside the raw data of a section", header.exports)
			}
		})
	}
}

func TestWritePE_WritesTheExportsPlatformReads(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		file platformtest.PE
	}{
		{name: "PE32_plus", file: platformtest.PE{Exports: []string{"zend_extension_entry", "get_module"}}},
		{name: "PE32", file: platformtest.PE{Exports: []string{"zend_extension_entry", "get_module"}, PE32: true}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			path := filepath.Join(t.TempDir(), "php_xdebug.dll")
			platformtest.WritePE(t, path, tc.file)

			got, err := platform.ReadExports(path)
			if err != nil {
				t.Fatalf("ReadExports(%q) error = %v", path, err)
			}

			if diff := cmp.Diff([]string{"get_module", "zend_extension_entry"}, got); diff != "" {
				t.Errorf("ReadExports(%q) (-want +got):\n%s", path, diff)
			}
		})
	}
}

func TestBytes_AreTheFileThatWritePEWrites(t *testing.T) {
	t.Parallel()

	dll := platformtest.PE{LinkerMajor: 14, LinkerMinor: 44, Exports: []string{"get_module"}}
	path := filepath.Join(t.TempDir(), "php_curl.dll")
	platformtest.WritePE(t, path, dll)

	written, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	if got := dll.Bytes("php_curl.dll"); !bytes.Equal(got, written) {
		t.Errorf("Bytes(%q) differs from the file that WritePE writes at %s", "php_curl.dll", path)
	}
}

func TestWritePE_NoExportsWritesNoExportTable(t *testing.T) {
	t.Parallel()

	header := readHeader(t, openPE(t, platformtest.PE{LinkerMajor: 14, LinkerMinor: 44}))

	if header.exports != (pe.DataDirectory{}) {
		t.Errorf("WritePE with no exports wrote the export table %+v, want none", header.exports)
	}
}

func TestWritePE_LeavesTheExportsOfTheCallerInTheirOrder(t *testing.T) {
	t.Parallel()

	exports := []string{"zend_extension_entry", "get_module"}
	want := slices.Clone(exports)

	platformtest.WritePE(t, filepath.Join(t.TempDir(), "php_xdebug.dll"), platformtest.PE{Exports: exports})

	if !slices.Equal(exports, want) {
		t.Errorf("WritePE changed the exports of its caller to %q, want %q", exports, want)
	}
}

func TestWritePE_StopsTheTestWhenItCannotWrite(t *testing.T) {
	t.Parallel()

	recorder := &fatalRecorder{}
	path := filepath.Join(t.TempDir(), "missing", "php.exe")

	platformtest.WritePE(recorder, path, platformtest.PE{})

	if !strings.Contains(recorder.message, path) {
		t.Errorf("WritePE(%q) in a missing folder stopped the test with %q, want a message that names the path",
			path, recorder.message)
	}
}

// fatalRecorder stands in for the testing.TB of a test, and records the
// message of Fatalf instead of stopping.
type fatalRecorder struct {
	testing.TB

	message string
}

func (r *fatalRecorder) Helper() {}

func (r *fatalRecorder) Fatalf(format string, args ...any) {
	r.message = fmt.Sprintf(format, args...)
}

// header holds what the tests read from the optional header of a file.
type header struct {
	pe32        bool
	linkerMajor uint8
	linkerMinor uint8
	imageSize   uint32
	exports     pe.DataDirectory
}

// openPE writes the file that file describes and opens it with debug/pe.
func openPE(t *testing.T, file platformtest.PE) *pe.File {
	t.Helper()

	path := filepath.Join(t.TempDir(), "php.exe")
	platformtest.WritePE(t, path, file)

	opened, err := pe.Open(path)
	if err != nil {
		t.Fatalf("pe.Open(%q) error = %v", path, err)
	}

	t.Cleanup(func() { _ = opened.Close() })

	return opened
}

func readHeader(t *testing.T, file *pe.File) header {
	t.Helper()

	switch h := file.OptionalHeader.(type) {
	case *pe.OptionalHeader32:
		return header{
			pe32:        true,
			linkerMajor: h.MajorLinkerVersion,
			linkerMinor: h.MinorLinkerVersion,
			imageSize:   h.SizeOfImage,
			exports:     h.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_EXPORT],
		}
	case *pe.OptionalHeader64:
		return header{
			linkerMajor: h.MajorLinkerVersion,
			linkerMinor: h.MinorLinkerVersion,
			imageSize:   h.SizeOfImage,
			exports:     h.DataDirectory[pe.IMAGE_DIRECTORY_ENTRY_EXPORT],
		}
	default:
		t.Fatalf("WritePE wrote an optional header of type %T, want a PE32 or PE32+ one", h)

		return header{}
	}
}

// insideASection reports whether the raw data of a section of file holds
// all of table.
func insideASection(file *pe.File, table pe.DataDirectory) bool {
	return slices.ContainsFunc(file.Sections, func(section *pe.Section) bool {
		end := section.VirtualAddress + min(section.VirtualSize, section.Size)

		return table.VirtualAddress >= section.VirtualAddress && table.VirtualAddress+table.Size <= end
	})
}
