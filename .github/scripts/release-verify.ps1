# What the steps of release-verify.yml share to try a published release of
# phpv as a user meets it. Each failure says what was expected and what came
# instead. Windows PowerShell 5.1 runs this file too, so it holds ASCII only;
# the functions that ask GitHub what was published need PowerShell 7.
#
# A step loads it with: . .github/scripts/release-verify.ps1

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

$releases = 'https://github.com/joalvm/phpv/releases'

# Stop-Check fails the step, and shows the failure on the summary of the run.
function Stop-Check($what, $expected, $got) {
    $failure = "${what}: expected $expected, got $got"
    Write-Host "::error::$($failure -replace '\r?\n', '%0A')"
    throw $failure
}

# Invoke-Checked runs a program, prints what it says and gives it back, and
# fails when its exit code is not 0. A line on stderr is text here, not an
# error: Windows PowerShell 5.1 would stop at the first one.
function Invoke-Checked {
    $program = $args[0]
    $rest = @($args | Select-Object -Skip 1)
    $ErrorActionPreference = 'Continue'

    # A script, like scoop, may leave no exit code of its own.
    $global:LASTEXITCODE = 0

    Write-Host "> $program $rest"
    $said = (& $program @rest 2>&1 | ForEach-Object { Write-Host "$_"; "$_" }) -join "`n"
    if ($LASTEXITCODE -ne 0) {
        Stop-Check "$program $rest" 'exit code 0' "exit code $LASTEXITCODE`n$said"
    }

    $said
}

# Expect-Match fails unless what a command said matches pattern.
function Expect-Match($command, $said, $pattern) {
    if ($said -notmatch $pattern) {
        Stop-Check $command "a text that matches '$pattern'" "'$said'"
    }
}

# Get-Status gives the HTTP status that a published file answers with.
function Get-Status($url) {
    (Invoke-WebRequest -Uri $url -Method Head -UseBasicParsing -SkipHttpErrorCheck).StatusCode
}

# Set-ReleaseUnderTest names the release that the next steps try: the tag
# asked for, or the latest one when none is. It fails when GitHub publishes no
# release of that tag.
function Set-ReleaseUnderTest($asked) {
    $answer = Invoke-WebRequest -Uri "$releases/latest" -Method Head -UseBasicParsing
    $latest = $answer.BaseResponse.RequestMessage.RequestUri.Segments[-1]

    $tag = $latest
    if ($asked) {
        $tag = $asked
    }

    if ($tag -cnotmatch '^v\d+\.\d+\.\d+$') {
        Stop-Check 'The tag' 'vMAJOR.MINOR.PATCH' "'$tag'"
    }

    $status = Get-Status "$releases/download/$tag/checksums.txt"
    if ($status -ne 200) {
        Stop-Check "Release $tag" 'a published release with its checksums.txt' "HTTP $status"
    }

    Write-Host "Release under test: $tag. Latest release: $latest."
    "PHPV_TAG=$tag" >> $env:GITHUB_ENV
    "PHPV_LATEST=$(($tag -ceq $latest).ToString().ToLower())" >> $env:GITHUB_ENV
}

# Get-PreviousTag gives the newest published release older than tag.
function Get-PreviousTag($tag) {
    $older = git ls-remote --tags --refs https://github.com/joalvm/phpv |
        ForEach-Object { ($_ -split 'refs/tags/')[1] } |
        Where-Object { $_ -cmatch '^v\d+\.\d+\.\d+$' -and [version]$_.Substring(1) -lt [version]$tag.Substring(1) } |
        Sort-Object { [version]$_.Substring(1) } -Descending

    foreach ($candidate in $older) {
        if ((Get-Status "$releases/download/$candidate/checksums.txt") -eq 200) {
            return $candidate
        }
    }

    Stop-Check "The release before $tag" 'a published release' 'none'
}

# Save-ReleaseZip puts in folder the phpv.exe of the release tag, out of the
# zip of this machine, checked against the checksums of that release.
function Save-ReleaseZip($tag, $folder) {
    $arch = $env:PROCESSOR_ARCHITECTURE.ToLower()
    $name = "phpv_$($tag.Substring(1))_windows_$arch.zip"
    $work = Join-Path $env:RUNNER_TEMP "release-$tag"
    New-Item -ItemType Directory -Force -Path $work, $folder | Out-Null

    foreach ($file in 'checksums.txt', $name) {
        Invoke-WebRequest -UseBasicParsing -Uri "$releases/download/$tag/$file" -OutFile (Join-Path $work $file)
    }

    $pattern = "^([0-9a-f]{64})\s+\*?$([regex]::Escape($name))$"
    $line = Select-String -LiteralPath (Join-Path $work 'checksums.txt') -Pattern $pattern
    if (-not $line) {
        Stop-Check "checksums.txt of $tag" "a line for $name" 'none'
    }

    $want = $line.Matches[0].Groups[1].Value
    $got = (Get-FileHash -Algorithm SHA256 -LiteralPath (Join-Path $work $name)).Hash
    if ($got -ne $want) {
        Stop-Check "The SHA-256 of $name" $want $got
    }

    Expand-Archive -LiteralPath (Join-Path $work $name) -DestinationPath (Join-Path $work 'unzipped') -Force
    Copy-Item -LiteralPath (Join-Path $work 'unzipped\phpv.exe') -Destination $folder -Force
}

# Use-NewTerminal gives this step the environment of a terminal opened now on
# a clean Windows: the PATH and the PHPV_HOME that the registry holds. The
# runner image has a PHP and a Composer of its own in the system PATH, which
# wins over the user PATH, so their folders leave it, and so do the variables
# that would send PHP or Composer somewhere else.
function Use-NewTerminal {
    $programs = 'php.exe', 'php.bat', 'php.cmd', 'composer.exe', 'composer.bat', 'composer.cmd'
    $folders = @()

    foreach ($folder in [Environment]::GetEnvironmentVariable('Path', 'Machine') -split ';') {
        if (-not $folder) {
            continue
        }

        if ($programs | Where-Object { [IO.File]::Exists([IO.Path]::Combine($folder, $_)) }) {
            Write-Host "Left out of the system PATH: $folder"
            continue
        }

        $folders += $folder
    }

    $folders += [Environment]::GetEnvironmentVariable('Path', 'User') -split ';' | Where-Object { $_ }
    $env:Path = $folders -join ';'
    $env:PHPV_HOME = [Environment]::GetEnvironmentVariable('PHPV_HOME', 'User')
    Remove-Item -Path Env:PHPRC, Env:PHP_INI_SCAN_DIR, Env:COMPOSER_HOME -ErrorAction SilentlyContinue
}

# Expect-PhpvVersion fails unless phpv --version says tag.
function Expect-PhpvVersion($tag) {
    $said = Invoke-Checked phpv --version
    if ($said.Trim() -cne "phpv $tag") {
        Stop-Check 'phpv --version' "'phpv $tag'" "'$said'"
    }
}

# Expect-ActivePhp fails unless the active PHP is an 8.5, through current and
# as the php of the terminal, and composer runs with that very PHP.
function Expect-ActivePhp {
    $current = Join-Path $env:PHPV_HOME 'current\php.exe'
    $said = Invoke-Checked $current -v
    if ($said -notmatch '(?m)^PHP (8\.5\.\d+) ') {
        Stop-Check "$current -v" 'PHP 8.5' "'$said'"
    }

    $version = [regex]::Escape($Matches[1])
    Expect-Match 'php -v' (Invoke-Checked php -v) "(?m)^PHP $version "
    Expect-Match 'composer --version' (Invoke-Checked composer --version) "(?m)^PHP version $version\s"
}
