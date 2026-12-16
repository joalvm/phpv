package composer

import "testing"

// The versions that each case meets are the answer of Composer 2.11.4, asked
// of Composer\Semver\Semver::satisfies for each version of probeList. They
// were not written from what phpv answers.

// exactCases returns the cases of a version alone.
func exactCases() []constraintCase {
	return []constraintCase{
		{"8.1.2", "8.1.2"},
		{"=8.1.2", "8.1.2"},
		{"==8.1.2", "8.1.2"},
		{"8.1", "8.1.0"},
		{"=8.1", "8.1.0"},
		{"==8.1", "8.1.0"},
		{"8", "8.0.0"},
		{"0.3", "0.3.0"},
		{"8.4.28", "8.4.28"},
		{"v8.1.2", "8.1.2"},
		{"=v8.1", "8.1.0"},
	}
}

func TestParseConstraint_ExactVersion(t *testing.T) {
	t.Parallel()

	assertMeets(t, exactCases())
}

// notEqualCases returns the cases of != and <>.
func notEqualCases() []constraintCase {
	return []constraintCase{
		{"!=8.1.2", "0.0.0..8.1.1 8.1.3..10.0.0"},
		{"<>8.1.2", "0.0.0..8.1.1 8.1.3..10.0.0"},
		{"!=8.1", "0.0.0..8.0.30 8.1.1..10.0.0"},
		{"<>8", "0.0.0..7.4.33 8.0.30..10.0.0"},
		{"!=0.3", "0.0.0..0.2.9 0.3.5..10.0.0"},
	}
}

func TestParseConstraint_NotEqual(t *testing.T) {
	t.Parallel()

	assertMeets(t, notEqualCases())
}

// comparisonCases returns the cases of the four comparisons.
func comparisonCases() []constraintCase {
	return []constraintCase{
		{">8.1", "8.1.1..10.0.0"},
		{">=8.1", "8.1.0..10.0.0"},
		{"<8.1", "0.0.0..8.0.30"},
		{"<=8.1", "0.0.0..8.1.0"},
		{">8.1.2", "8.1.3..10.0.0"},
		{">=8.1.2", "8.1.2..10.0.0"},
		{"<8.1.2", "0.0.0..8.1.1"},
		{"<=8.1.2", "0.0.0..8.1.2"},
		{">8", "8.0.30..10.0.0"},
		{"<9", "0.0.0..8.99.99"},
		{"<=8", "0.0.0..8.0.0"},
		{">=0.3", "0.3.0..10.0.0"},
		{"<0.3.5", "0.0.0..0.3.0"},
		{"<=0.3.5", "0.0.0..0.3.5"},
	}
}

func TestParseConstraint_Comparisons(t *testing.T) {
	t.Parallel()

	assertMeets(t, comparisonCases())
}

// wildcardCases returns the cases of the wildcards.
func wildcardCases() []constraintCase {
	return []constraintCase{
		{"8.1.*", "8.1.0..8.1.34"},
		{"8.*", "8.0.0..8.99.99"},
		{"*", "0.0.0..10.0.0"},
		{"8.1.x", "8.1.0..8.1.34"},
		{"8.X", "8.0.0..8.99.99"},
		{"x", "0.0.0..10.0.0"},
		{"0.*", "0.0.0..0.4.0"},
		{"0.0.*", "0.0.0..0.0.4"},
		{"8.1.2.*", "8.1.2"},
		{"8.*.*", "8.0.0..8.99.99"},
		{"8.1.*.*", "8.1.0..8.1.34"},
		{"*.*", "0.0.0..10.0.0"},
		{"x.x.x", "0.0.0..10.0.0"},
		{"v*", "0.0.0..10.0.0"},
		{"v8.*", "8.0.0..8.99.99"},
		{"v*", "0.0.0..10.0.0"},
		{"*.*", "0.0.0..10.0.0"},
	}
}

func TestParseConstraint_Wildcards(t *testing.T) {
	t.Parallel()

	assertMeets(t, wildcardCases())
}

// tildeCases returns the cases of the tilde.
func tildeCases() []constraintCase {
	return []constraintCase{
		{"~8.1", "8.1.0..8.99.99"},
		{"~8.1.2", "8.1.2..8.1.34"},
		{"~8", "8.0.0..8.99.99"},
		{"~0.3", "0.3.0..0.4.0"},
		{"~0.0", "0.0.0..0.4.0"},
		{"~0.0.3", "0.0.3..0.0.4"},
		{"~0", "0.0.0..0.4.0"},
		{"~8.0", "8.0.0..8.99.99"},
		{"~v8.1", "8.1.0..8.99.99"},
		{"~8.4.28", "8.4.28..8.4.29"},
	}
}

func TestParseConstraint_Tilde(t *testing.T) {
	t.Parallel()

	assertMeets(t, tildeCases())
}

