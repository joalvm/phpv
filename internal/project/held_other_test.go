//go:build !windows

package project

import "testing"

// holdFile skips the test: only Windows refuses to replace a file that a
// program holds.
func holdFile(t *testing.T, _ string) {
	t.Helper()
	t.Skip("only Windows refuses to replace a file that a program holds")
}
