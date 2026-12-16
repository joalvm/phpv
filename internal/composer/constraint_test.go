package composer

import (
	"errors"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"

	"github.com/joalvm/phpv/internal/phpbuild"
)

// probeList are the versions that every case is asked about, oldest first:
// those at the limits of the constraints, and those beside them.
const probeList = "0.0.0 0.0.2 0.0.3 0.0.4 0.1.0 0.2.9 0.3.0 0.3.5 0.4.0 1.0.0 1.2.2 1.2.3 " +
	"7.4.33 8.0.0 8.0.30 8.1.0 8.1.1 8.1.2 8.1.3 8.1.34 8.2.0 8.2.36 8.3.0 8.3.1 8.3.2 8.3.3 " +
	"8.4.0 8.4.28 8.4.29 8.5.0 8.5.13 8.99.99 9.0.0 9.0.1 9.1.0 10.0.0"

// constraintCase is a constraint and the versions of probeList that meet it,
// as runs: "8.1.0..8.1.34" is those two versions and each one between them,
// "7.4.33" is one alone, and "" is none.
type constraintCase struct {
	constraint string
	meets      string
}

// probeVersions returns the versions of probeList.
func probeVersions(t *testing.T) []phpbuild.Version {
	t.Helper()

	var probes []phpbuild.Version

	for _, text := range strings.Fields(probeList) {
		v, err := phpbuild.ParseVersion(text)
		if err != nil {
			t.Fatalf("probe %q: %v", text, err)
		}

		probes = append(probes, v)
	}

	return probes
}

// versionsOfRuns returns the versions that runs names, which are in probes.
func versionsOfRuns(t *testing.T, probes []phpbuild.Version, runs string) []string {
	t.Helper()

	names := make([]string, len(probes))
	for i, v := range probes {
		names[i] = v.String()
	}

	var got []string

	for _, run := range strings.Fields(runs) {
		first, last, _ := strings.Cut(run, "..")
		if last == "" {
			last = first
		}

		from, to := slices.Index(names, first), slices.Index(names, last)
		if from < 0 || to < from {
			t.Fatalf("run %q is not two versions of probeList, oldest first", run)
		}

		got = append(got, names[from:to+1]...)
	}

	return got
}

// meeting returns the versions of probes that constraint allows.
func meeting(constraint Constraint, probes []phpbuild.Version) []string {
	var got []string

	for _, v := range probes {
		if constraint.Allows(v) {
			got = append(got, v.String())
		}
	}

	return got
}

// assertMeets fails the test for each case whose constraint, read by
// ParseConstraint, is met by other versions of probeList than the case says.
func assertMeets(t *testing.T, cases []constraintCase) {
	t.Helper()

	probes := probeVersions(t)

	for _, tc := range cases {
		t.Run(tc.constraint, func(t *testing.T) {
			t.Parallel()

			constraint, err := ParseConstraint(tc.constraint)
			if err != nil {
				t.Fatalf("ParseConstraint(%q) = %v, want the constraint that Composer reads", tc.constraint, err)
			}

			if diff := cmp.Diff(versionsOfRuns(t, probes, tc.meets), meeting(constraint, probes)); diff != "" {
				t.Errorf("the versions of probeList that meet %q (-want +got):\n%s", tc.constraint, diff)
			}
		})
	}
}

// logicCases returns the cases of the constraints that join others.
func logicCases() []constraintCase {
	return []constraintCase{
		{">=8.1 <8.3", "8.1.0..8.2.36"},
		{">=8.1,<8.3", "8.1.0..8.2.36"},
		{">=8.1, <8.3", "8.1.0..8.2.36"},
		{">=8.1 , <8.3", "8.1.0..8.2.36"},
		{">=8.1 ,<8.3", "8.1.0..8.2.36"},
		{">=8.1  <8.3", "8.1.0..8.2.36"},
		{">=8.1 <8.3 !=8.2.0", "8.1.0..8.1.34 8.2.36"},
		{"^7.4 || ^8.1", "7.4.33 8.1.0..8.99.99"},
		{"^7.4|^8.1", "7.4.33 8.1.0..8.99.99"},
		{"^7.4||^8.1", "7.4.33 8.1.0..8.99.99"},
		{"^7.4 || >=8.1 <8.3", "7.4.33 8.1.0..8.2.36"},
		{">=8.1 <8.3 || >=9", "8.1.0..8.2.36 9.0.0..10.0.0"},
		{">=8.1 || <8.0 >=7.4", "7.4.33 8.1.0..10.0.0"},
		{"^8.1 || ^9.0", "8.1.0..9.1.0"},
		{"8.1 || 8.2 || 8.3", "8.1.0 8.2.0 8.3.0"},
		{"~7.4 || ^8.1 || ^9", "7.4.33 8.1.0..9.1.0"},
		{">=8.1 <8.3 || >=8.4 <8.5", "8.1.0..8.2.36 8.4.0..8.4.29"},
		{">=8.1 , <8.3 || 9.*", "8.1.0..8.2.36 9.0.0..9.1.0"},
		{"* || ^8.1", "0.0.0..10.0.0"},
		{"^8.1 ^8.3", "8.3.0..8.99.99"},
		{"^8.1 8.1.2", "8.1.2"},
		{"8.1.* !=8.1.2", "8.1.0..8.1.1 8.1.3..8.1.34"},
		{">=7.4,<8.0 || >=8.1,<8.3", "7.4.33 8.1.0..8.2.36"},
		{"  ^8.1  ", "8.1.0..8.99.99"},
	}
}

