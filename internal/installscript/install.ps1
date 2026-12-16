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
# tests and mirrors. PHPV_INSTALL_RETRY_MS replaces the 150 milliseconds that
# the script waits between two tries of a move that Windows refuses, for tests.

& {
    # Everything below runs in a scope of its own, so these two settings and
    # every variable go away with it and the shell of the caller keeps its own.
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'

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

    # The milliseconds to wait between two tries of a move: 150, or the whole
    # number of PHPV_INSTALL_RETRY_MS. Digits only and within an Int32, which
    # is what Start-Sleep takes, so a sign, a fraction or a value too big stops
    # the script now, before it downloads anything.
    $retryMs = 150
    if ($env:PHPV_INSTALL_RETRY_MS) {
        $digits = [Globalization.NumberStyles]::None
        $invariant = [Globalization.CultureInfo]::InvariantCulture
        if (-not [int]::TryParse($env:PHPV_INSTALL_RETRY_MS, $digits, $invariant, [ref]$retryMs)) {
            throw "PHPV_INSTALL_RETRY_MS is '$($env:PHPV_INSTALL_RETRY_MS)', and it must be a whole number of milliseconds from 0 to $([int]::MaxValue)."
        }
    }

    # Windows holds a file for a moment while a virus scanner reads it, and
    # refuses to move it meanwhile. A move that fails is tried ten times, with
    # the wait above between two tries, before it counts as failed, and then
    # it throws its error. It never overwrites: Move-Item -Force deletes the
    # file it replaces before it moves, so a move that fails after that leaves
    # nothing, and no move of this script takes it.
    function Move-Retried($from, $to) {
        for ($try = 1; ; $try++) {
            try {
                Move-Item -LiteralPath $from -Destination $to -ErrorAction Stop
                return
            }
            catch {
                if ($try -ge 10) {
                    throw
                }
                Start-Sleep -Milliseconds $retryMs
            }
        }
    }

    # New-PrivateFolder creates the phpv folder when it is missing, and each
    # missing folder above it, with an access list of its own: full control
    # for this user, SYSTEM and Administrators, and nothing its parent passes
    # down. A folder at the root of a drive would otherwise let every other
    # user change what phpv runs, or rename the folder above and put one of
    # their own in its place. The access list is set as the folder is
    # created, and a folder that exists keeps its own.
    function New-PrivateFolder($path) {
        if (Test-Path -LiteralPath $path) {
            return
        }

        $parent = Split-Path -Parent $path
        if ($parent -and -not (Test-Path -LiteralPath $parent)) {
            New-PrivateFolder $parent
        }

        $security = New-Object System.Security.AccessControl.DirectorySecurity
        $security.SetAccessRuleProtection($true, $false)
        $inherit = [System.Security.AccessControl.InheritanceFlags]'ContainerInherit, ObjectInherit'
        $owners = @(
            [Security.Principal.WindowsIdentity]::GetCurrent().User,
            (New-Object Security.Principal.SecurityIdentifier 'S-1-5-18'),
            (New-Object Security.Principal.SecurityIdentifier 'S-1-5-32-544')
        )
        foreach ($sid in $owners) {
            $rule = New-Object System.Security.AccessControl.FileSystemAccessRule($sid, 'FullControl', $inherit, 'None', 'Allow')
            $security.AddAccessRule($rule)
        }

        if ($PSVersionTable.PSEdition -eq 'Core') {
            [System.IO.FileSystemAclExtensions]::Create([System.IO.DirectoryInfo]::new($path), $security) | Out-Null
        }
        else {
            [System.IO.Directory]::CreateDirectory($path, $security) | Out-Null
        }
    }

    # One request, with no redirect followed: a redirect comes back as the
    # answer, with its Location header, and the caller decides whether to ask
    # that address. Windows PowerShell 5.1 reports the redirect as a
    # non-terminating error, which is silenced here. PowerShell 7 needs two
    # more parameters: it reports any status but 2xx as an error unless told
    # not to, and from 7.4 it stops at a redirect from https to http without
    # saying where to, unless told to pass it on.
    function Get-Answer($url, $path) {
        $options = @{
            UseBasicParsing    = $true
            Uri                = $url
            OutFile            = $path
            PassThru           = $true
            MaximumRedirection = 0
            ErrorAction        = 'SilentlyContinue'
        }

        if ($PSVersionTable.PSEdition -eq 'Core') {
            $options.SkipHttpErrorCheck = $true

            $version = $PSVersionTable.PSVersion
            if ($version.Major -gt 7 -or ($version.Major -eq 7 -and $version.Minor -ge 4)) {
                $options.AllowInsecureRedirect = $true
            }
        }

        Invoke-WebRequest @options
    }

    # Both shells follow a redirect wherever it leads, and Windows PowerShell
    # 5.1 follows one from https to http, so the redirects are followed here:
    # each one is read and checked before its address is asked. A download
    # that starts on https stays on https. The shells follow 50 redirects, and
    # so does this.
    function Save-Download($url, $path) {
        $secure = $url -match '^https:'
        $current = $url

        try {
            for ($redirects = 0; ; $redirects++) {
                $answer = Get-Answer $current $path
                $code = [int]$answer.StatusCode
                $location = @($answer.Headers['Location'])[0]

                if ($code -ge 200 -and $code -lt 300) {
                    return
                }

                if ($code -lt 300 -or $code -ge 400 -or -not $location) {
                    throw "$current answered $code $($answer.StatusDescription)."
                }

                if ($redirects -ge 50) {
                    throw "More than 50 redirects."
                }

                $next = [Uri]::new([Uri]$current, $location).AbsoluteUri
                if ($secure -and $next -notmatch '^https:') {
                    throw "$current redirects to $next, which is not https: a download that starts on https stays on it."
                }

                $current = $next
            }
        }
        catch {
            throw "Could not download $url. $($_.Exception.Message)"
        }
    }

    # Nothing is written under the phpv folder until the zip is downloaded and
    # checked, and the work folder is always removed.
    $work = Join-Path ([IO.Path]::GetTempPath()) ('phpv-install-' + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $work | Out-Null

    # Windows PowerShell 5.1 may not ask for TLS 1.2, which GitHub needs, so it
    # is added to the protocols the shell allows, and the setting of the
    # caller comes back at the end. A shell on SystemDefault lets the system
    # choose, TLS 1.2 and later included: it stays as it is, since adding to it
    # would pin the shell to TLS 1.2 alone.
    $protocols = [Net.ServicePointManager]::SecurityProtocol

    try {
        if ($protocols -ne [Net.SecurityProtocolType]::SystemDefault) {
            [Net.ServicePointManager]::SecurityProtocol = $protocols -bor [Net.SecurityProtocolType]::Tls12
        }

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

        New-PrivateFolder $phpvHome
        $bin = Join-Path $phpvHome 'bin'
        New-Item -ItemType Directory -Force -Path $bin | Out-Null
        $target = Join-Path $bin 'phpv.exe'

        # The new file is written beside the old one under a name of its own,
        # so the old phpv.exe is replaced in one step.
        $fresh = Join-Path $bin ('.tmp-phpv.exe-' + [Guid]::NewGuid().ToString('N'))
        $old = "$target.old"
        $halfway = $false

        try {
            Copy-Item -LiteralPath $source -Destination $fresh

            if (-not (Test-Path -LiteralPath $target)) {
                Move-Retried $fresh $target
            }
            else {
                # The old phpv.exe is never deleted or overwritten while the
                # new file is not in place. Windows does not let a phpv.exe
                # that runs be overwritten, but lets it be renamed, so it is
                # renamed to phpv.exe.old, which the next phpv command
                # deletes. It comes back if the new file cannot take its
                # place. A phpv.exe.old that an earlier update left is no
                # more than a leftover; one that runs stays, and stops this
                # before anything moves.
                Remove-Item -LiteralPath $old -Force -ErrorAction SilentlyContinue
                if (Test-Path -LiteralPath $old) {
                    throw "$old is held by a phpv that still runs, left by an earlier update. Close that phpv, then run this script again."
                }

                $halfway = $true
                Move-Retried $target $old

                try {
                    Move-Retried $fresh $target
                }
                catch {
                    $failure = $_

                    try {
                        Move-Retried $old $target
                    }
                    catch {
                        $halfway = $false
                        throw "phpv.exe could not be replaced, and the old one could not be put back: it is at $old. Rename it to phpv.exe. $($failure.Exception.Message)"
                    }

                    throw $failure
                }

                # An old phpv.exe that no program runs goes now; one that
                # runs stays for the next phpv command.
                Remove-Item -LiteralPath $old -Force -ErrorAction SilentlyContinue
            }
        }
        finally {
            # Ctrl-C runs this block and no catch: the old phpv.exe comes back
            # here when it stopped the script between the two moves.
            if ($halfway -and -not (Test-Path -LiteralPath $target)) {
                Move-Item -LiteralPath $old -Destination $target -ErrorAction SilentlyContinue
            }
            Remove-Item -LiteralPath $fresh -Force -ErrorAction SilentlyContinue
        }

        Write-Host "Installed phpv $tag in $bin."

        & $target setup
        if ($LASTEXITCODE -ne 0) {
            throw "phpv setup failed with exit code $LASTEXITCODE."
        }
    }
    finally {
        [Net.ServicePointManager]::SecurityProtocol = $protocols
        Remove-Item -LiteralPath $work -Recurse -Force -ErrorAction SilentlyContinue
    }
}
