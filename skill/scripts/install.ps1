#Requires -Version 5.1
param([string]$SkillDir)

$ErrorActionPreference = 'Stop'
$ProgressPreference = 'SilentlyContinue'

if ($env:OS -ne 'Windows_NT') {
    throw 'This installer requires Windows.'
}

if (!$SkillDir -or ![IO.Path]::IsPathRooted($SkillDir) -or
    ([IO.Path]::DirectorySeparatorChar -eq '\' -and $SkillDir -notmatch '^(?:[A-Za-z]:[\\/]|\\\\)')) {
    throw 'Usage: install.ps1 -SkillDir C:\absolute\path\to\gearbox'
}
$dir = Get-Item -LiteralPath $SkillDir
if (!$dir.PSIsContainer -or $dir.Name -cne 'gearbox' -or ($dir.Attributes -band [IO.FileAttributes]::ReparsePoint)) {
    throw 'Expected a permanent gearbox directory.'
}
$SkillDir = $dir.FullName
$tempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd('\', '/') + [IO.Path]::DirectorySeparatorChar
if (($SkillDir + [IO.Path]::DirectorySeparatorChar).StartsWith($tempRoot, [StringComparison]::OrdinalIgnoreCase)) {
    throw 'Move the Skill to its permanent directory before installing.'
}
$doc = Get-Item -LiteralPath (Join-Path $SkillDir 'SKILL.md')
if ($doc.Attributes -band [IO.FileAttributes]::ReparsePoint) { throw 'Invalid SKILL.md file.' }
$content = [IO.File]::ReadAllText($doc.FullName)
if ($content -notmatch '(?s)\A---\r?\n(.*?)\r?\n---(?:\r?\n|\z)') { throw 'Missing SKILL.md frontmatter.' }
$header = $Matches[1]
if ($header -cnotmatch '(?m)^name: gearbox\r?$' -or
    $header -cnotmatch '(?m)^metadata:\r?\n  version: "(v[0-9]+\.[0-9]+\.[0-9]+)"\r?$') {
    throw 'Expected a published Gearbox Skill with name and metadata.version.'
}
$tag = $Matches[1]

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
$configDir = Join-Path $HOME '.config\gearbox'
if ($SkillDir -eq $configDir) { throw 'Cannot install the Skill in the config directory.' }
$record = Join-Path $configDir 'install.json'
$tempRecord = Join-Path $configDir ([Guid]::NewGuid().ToString('N'))
$work = Join-Path $binDir ([Guid]::NewGuid().ToString('N'))
$null = [IO.Directory]::CreateDirectory($work)
try {
    $url = "https://github.com/tianyl1984/gearbox/releases/download/$tag/gearbox-windows-$arch.zip"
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

    $versionJson = & $candidate --version
    if ($LASTEXITCODE -ne 0 -or ($versionJson | ConvertFrom-Json).cli -cne $tag) {
        throw 'Gearbox verification failed.'
    }
    $null = [IO.Directory]::CreateDirectory($configDir)
    $json = @{skill_dir = $SkillDir} | ConvertTo-Json -Compress
    [IO.File]::WriteAllText($tempRecord, $json, [Text.UTF8Encoding]::new($false))
    $previous = Join-Path $work 'previous.exe'
    if ([IO.File]::Exists($target)) {
        [IO.File]::Replace($candidate, $target, $previous)
    } else {
        [IO.File]::Move($candidate, $target)
    }
    try {
        if ([IO.File]::Exists($record)) {
            [IO.File]::Replace($tempRecord, $record, [NullString]::Value)
        } else {
            [IO.File]::Move($tempRecord, $record)
        }
    } catch {
        if ([IO.File]::Exists($previous)) {
            [IO.File]::Replace($previous, $target, [NullString]::Value)
        } else {
            [IO.File]::Delete($target)
        }
        throw
    }
    Write-Output "Installed $target $tag with Skill $SkillDir"
} finally {
    [IO.File]::Delete($tempRecord)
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
