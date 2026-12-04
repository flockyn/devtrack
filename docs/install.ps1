# DevTrack installer for Windows (PowerShell 5.1 or later).
#
#   iwr https://flockyn.github.io/devtrack/install.ps1 | iex
#
# Options (environment variables):
#   DEVTRACK_VERSION       version to install, such as v0.1.0 (default: latest)
#   DEVTRACK_INSTALL_DIR   where to put devtrack.exe (default: $HOME\.devtrack\bin)
#   DEVTRACK_REPO          GitHub repository to download from (default: flockyn/devtrack)
#   DEVTRACK_DOWNLOAD_URL  base URL of the releases (default: https://github.com/$DEVTRACK_REPO/releases)

# Everything runs inside Install-DevTrack, so a download cut off halfway runs nothing.
function Install-DevTrack {
    [Diagnostics.CodeAnalysis.SuppressMessageAttribute('PSAvoidUsingWriteHost', '', Justification = 'Installer output for the user')]
    param()

    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

    $version = if ($env:DEVTRACK_VERSION) { 'v' + $env:DEVTRACK_VERSION.TrimStart('v') } else { 'latest' }
    $repo = if ($env:DEVTRACK_REPO) { $env:DEVTRACK_REPO } else { 'flockyn/devtrack' }
    $releases = if ($env:DEVTRACK_DOWNLOAD_URL) { $env:DEVTRACK_DOWNLOAD_URL } else { "https://github.com/$repo/releases" }
    $binDir = if ($env:DEVTRACK_INSTALL_DIR) { $env:DEVTRACK_INSTALL_DIR } else { Join-Path $HOME '.devtrack\bin' }

    $base = if ($version -eq 'latest') { "$releases/latest/download" } else { "$releases/download/$version" }
    # A 32-bit PowerShell on a 64-bit Windows sees the real CPU in PROCESSOR_ARCHITEW6432.
    $cpu = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
    $arch = switch ($cpu) {
        'AMD64' { 'amd64' }
        'ARM64' { 'arm64' }
        default { throw "devtrack: unsupported architecture: $cpu" }
    }
    $asset = "devtrack_windows_$arch.zip"

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('devtrack-' + [guid]::NewGuid())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Write-Host 'Installing DevTrack...' -ForegroundColor Cyan
        Write-Host "Fetching $asset ($version)..."
        Invoke-WebRequest -UseBasicParsing -Uri "$base/$asset" -OutFile (Join-Path $tmp $asset)
        Invoke-WebRequest -UseBasicParsing -Uri "$base/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')

        $line = Get-Content (Join-Path $tmp 'checksums.txt') | Where-Object { ($_ -split '\s+')[1] -eq $asset }
        if (-not $line) { throw "devtrack: $asset is not listed in checksums.txt" }
        $expected = ($line -split '\s+')[0].ToLower()
        $actual = (Get-FileHash -Algorithm SHA256 (Join-Path $tmp $asset)).Hash.ToLower()
        if ($expected -ne $actual) { throw "devtrack: checksum mismatch for $asset (expected $expected, got $actual)" }
        Write-Host 'Checksum verified'

        Expand-Archive -Force -Path (Join-Path $tmp $asset) -DestinationPath $tmp
        New-Item -ItemType Directory -Force -Path $binDir | Out-Null
        Copy-Item -Force (Join-Path $tmp 'devtrack.exe') (Join-Path $binDir 'devtrack.exe')
        Write-Host "Installed to $(Join-Path $binDir 'devtrack.exe')" -ForegroundColor Green
    }
    finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }

    # Adds the folder to the user PATH unless it is already on PATH.
    $userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
    $onPath = (@($userPath -split ';') + @($env:Path -split [IO.Path]::PathSeparator)) -contains $binDir
    if (-not $onPath) {
        $newPath = (@($userPath -split ';') + $binDir | Where-Object { $_ }) -join ';'
        [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
        $env:Path = "$env:Path;$binDir"
        Write-Host "Added $binDir to your PATH; restart your terminal to use it." -ForegroundColor Yellow
    }

    # DevTrack's hooks run in the sh that comes with Git for Windows.
    if (-not (Get-Command git -ErrorAction SilentlyContinue)) {
        Write-Warning 'Git for Windows not found; install it from https://git-scm.com before running devtrack install'
    }

    Write-Host ''
    Write-Host 'Next:'
    Write-Host '  devtrack init      # write the config (readable only by you) and open it'
    Write-Host '  devtrack install   # set up the Git hooks'
}

Install-DevTrack
