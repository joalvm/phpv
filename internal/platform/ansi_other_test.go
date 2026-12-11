//go:build !windows

package platform

import "testing"

func TestFromANSI_LeavesABytePatternOfAnotherCodePageAsItIsOutsideWindows(t *testing.T) {
	t.Parallel()

	text := "C:\\phpv \xf1andu\\php.ini"

	if got := FromANSI(text); got != text {
		t.Errorf("FromANSI(%q) = %q, want the text as it is", text, got)
	}
}
