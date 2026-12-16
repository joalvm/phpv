package platform

import "fmt"

// ReadOriginalFilename returns the OriginalFilename string of the version
// resource of the file at path, like VC_redist.x64.exe for the installer of
// the Visual C++ Redistributable. It reads the resource without running the
// file, in the language that the resource lists first. The name is what the
// maker put in the file, so it says which program the file was built as,
// whatever it is called now. A file without a version resource, or without
// that string, is an error.
func ReadOriginalFilename(path string) (string, error) {
	name, err := readVersionString(path, "OriginalFilename")
	if err != nil {
		return "", fmt.Errorf("read the original file name of %s: %w", path, err)
	}

	return name, nil
}
