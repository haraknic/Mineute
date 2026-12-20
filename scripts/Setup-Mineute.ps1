# Run as your normal account. Vendor installers request elevation when needed.
[CmdletBinding()]
param([switch]$Gamepad, [switch]$Cable, [switch]$CheckOnly, [switch]$Interactive, [switch]$VerifyDownloads)
$ErrorActionPreference = 'Stop'
trap {
    if ($Interactive) {
        Write-Warning $_.Exception.Message
        Read-Host 'Setup stopped. Press Enter to close' | Out-Null
    }
    break
}
if (![Environment]::Is64BitOperatingSystem) { throw 'Mineute requires Windows x64.' }
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12

function Install-MineutePackage([string]$Id) {
    Write-Host "Missing $Id"
    if ($CheckOnly -or $VerifyDownloads) { return }
    if (!(Get-Command winget.exe -ErrorAction SilentlyContinue)) {
        throw "Install Microsoft App Installer (WinGet) and run setup again to install $Id."
    }
    & winget.exe install --id $Id --exact --source winget
    if ($LASTEXITCODE -ne 0) { throw "WinGet could not install $Id ($LASTEXITCODE)." }
}

function Install-MineuteDriver([string]$Url, [string]$Digest, [string]$Exe) {
    if ($CheckOnly) { return }
    $dir = Join-Path ([IO.Path]::GetTempPath()) ("Mineute-" + [Guid]::NewGuid().ToString('N'))
    New-Item -ItemType Directory -Path $dir | Out-Null
    $file = Join-Path $dir ([IO.Path]::GetFileName($Url))
    try {
        Invoke-WebRequest -UseBasicParsing -Uri $Url -OutFile $file
        if ((Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash -ne $Digest) {
            throw "Unexpected package hash for $Url"
        }
        if ($file.EndsWith('.zip')) { Expand-Archive -LiteralPath $file -DestinationPath $dir }
        $installer = Join-Path $dir $Exe
        if ((Get-AuthenticodeSignature -LiteralPath $installer).Status -ne 'Valid') {
            throw "Invalid publisher signature for $Exe"
        }
        Write-Host "Verified $Exe"
        if ($VerifyDownloads) { return }
        $process = Start-Process -FilePath $installer -WorkingDirectory $dir -Verb RunAs -Wait -PassThru
        if ($process.ExitCode -notin @(0, 3010, 1641)) { throw "$Exe exited with code $($process.ExitCode)." }
        Write-Host 'Follow the installer instructions and reboot if requested.'
    } finally {
        $tempRoot = [IO.Path]::GetFullPath([IO.Path]::GetTempPath()).TrimEnd('\')
        if ((Split-Path -Parent $dir) -eq $tempRoot -and (Split-Path -Leaf $dir) -match '^Mineute-[a-f0-9]{32}$') {
            Remove-Item -LiteralPath $dir -Recurse -Force
        }
    }
}

$client = 'Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
$web = Get-ItemProperty -Path "HKLM:\Software\WOW6432Node\$client","HKCU:\Software\$client" -Name pv -ErrorAction SilentlyContinue
if (!$web) { Install-MineutePackage 'Microsoft.EdgeWebView2Runtime' }
else { Write-Host 'WebView2 detected' }
$ffmpeg = Get-Command ffmpeg.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
if (!$ffmpeg) { Install-MineutePackage 'Gyan.FFmpeg' }
else {
    Write-Host "FFmpeg detected at $($ffmpeg.Source)"
    $version = & $ffmpeg.Source -version | Select-Object -First 1
    if ($version -match '^ffmpeg version n?([0-5])\.') {
        Write-Warning 'This FFmpeg is too old. Check PATH after setup to make sure the newer copy takes priority.'
        Install-MineutePackage 'Gyan.FFmpeg'
    } elseif ($version -match '^ffmpeg version n?([67]\.|8\.0)') {
        Write-Warning 'FFmpeg 8.1 or newer is recommended for Windows Graphics Capture and low-delay AMF.'
    }
}

$bus = Test-Path 'HKLM:\SYSTEM\CurrentControlSet\Services\ViGEmBus'
$audio = @(Get-CimInstance Win32_SoundDevice -ErrorAction SilentlyContinue | Where-Object Name -Match 'VB-Audio Virtual Cable').Count -gt 0
Write-Host "ViGEmBus detected = $bus. VB-CABLE detected = $audio."
if ($Interactive -and !$CheckOnly -and !$VerifyDownloads) {
    if (!$bus) { $Gamepad = (Read-Host 'Install the retired ViGEmBus driver for virtual gamepads? [y/N]') -eq 'y' }
    if (!$audio) { $Cable = (Read-Host 'Install VB-CABLE for optional audio routing? [y/N]') -eq 'y' }
}
if ($VerifyDownloads -or ($Gamepad -and !$bus)) {
    Write-Warning 'ViGEmBus is retired. Only install if you need a virtual gamepad.'
    Install-MineuteDriver 'https://github.com/nefarius/ViGEmBus/releases/download/v1.22.0/ViGEmBus_1.22.0_x64_x86_arm64.exe' '89220A7865076B342892F98865F3499FB7C4CFD673159E89D352C360FD014C6A' 'ViGEmBus_1.22.0_x64_x86_arm64.exe'
}
if ($VerifyDownloads -or ($Cable -and !$audio)) {
    Install-MineuteDriver 'https://download.vb-audio.com/Download_CABLE/VBCABLE_Driver_Pack46.zip' 'BC44E8974191A5A2427D6C979E2DAB08DBB09925F3F435DFA2F0BA3E45B6EB90' 'VBCABLE_Setup_x64.exe'
}
if ($Interactive) { Read-Host 'Restart Mineute after setup. Press Enter to close' | Out-Null }
