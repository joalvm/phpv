//go:build e2e && windows

// The real end-to-end test of the constraints asks the real Composer, which
// the real PHP runs, and runs in e2e-real.yml with the other real tests:
//
//	go test -tags e2e -count=1 -run '^TestRealPHP_Constraint' ./internal/app

package app_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/joalvm/phpv/internal/composer"
	"github.com/joalvm/phpv/internal/phpbuild"
)

// satisfiesScript prints, for each constraint of a JSON file, whether each
// version of it satisfies the constraint, as the Composer of the phar at its
// first argument decides it, or that Composer refuses the constraint. This
// is the check that Composer makes of the PHP of a project, and it is the
// Semver of the phar that makes it.
const satisfiesScript = `<?php
require 'phar://' . str_replace('\\', '/', $argv[1]) . '/vendor/autoload.php';
$input = json_decode(file_get_contents($argv[2]), true);
$answers = [];
foreach ($input['constraints'] as $constraint) {
    try {
        $meets = [];
        foreach ($input['versions'] as $version) {
            $meets[] = Composer\Semver\Semver::satisfies($version, $constraint);
        }
        $answers[] = ['constraint' => $constraint, 'meets' => $meets];
    } catch (Throwable $e) {
        $answers[] = ['constraint' => $constraint, 'refused' => $e->getMessage()];
    }
}
echo json_encode($answers);
`

// constraintVersions returns the versions that every constraint is asked
// about: at the limits that the constraints below draw, and beside them.
func constraintVersions() []string {
	return []string{
		"0.0.3", "0.0.4", "0.3.5", "0.4.0", "7.4.33", "8.0.0", "8.0.30", "8.1.0", "8.1.1", "8.1.2", "8.1.3",
		"8.1.34", "8.2.0", "8.3.0", "8.4.28", "8.5.0", "8.5.13", "8.99.99", "9.0.0", "9.0.1", "10.0.0",
	}
}

// realConstraint is a constraint to ask Composer about.
type realConstraint struct {
	text string

	// table says that the constraint is a form of the table of terminal.md,
	// which phpv must answer, and not a mistake, which it may leave to
	// Composer.
	table bool
}

// composerAnswer is what satisfiesScript prints for one constraint.
type composerAnswer struct {
	Constraint string `json:"constraint"`
	Meets      []bool `json:"meets"`
	Refused    string `json:"refused"`
}

// minimums are the least of each count that the test must see, for the
// rest of it to mean anything.
const (
	minConstraints = 200
	minVersions    = 15
)

// TestRealPHP_ConstraintsAreMetAsTheRealComposerDecidesWithTheRealPHP does
// not call t.Parallel: it installs a real PHP, so it shares the folder of
// cached zips with the other real tests, and two of them cannot fill or tidy
// it at once.
func TestRealPHP_ConstraintsAreMetAsTheRealComposerDecidesWithTheRealPHP(t *testing.T) {
	root := filepath.Join(t.TempDir(), "phpv ñandú")
	writeRealLayer(t, root)

	phpv := realPHPV(t, root, startZipCache(t))
	patch := installReal(t, phpv, root, "8.5", true)
	runJSON(t, phpv, "install", "composer")

	constraints, texts := realConstraints(), constraintVersions()
	if len(constraints) < minConstraints || len(texts) < minVersions {
		t.Fatalf("the test asks about %d constraints and %d versions, want %d and %d or more", len(constraints), len(texts), minConstraints, minVersions)
	}

	answers := askRealComposer(t, filepath.Join(root, "versions", "8.5", "php.exe"), filepath.Join(root, "composer", "composer.phar"), constraints, texts)
	got := compareWithComposer(t, constraints, answers, parseConstraintVersions(t, texts))

	t.Logf("PHP %s asked the real Composer about %d constraints and %d versions: phpv answered %d, Composer refused %d, %d answers meet and %d do not",
		patch, len(constraints), len(texts), got.answered, got.refused, got.met, got.unmet)

	// Without these, a script that prints nothing, or only refusals, or only
	// versions that all meet, would let the test pass.
	if got.answered < minConstraints*3/4 || got.refused < 10 || got.met < 100 || got.unmet < 100 {
		t.Errorf("phpv answered %d constraints, Composer refused %d, %d answers meet and %d do not; want at least %d, 10, 100 and 100: the test no longer compares enough",
			got.answered, got.refused, got.met, got.unmet, minConstraints*3/4)
	}
}

// tally counts what compareWithComposer saw.
type tally struct {
	// answered are the constraints that phpv read, refused those that
	// Composer refused, and met and unmet the answers of the versions to
	// the constraints that phpv read.
	answered, refused, met, unmet int
}