// caretCases returns the cases of the caret.
func caretCases() []constraintCase {
	return []constraintCase{
		{"^8.1", "8.1.0..8.99.99"},
		{"^8.1.2", "8.1.2..8.99.99"},
		{"^8", "8.0.0..8.99.99"},
		{"^0.3", "0.3.0..0.3.5"},
		{"^0.0.3", "0.0.3"},
		{"^0.0", "0.0.0..0.0.4"},
		{"^0", "0.0.0..0.4.0"},
		{"^1.2.3", "1.2.3"},
		{"^8.0", "8.0.0..8.99.99"},
		{"^v8.1", "8.1.0..8.99.99"},
		{"^0.0.0", "0.0.0"},
		{"^8.4.28", "8.4.28..8.99.99"},
	}
}

func TestParseConstraint_Caret(t *testing.T) {
	t.Parallel()

	assertMeets(t, caretCases())
}

// rangeCases returns the cases of the ranges with a hyphen.
func rangeCases() []constraintCase {
	return []constraintCase{
		{"8.1 - 8.3", "8.1.0..8.3.3"},
		{"8.1 - 8.3.2", "8.1.0..8.3.2"},
		{"8 - 9", "8.0.0..9.1.0"},
		{"8.1 - 8", "8.1.0..8.99.99"},
		{"8.1.2 - 8.3", "8.1.2..8.3.3"},
		{"8.0 - 8.3.0", "8.0.0..8.3.0"},
		{"8 - 9.0", "8.0.0..9.0.1"},
		{"8.3 - 8.1", ""},
		{"v8.1 - v8.3", "8.1.0..8.3.3"},
		{"0.3 - 0.4", "0.3.0..0.4.0"},
	}
}

func TestParseConstraint_Range(t *testing.T) {
	t.Parallel()

	assertMeets(t, rangeCases())
}

// suffixCases returns the cases of the stability suffixes.
func suffixCases() []constraintCase {
	return []constraintCase{
		{"^8.1@dev", "8.1.0..8.99.99"},
		{"^8.1-dev", "8.1.0..8.99.99"},
		{"^8.1RC1", "8.1.0..8.99.99"},
		{"^8.1-RC1", "8.1.0..8.99.99"},
		{"^8.1.0-RC1", "8.1.0..8.99.99"},
		{"~8.1@dev", "8.1.0..8.99.99"},
		{"~8.1.2-dev", "8.1.2..8.1.34"},
		{">=8.1-RC1", "8.1.0..10.0.0"},
		{">=8.1@dev", "8.1.0..10.0.0"},
		{">8.1@dev", "8.1.0..10.0.0"},
		{">8.1@RC", "8.1.0..10.0.0"},
		{">8.1.0-dev", "8.1.0..10.0.0"},
		{">8.1.0", "8.1.1..10.0.0"},
		{">8.1.0@dev", "8.1.0..10.0.0"},
		{"<8.1@dev", "0.0.0..8.0.30"},
		{"<=8.1.0-dev", "0.0.0..8.0.30"},
		{"<=8.1.0-RC1", "0.0.0..8.0.30"},
		{"<=8.1.0-alpha2", "0.0.0..8.0.30"},
		{"<=8.1.0@dev", "0.0.0..8.0.30"},
		{"<=8.1.0", "0.0.0..8.1.0"},
		{"8.1.0-dev", ""},
		{"8.1.0@dev", "8.1.0"},
		{"8.1@stable", "8.1.0"},
		{">8.1.0@stable", "8.1.1..10.0.0"},
		{"<=8.1.0@stable", "0.0.0..8.1.0"},
		{"!=8.1.0@stable", "0.0.0..8.0.30 8.1.1..10.0.0"},
		{"*@stable", "0.0.0..10.0.0"},
		{"==8.1.0-dev", ""},
		{"!=8.1.0-dev", "0.0.0..10.0.0"},
		{"<>8.1.0-RC1", "0.0.0..10.0.0"},
		{"8.1.*@dev", "8.1.0..8.1.34"},
		{"8.*@stable", "8.0.0..8.99.99"},
		{"*@dev", "0.0.0..10.0.0"},
		{"8.1 - 8.3-dev", "8.1.0..8.2.36"},
		{"8.1 - 8.3RC1", "8.1.0..8.2.36"},
		{"8.1-dev - 8.3", "8.1.0..8.3.3"},
		{"8.1RC1 - 8.3", "8.1.0..8.3.3"},
		{"^8.1-beta2", "8.1.0..8.99.99"},
		{"^8.1.0-alpha.1", "8.1.0..8.99.99"},
		{">=8.1.0-b1", "8.1.0..10.0.0"},
		{">=8.1.0a", "8.1.0..10.0.0"},
		{"^8.1@STABLE", "8.1.0..8.99.99"},
		{">8.1@DEV", "8.1.0..10.0.0"},
		{"^8.1-RC1-dev", "8.1.0..8.99.99"},
		{"8.1.0-beta.1", ""},
		{"<8.1.0-rc.1", "0.0.0..8.0.30"},
		{"~8.1.0-a", "8.1.0..8.1.34"},
	}
}

func TestParseConstraint_StabilitySuffix(t *testing.T) {
	t.Parallel()

	assertMeets(t, suffixCases())
}
