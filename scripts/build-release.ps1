[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidatePattern('^\d+\.\d+\.\d+$')]
    [string]$Version
)

$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $PSScriptRoot
$dist = Join-Path $root 'dist'

New-Item -ItemType Directory -Force -Path $dist | Out-Null

Push-Location $root
try {
    $ldflags = '-s -w -H=windowsgui'
    & go build -trimpath "-ldflags=$ldflags" -o (Join-Path $dist 'igcapt.exe') .
    if ($LASTEXITCODE -ne 0) {
        throw 'go build failed'
    }

    $candidates = @(
        (Join-Path ([Environment]::GetFolderPath('ProgramFilesX86')) 'Inno Setup 6\ISCC.exe'),
        (Join-Path ([Environment]::GetFolderPath('ProgramFiles')) 'Inno Setup 6\ISCC.exe'),
        (Join-Path $env:LOCALAPPDATA 'Programs\Inno Setup 6\ISCC.exe')
    )
    $iscc = $candidates | Where-Object { $_ -and (Test-Path $_) } | Select-Object -First 1
    if (-not $iscc) {
        throw 'ISCC.exe not found. Install Inno Setup 6.'
    }

    & $iscc "/DMyAppVersion=$Version" (Join-Path $root 'installer\igcapt.iss')
    if ($LASTEXITCODE -ne 0) {
        throw 'Inno Setup compilation failed'
    }

    $setup = Join-Path $dist "igcapt-setup-$Version.exe"
    if (-not (Test-Path $setup)) {
        throw "Installer not found: $setup"
    }

    Write-Host 'Built:'
    Write-Host "  $(Join-Path $dist 'igcapt.exe')"
    Write-Host "  $setup"
}
finally {
    Pop-Location
}