// compareWithComposer fails the test for each constraint of the table that
// phpv does not read, for each that phpv reads and Composer refuses, and for
// each version that phpv answers in another way than Composer does.
func compareWithComposer(t *testing.T, constraints []realConstraint, answers []composerAnswer, versions []constraintVersion) tally {
	t.Helper()

	var got tally

	for i, answer := range answers {
		want := constraints[i]
		if answer.Constraint != want.text {
			t.Fatalf("Composer answered the constraint %q in the place of %q", answer.Constraint, want.text)
		}

		if answer.Refused != "" {
			got.refused++
		}

		constraint, err := composer.ParseConstraint(want.text)

		switch {
		case err != nil && want.table:
			t.Errorf("ParseConstraint(%q) = %v, want an answer: it is a form of the table", want.text, err)
		case err != nil:
		case answer.Refused != "":
			t.Errorf("ParseConstraint(%q) reads a constraint that Composer refuses with %q", want.text, answer.Refused)
		default:
			met := compareVersions(t, want.text, constraint, answer.Meets, versions)
			got.answered++
			got.met += met
			got.unmet += len(versions) - met
		}
	}

	return got
}

// compareVersions fails the test for each version that constraint, which is
// the reading of text, answers in another way than meets, and returns how many
// of the answers of Composer in meets are that the version meets it.
func compareVersions(t *testing.T, text string, constraint composer.Constraint, meets []bool, versions []constraintVersion) int {
	t.Helper()

	met := 0

	for i, version := range versions {
		if allowed := constraint.Allows(version.version); allowed != meets[i] {
			t.Errorf("%q allows PHP %s = %t, but Composer says %t", text, version.text, allowed, meets[i])
		}

		if meets[i] {
			met++
		}
	}

	return met
}

// constraintVersion is a version that every constraint is asked about, as
// text for Composer and as a value for phpv.
type constraintVersion struct {
	text    string
	version phpbuild.Version
}

// parseConstraintVersions returns texts as versions.
func parseConstraintVersions(t *testing.T, texts []string) []constraintVersion {
	t.Helper()

	versions := make([]constraintVersion, len(texts))

	for i, text := range texts {
		version, err := phpbuild.ParseVersion(text)
		if err != nil {
			t.Fatalf("ParseVersion(%q) = %v", text, err)
		}

		versions[i] = constraintVersion{text: text, version: version}
	}

	return versions
}

// askRealComposer runs the php.exe at php, with no php.ini, on
// satisfiesScript for the composer.phar at phar, and returns its answer for
// each constraint, in order, with each of versions.
func askRealComposer(t *testing.T, php, phar string, constraints []realConstraint, versions []string) []composerAnswer {
	t.Helper()

	dir := t.TempDir()
	script, input := filepath.Join(dir, "satisfies.php"), filepath.Join(dir, "input.json")

	texts := make([]string, len(constraints))
	for i, constraint := range constraints {
		texts[i] = constraint.text
	}

	data, err := json.Marshal(map[string]any{"constraints": texts, "versions": versions})
	if err != nil {
		t.Fatal(err)
	}

	for path, content := range map[string][]byte{script: []byte(satisfiesScript), input: data} {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatalf("write %s: %v", path, err)
		}
	}

	cmd := exec.CommandContext(t.Context(), php, "-n", script, phar, input)
	cmd.Dir = dir
	// PHPRC and PHP_INI_SCAN_DIR would make PHP read a php.ini that -n skips.
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool {
		name, _, _ := strings.Cut(entry, "=")

		return strings.EqualFold(name, "PHPRC") || strings.EqualFold(name, "PHP_INI_SCAN_DIR")
	})

	var stdout, stderr strings.Builder

	cmd.Stdout, cmd.Stderr = &stdout, &stderr

	if err := cmd.Run(); err != nil {
		t.Fatalf("php satisfies.php: %v, stderr %q", err, stderr.String())
	}

	var answers []composerAnswer
	if err := json.Unmarshal([]byte(stdout.String()), &answers); err != nil || len(answers) != len(constraints) {
		t.Fatalf("php satisfies.php printed %d answers for %d constraints (%v), stdout %.200q, stderr %q", len(answers), len(constraints), err, stdout.String(), stderr.String())
	}

	return answers
}

// realConstraints returns the constraints to ask Composer about: each form
// of the table of terminal.md on a few versions, with the stability suffixes
// and the ways to join them, and then the mistakes.
func realConstraints() []realConstraint {
	var out []realConstraint

	for _, text := range tableConstraints() {
		out = append(out, realConstraint{text: text, table: true})
	}

	for _, text := range mistakeConstraints() {
		out = append(out, realConstraint{text: text})
	}

	return out
}