func TestParseConstraint_BothBindsTighterThanEither(t *testing.T) {
	t.Parallel()

	assertMeets(t, logicCases())
}

// spaceCases returns the cases of a space after a comparison.
func spaceCases() []constraintCase {
	return []constraintCase{
		{">= 8.1", "8.1.0..10.0.0"},
		{"> 8.1", "8.1.1..10.0.0"},
		{"<= 8.1.2", "0.0.0..8.1.2"},
		{"< 8.1", "0.0.0..8.0.30"},
		{"!= 8.1.2", "0.0.0..8.1.1 8.1.3..10.0.0"},
		{"<> 8.1.2", "0.0.0..8.1.1 8.1.3..10.0.0"},
		{"== 8.1", "8.1.0"},
		{"= 8.1", "8.1.0"},
		{">=  8.1", "8.1.0..10.0.0"},
		{">= 8.1 < 8.3", "8.1.0..8.2.36"},
		{">= 8.1, < 8.3", "8.1.0..8.2.36"},
		{">=8.1 < 8.3", "8.1.0..8.2.36"},
	}
}

func TestParseConstraint_ASpaceMayFollowAComparison(t *testing.T) {
	t.Parallel()

	assertMeets(t, spaceCases())
}

func TestParseConstraint_ANumberBelowTheBiggestIntIsRead(t *testing.T) {
	t.Parallel()

	assertMeets(t, []constraintCase{
		{"<=8.1.9223372036854775806", "0.0.0..8.1.34"},
		{">=8.1.9223372036854775806", "8.2.0..10.0.0"},
		{"^99999.1", ""},
		{">=99999.0", ""},
		{"99999.*", ""},
	})
}

// unknownConstraints returns constraints that Composer refuses, and
// constraints that Composer reads and phpv does not.
func unknownConstraints() []string {
	return []string{
		// Composer refuses each of these.
		"", " ", "^8.1 ||", "|| ^8.1", "||", "|", "^8.1 |", "^8.1 ||| ^8.3", "^8.1 || || ^8.3",
		">=8.1,", ",>=8.1", ">=8.1,,<8.3", ">=8.1 <8.3 ,", ">=8.1.*", "!=8.1.*", "<8.1.*", "^8.1.*", "~8.1.*",
		"8.1-8.3", "8.1 -8.3", "8.1- 8.3", "8.1  -  8.3", "8.1 -  8.3", "8.1  - 8.3", "8.1 - 8.3 - 8.5",
		">=8.1&&<8.3", "foo", "^8.1 || foo", "^ 8.1", "~ 8.1", "~>8.1", "^", "~", ">=", "=>8.1", "=<8.1",
		"8.1.* - 8.3", "8.1 - 8.*", ">=8.1 - 8.3", "V8.*", "8.1 - 8.3@dev", "8.1.0-dev1", "8.1 ^", ">== 8.1", "! =8.1", "8.1.2.3.*", "^8.1,,",
		"dev", "stable", "rc", "alpha", "beta", "8.1.0-dev.dev",

		// Composer reads each of these, and phpv does not: a version of four
		// numbers, a branch, an alias, a build, a V in capital, a suffix that
		// phpv does not rank, a number that phpv does not trust.
		"8.1.2.3", "^8.1.2.3", "~8.1.2.3", "8.1.0.0", "8.1 - 8.3.2.1", "dev-main", "dev-main#abc", "8.x-dev",
		"8.1.x-dev", "8.1.*-dev", "~8.1.x-dev", "8.1 as 8.2", "master", "^8.1+build", ">=8.1.0+build",
		"V8.1", "8.1.", "8.1-", "8.1_", "8.1.0-patch1", "^8.1-p1", ">=8.1.0-pl2", "8.1.0-stable",
		"@dev", ">= 8.1@dev", "20240101", "2024.01.15.0.1", "8.1.0_dev", "8.1-dev-dev",
		"100000.0", "^100000.0", "100000.*", "123456", ">=8.1.9223372036854775807", ">=8.1.9223372036854775808",
		">=8.1." + strings.Repeat("9", 10000), "08.1", "8.01", "^00.3", "!=08.1.0", ">=8.1.00",
	}
}

