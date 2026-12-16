package console

import (
	"testing"
	"time"
)

func TestElapsed_WritesWholeMillisecondsUnderASecondAndSecondsAfterIt(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		d     time.Duration
		texts fakeTranslator
		want  string
	}{
		{name: "english_999_ms", d: 999 * time.Millisecond, texts: english(), want: "999 ms"},
		{name: "english_1_s", d: time.Second, texts: english(), want: "1.0 s"},
		{name: "english_61_04_s", d: 61*time.Second + 40*time.Millisecond, texts: english(), want: "61.0 s"},
		{name: "english_98_ms", d: 98 * time.Millisecond, texts: english(), want: "98 ms"},
		{name: "english_nothing", d: 0, texts: english(), want: "0 ms"},
		{name: "english_2_4_s", d: 2400 * time.Millisecond, texts: english(), want: "2.4 s"},
		{name: "english_rounds_up_to_a_second", d: 999*time.Millisecond + 600*time.Microsecond, texts: english(), want: "1.0 s"},
		{name: "spanish_999_ms", d: 999 * time.Millisecond, texts: spanish(), want: "999 ms"},
		{name: "spanish_1_s", d: time.Second, texts: spanish(), want: "1,0 s"},
		{name: "spanish_61_04_s", d: 61*time.Second + 40*time.Millisecond, texts: spanish(), want: "61,0 s"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := New(Options{Translator: tc.texts}).Elapsed(tc.d); got != tc.want {
				t.Errorf("Elapsed(%v) = %q, want %q", tc.d, got, tc.want)
			}
		})
	}
}

func TestMegabytes_WritesOneDecimalOfAMegabyteOf1048576Bytes(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		size  int64
		texts fakeTranslator
		want  string
	}{
		{name: "english_0_bytes", size: 0, texts: english(), want: "0.0 MB"},
		{name: "english_1_byte", size: 1, texts: english(), want: "0.0 MB"},
		{name: "english_33_mb", size: 33 << 20, texts: english(), want: "33.0 MB"},
		{name: "english_32_7_mb", size: 34290000, texts: english(), want: "32.7 MB"},
		{name: "english_a_million_bytes_are_less_than_a_megabyte", size: 1_000_000, texts: english(), want: "1.0 MB"},
		{name: "spanish_0_bytes", size: 0, texts: spanish(), want: "0,0 MB"},
		{name: "spanish_1_byte", size: 1, texts: spanish(), want: "0,0 MB"},
		{name: "spanish_33_mb", size: 33 << 20, texts: spanish(), want: "33,0 MB"},
		{name: "spanish_32_7_mb", size: 34290000, texts: spanish(), want: "32,7 MB"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := New(Options{Translator: tc.texts}).Megabytes(tc.size); got != tc.want {
				t.Errorf("Megabytes(%d) = %q, want %q", tc.size, got, tc.want)
			}
		})
	}
}
