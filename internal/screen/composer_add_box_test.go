package screen

import "testing"

func TestCounted_NeverRoundsUp(t *testing.T) {
	t.Parallel()

	tests := map[int]string{0: "", 312: "312", 999: "999", 1_000: "1 k", 850_999: "850 k", 98_999_999: "98 M"}

	for downloads, want := range tests {
		if got := counted(downloads); got != want {
			t.Errorf("counted(%d) = %q, want %q", downloads, got, want)
		}
	}
}
