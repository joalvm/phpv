package composer

import (
	"strings"
	"testing"
)

func TestParsePackageVersion_ReadsWhatComposerListsAsAVersion(t *testing.T) {
	t.Parallel()

	tests := map[string]bool{
		"20031129": true, "0": true, "77.1": true, "7.1.0.18": true, "v1.2.3": true, "2026.06": true,
		"2.0.0-dev": true, "8.1.0RC1": true, "1.0.0-beta.2": true, "3.0.0alpha": true, "999999999": true,

		"": false, "v": false, "1.2.3.4.5": false, "1000000000": false, "1..2": false, ".1": false, "1.": false,
		"1.2.3 ": false, "1.0+build": false, "1.0.0-p1": false, "bundled (2.1.0 compatible)": false,
		"1.0\n": false, "\u0661": false, "dev-main": false, "1.x": false,
	}

	for text, want := range tests {
		v, err := ParsePackageVersion(text)
		if (err == nil) != want {
			t.Errorf("ParsePackageVersion(%q) error = %v, want a version: %v", text, err, want)
		}

		if err == nil && v.String() != text {
			t.Errorf("ParsePackageVersion(%q).String() = %q, want the text", text, v.String())
		}
	}
}

func TestAllowsPackage_ComparesFourNumbersAndLeavesAPreReleaseToComposer(t *testing.T) {
	t.Parallel()

	tests := []struct {
		version    string
		constraint string
		allowed    bool
		known      bool
	}{
		{version: "20031129", constraint: "*", allowed: true, known: true},
		{version: "20031129", constraint: ">=1.0", allowed: true, known: true},
		{version: "20031129", constraint: "^7.4", known: true},
		{version: "0", constraint: "*", allowed: true, known: true},
		{version: "0", constraint: ">=1.0", known: true},
		{version: "0", constraint: "^0", allowed: true, known: true},
		{version: "77.1", constraint: "^77.1", allowed: true, known: true},
		{version: "77.1", constraint: "~77.0", allowed: true, known: true},
		{version: "7.1.0.18", constraint: "7.1.0", known: true},
		{version: "7.1.0.18", constraint: ">7.1.0", allowed: true, known: true},
		{version: "7.1.0.18", constraint: "<=7.1.0", known: true},
		{version: "7.1.0.0", constraint: "7.1.0", allowed: true, known: true},
		{version: "7.4", constraint: "^7.4", allowed: true, known: true},
		{version: "8.5.14", constraint: "~8.5", allowed: true, known: true},
		{version: "8.5.14", constraint: "^7.4 || ^8.0", allowed: true, known: true},
		{version: "2.0.0-dev", constraint: "*", allowed: true, known: true},
		{version: "2.0.0-dev", constraint: "^7.4 || *", allowed: true, known: true},
		{version: "2.0.0-dev", constraint: "^7.4"},
		{version: "2.0.0-dev", constraint: ">=1.0"},
		{version: "2.0.0-dev", constraint: "~8.5"},
		{version: "8.5.0RC1", constraint: ">=8.5"},
	}

	for _, tc := range tests {
		v, err := ParsePackageVersion(tc.version)
		if err != nil {
			t.Fatalf("ParsePackageVersion(%q): %v", tc.version, err)
		}

		constraint, err := ParseConstraint(tc.constraint)
		if err != nil {
			t.Fatalf("ParseConstraint(%q): %v", tc.constraint, err)
		}

		if allowed, known := constraint.AllowsPackage(v); allowed != tc.allowed || known != tc.known {
			t.Errorf("%q.AllowsPackage(%q) = %v, %v, want %v, %v", tc.constraint, tc.version, allowed, known, tc.allowed, tc.known)
		}
	}
}

func FuzzParsePackageVersion(f *testing.F) {
	for _, seed := range []string{"20031129", "0", "77.1", "7.1.0.18", "v2.0.0-dev", "8.1.0RC1", "1.2.3.4.5", "1000000000", ""} {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, text string) {
		v, err := ParsePackageVersion(text)
		if err != nil {
			return
		}

		if v.String() != text || !isPrintable(text) || strings.Contains(text, " ") {
			t.Errorf("ParsePackageVersion(%q) = %q, want the same text, in printable ASCII without spaces", text, v)
		}

		assertNineDigits(t, v)

		if allowed, known := matchAll(t).AllowsPackage(v); !allowed || !known {
			t.Errorf("*.AllowsPackage(%q) = %v, %v, want true, true", text, allowed, known)
		}
	})
}

// assertNineDigits fails unless each number of v has up to nine digits.
func assertNineDigits(t *testing.T, v PackageVersion) {
	t.Helper()

	for _, n := range v.numbers {
		if n < 0 || n > 999_999_999 {
			t.Errorf("ParsePackageVersion(%q) has the numbers %v, want each of up to nine digits", v, v.numbers)
		}
	}
}

// matchAll returns the constraint *.
func matchAll(t *testing.T) Constraint {
	t.Helper()

	constraint, err := ParseConstraint("*")
	if err != nil {
		t.Fatalf("ParseConstraint(*): %v", err)
	}

	return constraint
}
