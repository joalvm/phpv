//go:build !windows

package platform

import (
	"errors"
	"fmt"
)

// VerifySignature returns an error that matches errors.ErrUnsupported:
// only Windows checks Authenticode signatures.
func VerifySignature(path, _ string) error {
	return fmt.Errorf("check the signature of %s: %w", path, errors.ErrUnsupported)
}
