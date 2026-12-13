package phpbuild

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

// ChecksumSourceError reports an SPDX document of an archived build that
// phpv could not read or trust: a read that failed for another reason
// than a missing file, a document that is not JSON, or one that gives no
// SHA-256 for the zip. The zip is never downloaded after it.
type ChecksumSourceError struct {
	// URL is the URL of the SPDX document.
	URL string

	Err error
}

// Error names the document and the cause.
func (e *ChecksumSourceError) Error() string {
	return "read the checksum in " + e.URL + ": " + e.Err.Error()
}

// Unwrap returns the cause.
func (e *ChecksumSourceError) Unwrap() error {
	return e.Err
}

// notFound is an error that knows whether its server answered 404, as
// *download.StatusError does.
type notFound interface {
	error
	NotFound() bool
}

// spdxDocument is the part of an SPDX document that phpv reads.
type spdxDocument struct {
	Packages []struct {
		PackageFileName string `json:"packageFileName"`
		Checksums       []struct {
			Algorithm     string `json:"algorithm"`
			ChecksumValue string `json:"checksumValue"`
		} `json:"checksums"`
	} `json:"packages"`
}

// ArchivedChecksum returns b with the SHA-256 that its SPDX document,
// <zip>.spdx.json beside the zip, gives for it, as Checksums says. It
// reads nothing for a build that has a sum already, or that the index
// found in releases/. A document that is not there, a 404, leaves b as it
// is; any other failure is a *ChecksumSourceError.
func ArchivedChecksum(ctx context.Context, client texter, b Build) (Build, error) {
	if b.SHA256 != "" || b.ArchiveURL != "" {
		return b, nil
	}

	address := b.URL + ".spdx.json"

	text, err := client.Text(ctx, address)
	if err != nil {
		if missing, ok := errors.AsType[notFound](err); ok && missing.NotFound() {
			return b, nil
		}

		return Build{}, &ChecksumSourceError{URL: address, Err: err}
	}

	sum, err := spdxSum(text, b.File)
	if err != nil {
		return Build{}, &ChecksumSourceError{URL: address, Err: err}
	}

	b.SHA256 = sum

	return b, nil
}

// spdxSum returns the SHA-256 that the SPDX document text gives for the
// package whose file is file, in lowercase.
func spdxSum(text, file string) (string, error) {
	var doc spdxDocument
	if err := json.Unmarshal([]byte(text), &doc); err != nil {
		return "", err
	}

	for _, pkg := range doc.Packages {
		if pkg.PackageFileName != file {
			continue
		}

		for _, sum := range pkg.Checksums {
			if sum.Algorithm == "SHA256" && sha256Pattern.MatchString(sum.ChecksumValue) {
				return strings.ToLower(sum.ChecksumValue), nil
			}
		}

		return "", fmt.Errorf("the package %s has no SHA-256", file)
	}

	return "", fmt.Errorf("no package is %s", file)
}
