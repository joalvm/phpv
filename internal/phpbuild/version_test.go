package phpbuild

import "testing"

func TestParseVersion_ReadsAPatchRelease(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
		want Version
	}{
		{name: "current", text: "8.5.13", want: Version{Major: 8, Minor: 5, Patch: 13}},
		{name: "first_patch", text: "8.6.0", want: Version{Major: 8, Minor: 6, Patch: 0}},
		{name: "old_major", text: "7.4.33", want: Version{Major: 7, Minor: 4, Patch: 33}},
		{name: "two_digit_minor", text: "10.12.1", want: Version{Major: 10, Minor: 12, Patch: 1}},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, err := ParseVersion(tc.text)
			if err != nil || got != tc.want {
				t.Errorf("ParseVersion(%q) = %+v, %v; want %+v", tc.text, got, err, tc.want)
			}
		})
	}
}

func TestParseVersion_RejectsWhatIsNotAPatchRelease(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		text string
	}{
		{name: "empty", text: ""},
		{name: "major_only", text: "8"},
		{name: "minor_only", text: "8.5"},
		{name: "four_parts", text: "8.5.13.1"},
		{name: "letter", text: "8.5.x"},
		{name: "prefix", text: "v8.5.13"},
		{name: "space", text: " 8.5.13"},
		{name: "suffix", text: "8.5.13-dev"},
		{name: "negative", text: "8.5.-1"},
		{name: "too_large", text: "99999999999999999999.5.13"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got, err := ParseVersion(tc.text); err == nil {
				t.Errorf("ParseVersion(%q) = %+v, want an error", tc.text, got)
			}
		})
	}
}

func TestVersion_CompareComparesNumbers(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a, b string
		want int
	}{
		{name: "patch_as_number", a: "8.5.13", b: "8.5.9", want: 1},
		{name: "older_patch", a: "8.5.9", b: "8.5.13", want: -1},
		{name: "same_release", a: "8.5.13", b: "8.5.13", want: 0},
		{name: "minor_as_number", a: "8.10.0", b: "8.9.99", want: 1},
		{name: "major_first", a: "10.0.0", b: "9.99.99", want: 1},
		{name: "older_major", a: "7.4.33", b: "8.0.0", want: -1},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			if got := mustVersion(t, tc.a).Compare(mustVersion(t, tc.b)); got != tc.want {
				t.Errorf("%s.Compare(%s) = %d, want %d", tc.a, tc.b, got, tc.want)
			}
		})
	}
}

func TestVersion_StringWritesItAsPHPDoes(t *testing.T) {
	t.Parallel()

	v := Version{Major: 8, Minor: 5, Patch: 13}

	if got := v.String(); got != "8.5.13" {
		t.Errorf("%+v.String() = %q, want %q", v, got, "8.5.13")
	}
}

// mustVersion parses text, a version the test knows is valid.
func mustVersion(t *testing.T, text string) Version {
	t.Helper()

	v, err := ParseVersion(text)
	if err != nil {
		t.Fatalf("ParseVersion(%q) error = %v", text, err)
	}

	return v
}
