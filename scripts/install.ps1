# Installs the Bifrost CLI from GitHub Releases into ~\.bifrost\bin (Windows).
#   BIFROST_VERSION       tag to install; default: the latest release
#   BIFROST_DOWNLOAD_URL  releases base URL, for mirrors and tests
# The script block keeps these settings out of the caller's session under "irm | iex".
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # the progress bar slows Windows PowerShell downloads
    $tmp = $null
    $stage = $null

    function Get-ReleaseFile($url, $path) {
        try { Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $path }
        catch { throw "cannot download ${url}: $($_.Exception.Message)" }
    }

    try {
        [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

        $machine = if ($env:PROCESSOR_ARCHITEW6432) { $env:PROCESSOR_ARCHITEW6432 } else { $env:PROCESSOR_ARCHITECTURE }
        $arch = switch ($machine) {
            'AMD64' { 'amd64' }
            'ARM64' { 'arm64' }
            default { throw "unsupported architecture $machine" }
        }
        $asset = "bifrost_windows_$arch.exe"

        $releases = if ($env:BIFROST_DOWNLOAD_URL) { $env:BIFROST_DOWNLOAD_URL } else { 'https://github.com/agile-lab-dev/bifrost-cli/releases' }
        $url = if ($env:BIFROST_VERSION) { "$releases/download/$env:BIFROST_VERSION" } else { "$releases/latest/download" }

        $tmp = Join-Path ([IO.Path]::GetTempPath()) ([IO.Path]::GetRandomFileName())
        New-Item -ItemType Directory -Path $tmp | Out-Null
        Get-ReleaseFile "$url/$asset" "$tmp\$asset"
        Get-ReleaseFile "$url/checksums.txt" "$tmp\checksums.txt"

        $expected = Get-Content "$tmp\checksums.txt" |
            ForEach-Object { $hash, $name = -split $_; if ($name -eq $asset) { $hash } }
        if (-not $expected) { throw "no checksum for $asset" }
        if ((Get-FileHash -Algorithm SHA256 "$tmp\$asset").Hash -ne $expected) { throw "checksum mismatch for $asset" }

        $dir = Join-Path $env:USERPROFILE '.bifrost\bin'
        New-Item -ItemType Directory -Force -Path $dir | Out-Null
        $target = Join-Path $dir 'bifrost.exe'
        $stage = Join-Path $dir '.bifrost-stage.exe'
        Move-Item -Force "$tmp\$asset" $stage
        # A running bifrost.exe cannot be overwritten, but it can be renamed.
        Remove-Item (Join-Path $dir '.bifrost-old-*.exe') -Force -ErrorAction SilentlyContinue
        $old = Join-Path $dir ".bifrost-old-$([IO.Path]::GetRandomFileName()).exe"
        if (Test-Path $target) { Move-Item $target $old }
        try { Move-Item $stage $target }
        catch {
            if (Test-Path $old) { Move-Item $old $target }
            throw
        }
        Remove-Item $old -Force -ErrorAction SilentlyContinue # in use: the next install removes it

        Write-Host "Installed $dir\bifrost.exe"
        if (($env:Path -split ';') -notcontains $dir) {
            Write-Host 'Add it to your user PATH with this command, then open a new terminal:'
            # Keeps %VAR% entries unexpanded. Removing an unset variable tells Windows that the environment changed.
            $quoted = $dir.Replace("'", "''")
            Write-Host "  Set-ItemProperty HKCU:\Environment Path ('$quoted;' + (Get-Item HKCU:\Environment).GetValue('Path', '', 'DoNotExpandEnvironmentNames')) -Type ExpandString; [Environment]::SetEnvironmentVariable('BIFROST_REFRESH', `$null, 'User')"
        }
    }
    catch {
        # Run as a file, report on one line and set the exit code; "exit" under iex would close the shell.
        if (-not $PSCommandPath) { throw }
        [Console]::Error.WriteLine("bifrost install: $($_.Exception.Message)")
        exit 1
    }
    finally {
        if ($stage -and (Test-Path $stage)) { Remove-Item -Force $stage }
        if ($tmp -and (Test-Path $tmp)) { Remove-Item -Recurse -Force $tmp }
    }
}