// tableConstraints returns the constraints of the forms of the table.
func tableConstraints() []string {
	var out []string

	for _, version := range []string{"8", "8.1", "8.1.2", "0.3", "0.0.3", "8.5.13", "9.0", "7.4.33"} {
		for _, prefix := range []string{"", "=", "==", "!=", "<>", ">", ">=", "<", "<=", ">= ", "< ", "v", "^", "~", ">=v"} {
			out = append(out, prefix+version)
		}
	}

	out = append(out,
		"*", "x", "X", "v*", "*.*", "8.*", "8.x", "8.X", "8.1.*", "8.1.x", "0.*", "0.0.*", "8.*.*", "9.*", "10.*",
		"8.1 - 8.3", "8.1 - 8.3.2", "8.1.2 - 8.3", "0.3 - 8", "8 - 8", "7.4.33 - 8.0", "8.1.2 - 8.1.34", "8.5.13 - 9.0.1", "v8.1 - v8.3",
		"8.1.0-dev", "8.1.0-RC1", ">=8.1.0-dev", ">8.1.0-dev", "<8.1.0-dev", "<=8.1.0-dev", "!=8.1.0-dev", "==8.1.0-dev",
		">=8.1.0-RC1", ">8.1.0-RC1", "<=8.1.0-beta2", "<8.1.0-alpha1", "^8.1.0-RC1", "~8.1.0-beta",
		"8.1@dev", ">=8.1@dev", ">8.1@dev", "<8.1@dev", "<=8.1@dev", "!=8.1@dev", "==8.1@dev", "^8.1@dev", "~8.1@dev",
		"8.1.*@dev", "*@dev", ">8.1.0@RC", "<=8.1.0@beta", ">8.1.0@alpha", ">8.1.0@stable", "<=8.1.0@stable", "!=8.1.0@stable",
		"8.1 - 8.3-dev", "8.1 - 8.3RC1", "8.1-dev - 8.3", "8.1 - 8.3.2-dev",
	)

	return append(out, joinedConstraints()...)
}

// joinedConstraints returns constraints that join others, with every
// separator that Composer reads.
func joinedConstraints() []string {
	var out []string

	for _, both := range []string{" ", ",", ", ", " ,", "  ", " , ", ",  "} {
		out = append(out, ">=8.1"+both+"<8.3", "^8.1"+both+"!=8.1.5", ">=7.4"+both+"<8.0"+both+"!=7.4.33", "8.*"+both+"<8.4")
	}

	for _, either := range []string{" || ", "||", " | ", "|", " ||", "|| ", "  ||  "} {
		out = append(out, "^7.4"+either+"^8.1", "8.1.*"+either+"8.3.*"+either+"^9.0", "~8.0.30"+either+"0.3.*", "8.1.2"+either+"8.5.13")
	}

	return append(out,
		">=8.1 <8.3 || >=9.0", ">=8.1,<8.3 || >=9.0 <9.1", "^7.4 || ^8.1 <8.3", ">= 8.1 < 8.3", ">= 8.1, < 8.3",
		"^8.1 || ^8.3 || ^9", "<8.0 || >8.5", "  ^8.1  ", " >=8.1 , <8.3 ", "^8.1 ||^9.0", "^8.1|| ^9.0",
	)
}

// mistakeConstraints returns constraints that Composer refuses and those
// that it reads in a way that phpv does not: phpv answers none, or answers as
// Composer does.
func mistakeConstraints() []string {
	return []string{
		"", " ", "^8.1 ||", "|| ^8.1", "||", "|", ">=8.1,", ",>=8.1", ">=8.1,,<8.3", ">=8.1.*", "!=8.1.*", "^8.1.*", "~8.1.*",
		"<8.1.*", "8.1-8.3", "8.1 -8.3", "8.1- 8.3", "8.1  -  8.3", "8.1 - 8.3 - 8.5", ">=8.1&&<8.3", "foo", "^8.1 || foo",
		"^ 8.1", "~ 8.1", "~>8.1", "^", "~", ">=", "=>8.1", "=<8.1", "8.1.* - 8.3", "8.1 - 8.*", ">=8.1 - 8.3", ">== 8.1", "! =8.1",
		"dev", "stable", "rc", "@dev", "8.1.0-dev.dev", "V8.*", "8.1 - 8.3@dev", "8.1.0-dev1",
		"8.1.2.3", "^8.1.2.3", "~8.1.2.3", "8.1.2.*", "8.1.x.x", "dev-main", "dev-main#abc", "8.x-dev", "8.1.x-dev", "8.1 as 8.2",
		"master", "^8.1+build", "V8.1", "8.1.", "8.1-", "8.1_", "8.1.0-patch1", "^8.1-p1", ">=8.1.0-pl2", "8.1.0-stable", ">= 8.1@dev",
		"20240101", "123456", "100000.0", "08.1", "8.01", "^00.3", "!=08.1.0", ">=8.1.00", "8.1-dev-dev",
		">=8.1.9223372036854775806", ">=8.1.9223372036854775807", ">=8.1.9223372036854775808", "<=8.1.9223372036854775806",
	}
}
