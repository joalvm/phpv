# Installs phpv. Run it from a PowerShell prompt with:
#
#   irm https://github.com/joalvm/phpv/releases/latest/download/install.ps1 | iex
#
# It downloads the latest phpv for this machine, checks the zip against the
# checksums of the release, puts phpv.exe in the bin folder of the phpv
# folder, and runs phpv setup.
#
# It runs in Windows PowerShell 5.1 and in PowerShell 7. It never calls exit,
# which would close the shell that runs irm | iex: a failure throws an error
# instead. Its lines are in English; phpv setup prints the rest in your
# language.
#
# PHPV_HOME names the phpv folder, which is %LOCALAPPDATA%\phpv without it.
# PHPV_RELEASES_URL replaces https://github.com/joalvm/phpv/releases, for
# tests and mirrors.

& {
    # Everything below runs in a scope of its own, so these two settings and
    # every variable go away with it and the shell of the caller keeps its own.
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'

    # Windows PowerShell 5.1 does not ask for TLS 1.2, which GitHub needs.
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    # The architecture of the machine, not of this shell: a 32-bit shell on
    # 64-bit Windows says x86 in PROCESSOR_ARCHITECTURE and gives the machine's
    # in PROCESSOR_ARCHITEW6432.
    $machine = $env:PROCESSOR_ARCHITEW6432
    if (-not $machine) {
        $machine = $env:PROCESSOR_ARCHITECTURE
    }

    switch ($machine) {
        'AMD64' { $arch = 'amd64' }
        'ARM64' { $arch = 'arm64' }
        default { throw "phpv needs 64-bit Windows, on an x64 or an ARM64 processor. This machine reports '$machine'." }
    }

    $releases = $env:PHPV_RELEASES_URL
    if (-not $releases) {
        $releases = 'https://github.com/joalvm/phpv/releases'
    }
    $releases = $releases.TrimEnd('/')

    $phpvHome = $env:PHPV_HOME
    if (-not $phpvHome) {
        if (-not $env:LOCALAPPDATA) {
            throw 'Set PHPV_HOME to the folder where phpv goes: LOCALAPPDATA is not set either.'
        }
        $phpvHome = Join-Path $env:LOCALAPPDATA 'phpv'
    }

    function Save-Download($url, $path) {
        try {
            Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $path
        }
        catch {
            throw "Could not download $url. $($_.Exception.Message)"
        }
    }

    # Nothing is written under the phpv folder until the zip is downloaded and
    # checked, and the work folder is always removed.
    $work = Join-Path ([IO.Path]::GetTempPath()) ('phpv-install-' + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $work | Out-Null

    try {
        $sums = Join-Path $work 'checksums.txt'
        Save-Download "$releases/latest/download/checksums.txt" $sums

        # A line of checksums.txt reads <sha256>  <name>, where a * may come
        # before the name. The version of the release is in the name.
        $number = '(?:0|[1-9][0-9]*)'
        $pattern = "^(?<sum>[0-9a-fA-F]{64})\s+\*?(?<name>phpv_(?<version>$number\.$number\.$number)_windows_$arch\.zip)$"
        $line = Get-Content -LiteralPath $sums | Where-Object { $_ -match $pattern } | Select-Object -First 1
        if (-not $line -or $line -notmatch $pattern) {
            throw "The latest release of phpv has no zip for $arch."
        }

        $sum = $Matches['sum']
        $name = $Matches['name']
        $tag = 'v' + $Matches['version']

        Write-Host "Downloading phpv $tag for $arch."
        $zip = Join-Path $work $name
        Save-Download "$releases/download/$tag/$name" $zip

        $actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $zip).Hash
        if ($actual -ne $sum) {
            throw "$name does not match its SHA-256 checksum. Run the script again, and if it fails again, check that no proxy changes the downloads."
        }

        $unzipped = Join-Path $work 'unzipped'
        Expand-Archive -LiteralPath $zip -DestinationPath $unzipped
        $source = Join-Path $unzipped 'phpv.exe'
        if (-not (Test-Path -LiteralPath $source -PathType Leaf)) {
            throw "$name holds no phpv.exe."
        }

        $bin = Join-Path $phpvHome 'bin'
        New-Item -ItemType Directory -Force -Path $bin | Out-Null
        $target = Join-Path $bin 'phpv.exe'

        # The new file is written beside the old one under a name of its own,
        # so the old phpv.exe is replaced in one step.
        $fresh = Join-Path $bin ('.tmp-phpv.exe-' + [Guid]::NewGuid().ToString('N'))
        Copy-Item -LiteralPath $source -Destination $fresh

        try {
            try {
                Move-Item -LiteralPath $fresh -Destination $target -Force
            }
            catch {
                if (-not (Test-Path -LiteralPath $target)) {
                    throw
                }

                # Windows does not let a phpv.exe that runs be overwritten, but
                # lets it be renamed. The next phpv command deletes the old file.
                Move-Item -LiteralPath $target -Destination "$target.old" -Force
                Move-Item -LiteralPath $fresh -Destination $target
            }
        }
        finally {
            Remove-Item -LiteralPath $fresh -Force -ErrorAction SilentlyContinue
        }

        Write-Host "Installed phpv $tag in $bin."

        & $target setup
        if ($LASTEXITCODE -ne 0) {
            throw "phpv setup failed with exit code $LASTEXITCODE."
        }
    }
    finally {
        Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
    }
}
