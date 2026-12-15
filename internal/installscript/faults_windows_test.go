package installscript

import (
	"strconv"
	"strings"
	"testing"
)

// moveFaults is what a shell runs before the script to make Move-Item fail
// as it does while another program holds a file: the first n moves of each
// kind fail with the error of a file in use, and every other move goes
// through. The script runs in the same scope, so its calls reach this
// function first, and the shell prints which moves it made fail.
//
// The kinds, each with the variable that holds n:
//   - FRESH, PHPV_TEST_FAIL_FRESH: the move of the new file, with no
//     phpv.exe.old beside it, so the old phpv.exe is not set aside yet;
//   - ASIDE, PHPV_TEST_FAIL_ASIDE: the same move once phpv.exe.old exists;
//   - TARGET, PHPV_TEST_FAIL_TARGET: phpv.exe renamed to phpv.exe.old;
//   - OLD, PHPV_TEST_FAIL_OLD: phpv.exe.old renamed back to phpv.exe.
const moveFaults = `$global:Left = @{ FRESH = [int]$env:PHPV_TEST_FAIL_FRESH; ASIDE = [int]$env:PHPV_TEST_FAIL_ASIDE; ` +
	`TARGET = [int]$env:PHPV_TEST_FAIL_TARGET; OLD = [int]$env:PHPV_TEST_FAIL_OLD }; $global:Injected = @(); ` +
	`function Move-Item { [CmdletBinding()] param([string]$LiteralPath, [string]$Destination, [switch]$Force); ` +
	`$leaf = Split-Path -Leaf $LiteralPath; $kind = ''; ` +
	`if ($leaf -like '.tmp-phpv.exe-*') { $kind = 'FRESH'; if (Test-Path -LiteralPath ($Destination + '.old')) { $kind = 'ASIDE' } } ` +
	`elseif ($leaf -eq 'phpv.exe') { $kind = 'TARGET' } elseif ($leaf -eq 'phpv.exe.old') { $kind = 'OLD' }; ` +
	`if ($kind -and $global:Left[$kind] -gt 0) { $global:Left[$kind]--; $global:Injected += $kind; ` +
	`throw [IO.IOException]::new('The process cannot access the file because it is being used by another process.') }; ` +
	`Microsoft.PowerShell.Management\Move-Item -LiteralPath $LiteralPath -Destination $Destination -Force:$Force }; `

// injectedLine is the line that tells which moves a shell made fail.
const injectedLine = `'INJECTED=' + ($global:Injected -join ','); `

// moves says how many moves of each kind moveFaults makes fail.
type moves struct {
	fresh, aside, target, old int
}

// setMoveFaults sets the variables that moveFaults reads, so the moves of m
// fail.
func (s *scenario) setMoveFaults(m moves) {
	s.env["PHPV_TEST_FAIL_FRESH"] = strconv.Itoa(m.fresh)
	s.env["PHPV_TEST_FAIL_ASIDE"] = strconv.Itoa(m.aside)
	s.env["PHPV_TEST_FAIL_TARGET"] = strconv.Itoa(m.target)
	s.env["PHPV_TEST_FAIL_OLD"] = strconv.Itoa(m.old)
}

// runWithMoveFaults runs the script in the wrapper, with the moves of m made
// to fail, and returns everything the shell printed.
func (s *scenario) runWithMoveFaults(t *testing.T, m moves) string {
	t.Helper()

	s.setMoveFaults(m)

	out, _ := s.command(t, moveFaults+wrapperBody+injectedLine+`exit 0`)

	return out
}

// injected returns the kinds of the moves that failed, in order, from the
// output of runWithMoveFaults.
func injected(t *testing.T, output string) []string {
	t.Helper()

	return listed(t, output, "INJECTED=")
}

// listed returns the items of the line that starts with key, which the
// shell printed as a list separated by commas.
func listed(t *testing.T, output, key string) []string {
	t.Helper()

	_, rest, found := strings.Cut(output, key)
	if !found {
		t.Fatalf("the shell did not print %s:\n%s", key, output)
	}

	line, _, _ := strings.Cut(rest, "\n")
	if line = strings.TrimSpace(line); line == "" {
		return nil
	}

	return strings.Split(line, ",")
}

// times returns kind, n times.
func times(kind string, n int) []string {
	return strings.Split(strings.TrimSuffix(strings.Repeat(kind+",", n), ","), ",")
}