func TestParseConstraint_ReportsWhatPHPVCannotRead(t *testing.T) {
	t.Parallel()

	for _, text := range unknownConstraints() {
		t.Run(text, func(t *testing.T) {
			t.Parallel()

			got, err := ParseConstraint(text)
			if !errors.Is(err, ErrUnknownConstraint) {
				t.Errorf("ParseConstraint(%q) = %+v, %v, want ErrUnknownConstraint", text, got, err)
			}
		})
	}
}

func TestParseConstraint_ARefusedConstraintDoesNotAllowAnyVersion(t *testing.T) {
	t.Parallel()

	got, err := ParseConstraint("^8.1 || foo")
	if err == nil {
		t.Fatalf("ParseConstraint(%q) = %+v, nil, want an error", "^8.1 || foo", got)
	}

	if len(meeting(got, probeVersions(t))) != 0 {
		t.Errorf("the constraint that ParseConstraint returns with %v allows %v, want no version", err, meeting(got, probeVersions(t)))
	}
}

func TestParseConstraint_TheErrorQuotesWhatItCannotRead(t *testing.T) {
	t.Parallel()

	text := "^8.1\x1b]0;title\x07 \u202e"

	_, err := ParseConstraint(text)
	if err == nil {
		t.Fatalf("ParseConstraint(%q) = nil, want an error", text)
	}

	if !strings.Contains(err.Error(), strconv.Quote(text)) || strings.ContainsAny(err.Error(), "\x1b\x07\u202e") {
		t.Errorf("ParseConstraint(%q) says %q, want the constraint quoted, with no control character raw", text, err)
	}
}

func TestParseConstraint_OnlyPrintableASCIIIsRead(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"^8.1\t", "^8.1\n", "^8.1\r", "^8.1\x00", "^8.\u0661", "\u00a0^8.1", "^8.1\x7f", "^8\u2009.1"} {
		if got, err := ParseConstraint(text); !errors.Is(err, ErrUnknownConstraint) {
			t.Errorf("ParseConstraint(%q) = %+v, %v, want ErrUnknownConstraint", text, got, err)
		}
	}
}

func TestParseConstraint_SpacesAroundTheWholeConstraintChangeNothing(t *testing.T) {
	t.Parallel()

	probes := probeVersions(t)

	for _, tc := range slices.Concat(logicCases(), exactCases(), caretCases(), rangeCases()) {
		bare, err := ParseConstraint(tc.constraint)
		if err != nil {
			t.Fatalf("ParseConstraint(%q) = %v, want the constraint", tc.constraint, err)
		}

		padded, err := ParseConstraint("   " + tc.constraint + "  ")
		if err != nil {
			t.Errorf("ParseConstraint with spaces around %q = %v, want the constraint", tc.constraint, err)

			continue
		}

		if diff := cmp.Diff(meeting(bare, probes), meeting(padded, probes)); diff != "" {
			t.Errorf("spaces around %q change the versions it meets (-bare +padded):\n%s", tc.constraint, diff)
		}
	}
}

func TestConstraint_AllowsAnyVersionOfAnyNumberWithoutPanic(t *testing.T) {
	t.Parallel()

	constraint, err := ParseConstraint("^8.1 || >=0.3 <0.4 || *")
	if err != nil {
		t.Fatal(err)
	}

	for _, v := range []phpbuild.Version{{}, {Major: -1, Minor: -1, Patch: -1}, {Major: math.MaxInt, Minor: math.MaxInt, Patch: math.MaxInt}} {
		if !constraint.Allows(v) {
			t.Errorf("* allows %v = false, want true for any version", v)
		}
	}
}

// FuzzParseConstraint: for any text, ParseConstraint returns, and it either
// reads the constraint or says it is unknown, and spaces around the whole
// text change neither that nor the versions that the constraint meets.
func FuzzParseConstraint(f *testing.F) {
	for _, tc := range slices.Concat(logicCases(), spaceCases(), exactCases(), notEqualCases(), comparisonCases(),
		wildcardCases(), tildeCases(), caretCases(), rangeCases(), suffixCases()) {
		f.Add(tc.constraint)
	}

	for _, text := range unknownConstraints() {
		f.Add(text)
	}

	f.Fuzz(func(t *testing.T, text string) {
		probes := probeVersions(t)

		bare, err := ParseConstraint(text)
		if err != nil && !errors.Is(err, ErrUnknownConstraint) {
			t.Fatalf("ParseConstraint(%q) = %v, want a constraint or ErrUnknownConstraint", text, err)
		}

		padded, paddedErr := ParseConstraint("  " + text + "   ")
		if (err == nil) != (paddedErr == nil) {
			t.Fatalf("ParseConstraint(%q) = %v, and with spaces around it %v, want both known or both unknown", text, err, paddedErr)
		}

		if diff := cmp.Diff(meeting(bare, probes), meeting(padded, probes)); diff != "" {
			t.Errorf("spaces around %q change the versions it meets (-bare +padded):\n%s", text, diff)
		}
	})
}
