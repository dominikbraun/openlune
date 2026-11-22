# Installs or updates OpenLune for the current user on Windows:
#
#   irm https://openlune.io/install.ps1 | iex
#
# It replaces only openlune.exe in %LocalAppData%\Programs\OpenLune. Set
# $env:OPENLUNE_VERSION to a release tag, such as v0.1.0, to install that release
# instead of the latest.

# Invoke-Expression runs this script in the caller's session, so all settings
# stay inside the function and failures throw instead of closing the window.
function Install-OpenLune {
    $ErrorActionPreference = 'Stop'
    # The progress bar slows Windows PowerShell downloads considerably.
    $ProgressPreference = 'SilentlyContinue'
    $releases = 'https://github.com/dominikbraun/openlune/releases'

    if ([Environment]::OSVersion.Platform -ne 'Win32NT') {
        throw "openlune install: install.ps1 installs OpenLune on Windows, not on $([Environment]::OSVersion.Platform); use https://openlune.io/install.sh instead"
    }

    $architecture = $env:PROCESSOR_ARCHITEW6432
    if (-not $architecture) {
        $architecture = $env:PROCESSOR_ARCHITECTURE
    }

    if ($architecture -ne 'AMD64') {
        throw "openlune install: OpenLune has no release for Windows $architecture; see $releases for the supported platforms"
    }

    # Windows PowerShell can default to protocols GitHub no longer accepts.
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $version = $env:OPENLUNE_VERSION
    if (-not $version) {
        $latest = 'https://api.github.com/repos/dominikbraun/openlune/releases/latest'
        try {
            $version = (Invoke-RestMethod -Uri $latest -UseBasicParsing).tag_name
        } catch {
            throw "openlune install: find the latest release at ${latest}: $($_.Exception.Message)"
        }
    }

    $archive = "openlune_${version}_windows_amd64.zip"
    $base = "$releases/download/$version"
    $work = Join-Path ([IO.Path]::GetTempPath()) "openlune-$([guid]::NewGuid())"
    New-Item -ItemType Directory -Path $work | Out-Null

    try {
        Write-Output "Downloading OpenLune $version for windows_amd64"
        try {
            Invoke-WebRequest -Uri "$base/$archive" -OutFile "$work\$archive" -UseBasicParsing
        } catch {
            throw "openlune install: download $base/$archive; see $releases for available releases: $($_.Exception.Message)"
        }

        try {
            Invoke-WebRequest -Uri "$base/checksums.txt" -OutFile "$work\checksums.txt" -UseBasicParsing
        } catch {
            throw "openlune install: download $base/checksums.txt: $($_.Exception.Message)"
        }

        $expected = $null
        foreach ($line in Get-Content "$work\checksums.txt") {
            $hash, $name = $line -split '\s+', 2
            if ($name -eq $archive) {
                $expected = $hash
            }
        }

        if (-not $expected) {
            throw "openlune install: $base/checksums.txt has no entry for $archive"
        }

        $actual = (Get-FileHash -Algorithm SHA256 -Path "$work\$archive").Hash
        if ($actual -ne $expected) {
            throw "openlune install: checksum mismatch for ${archive}: expected $expected, got $actual"
        }

        Expand-Archive -Path "$work\$archive" -DestinationPath "$work\extract"

        # Windows cannot overwrite an executable that is running, for example as
        # an MCP server started by an AI client, but it can rename it. Stage the
        # new binary first so a failed copy leaves the existing one in place.
        $directory = Join-Path $env:LOCALAPPDATA 'Programs\OpenLune'
        $target = Join-Path $directory 'openlune.exe'
        New-Item -ItemType Directory -Force -Path $directory | Out-Null
        Copy-Item -Force -Path "$work\extract\openlune.exe" -Destination "$target.new"
        Remove-Item -Force -Path "$target.old" -ErrorAction SilentlyContinue

        if (Test-Path $target) {
            try {
                Move-Item -Force -Path $target -Destination "$target.old"
            } catch {
                throw "openlune install: replace ${target}; close running OpenLune processes and try again: $($_.Exception.Message)"
            }
        }

        Move-Item -Path "$target.new" -Destination $target
    } finally {
        Remove-Item -Recurse -Force -Path $work -ErrorAction SilentlyContinue
    }

    $installed = & $target version
    if ($LASTEXITCODE -ne 0) {
        throw "openlune install: run $target version"
    }

    Write-Output "Installed OpenLune $installed to $target"

    $onPath = $env:Path -split ';' | Where-Object { $_.TrimEnd('\') -eq $directory }
    if ($onPath) {
        $found = (Get-Command openlune -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1).Source
        if ($found -and $found -ne $target) {
            Write-Output "Note: $found comes first on your PATH; remove it to use $target."
        }
    } else {
        Write-Output "Add $directory to your user PATH, then open a new terminal:"
        Write-Output "  [Environment]::SetEnvironmentVariable('Path', [Environment]::GetEnvironmentVariable('Path', 'User') + ';$directory', 'User')"
    }
}

# Running only after the whole script has arrived protects against executing a
# truncated download.
Install-OpenLune
