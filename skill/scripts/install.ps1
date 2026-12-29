#Requires -Version 5.1
$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

if ($env:OS -ne 'Windows_NT') {
    throw 'This installer requires Windows.'
}

# A 32-bit PowerShell process can run on a 64-bit Windows installation.
$cpu = $env:PROCESSOR_ARCHITEW6432
if (-not $cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
$arch = switch ($cpu) {
    'AMD64' { 'amd64' }
    'ARM64' { 'arm64' }
    default { throw "Unsupported Windows architecture: $cpu" }
}

$binDir = Join-Path $env:LOCALAPPDATA 'Programs\Gearbox'
$target = Join-Path $binDir 'gearbox.exe'
$work = Join-Path $binDir ([Guid]::NewGuid().ToString('N'))
$null = [IO.Directory]::CreateDirectory($work)
try {
    $url = "https://github.com/tianyl1984/gearbox/releases/latest/download/gearbox-windows-$arch.zip"
    $archive = Join-Path $work 'cli.zip'
    $candidate = Join-Path $work 'gearbox.exe'
    Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $archive -TimeoutSec 120

    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [IO.Compression.ZipFile]::OpenRead($archive)
    try {
        if ($zip.Entries.Count -ne 1 -or $zip.Entries[0].FullName -cne 'gearbox.exe') {
            throw 'Expected a ZIP containing only gearbox.exe.'
        }
        [IO.Compression.ZipFileExtensions]::ExtractToFile($zip.Entries[0], $candidate)
    } finally {
        $zip.Dispose()
    }

    $helpJson = & $candidate --help
    if ($LASTEXITCODE -ne 0 -or ($helpJson | ConvertFrom-Json).usage -notlike 'gearbox *') {
        throw 'Gearbox verification failed.'
    }
    if ([IO.File]::Exists($target)) {
        [IO.File]::Replace($candidate, $target, (Join-Path $work 'previous.exe'))
    } else {
        [IO.File]::Move($candidate, $target)
    }
    Write-Output "Installed $target"
} finally {
    Remove-Item -LiteralPath $work -Force -Recurse
}

$userPath = [Environment]::GetEnvironmentVariable('Path', 'User')
if (($userPath -split ';') -notcontains $binDir) {
    $newPath = $binDir
    if ($userPath) { $newPath += ";$userPath" }
    [Environment]::SetEnvironmentVariable('Path', $newPath, 'User')
}
if (($env:Path -split ';') -notcontains $binDir) {
    $env:Path = "$binDir;$env:Path"
}
