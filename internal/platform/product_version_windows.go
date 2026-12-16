package platform

import "fmt"

// ReadProductVersion returns the ProductVersion string of the version
// resource of the file at path, like 8.5.13 for a php.exe. It reads the
// resource without running the file, so a missing VC++ runtime does not
// hide the version. A file without a version resource is an error.
func ReadProductVersion(path string) (string, error) {
	version, err := readVersionString(path, "ProductVersion")
	if err != nil {
		return "", fmt.Errorf("read the product version of %s: %w", path, err)
	}

	return version, nil
}
