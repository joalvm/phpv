package installscript

import (
	"strings"
	"testing"

	"github.com/google/go-cmp/cmp"
)

// stopHalfway runs the script in a PowerShell of its own inside the shell,
// and stops it as Ctrl-C does, which runs the finally blocks and no catch,
// once the old phpv.exe is set aside. The move of the new file waits there,
// so the stop always comes between the two moves.
const stopHalfway = `$inner = [powershell]::Create(); ` +
	`$null = $inner.AddScript('function Move-Item { [CmdletBinding()] param([string]$LiteralPath, [string]$Destination); ' + ` +
	`'if ((Split-Path -Leaf $LiteralPath) -like ''.tmp-phpv.exe-*'') { Start-Sleep 120 }; ' + ` +
	`'Microsoft.PowerShell.Management\Move-Item -LiteralPath $LiteralPath -Destination $Destination }; ' + ` +
	`[IO.File]::ReadAllText($env:PHPV_TEST_SCRIPT)); ` +
	`$target = Join-Path $env:PHPV_HOME 'bin\phpv.exe'; $running = $inner.BeginInvoke(); ` +
	`while (-not $running.IsCompleted -and ((Test-Path -LiteralPath $target) -or -not (Test-Path -LiteralPath ($target + '.old')))) { Start-Sleep -Milliseconds 20 }; ` +
	`'STOPPED=' + (-not $running.IsCompleted); $inner.Stop(); exit 0`

func TestInstall_AScriptStoppedBetweenItsTwoMovesPutsTheOldPhpvBack(t *testing.T) {
	t.Parallel()

	eachShell(t, func(t *testing.T, sh shell) {
		t.Helper()

		s := newScenario(t, sh, zipsOf(t, "amd64"))
		s.installPhpv(t, []byte(older))

		before := s.files(t)

		out, _ := s.command(t, stopHalfway)
		if !strings.Contains(out, "STOPPED=True") {
			t.Fatalf("the script ended before the stop, so the test proves nothing:\n%s", out)
		}

		if diff := cmp.Diff(before, s.files(t)); diff != "" {
			t.Errorf("files of the phpv folder (-before +after):\n%s", diff)
		}

		s.assertClean(t)
	})
}
