param(
    [string] $Version,
    [ValidateSet('kaset', 'kaset-gui')]
    [string] $Target = 'kaset',
    [switch] $Uninstall
)

$ErrorActionPreference = 'Stop'
$localAppData = [Environment]::GetFolderPath('LocalApplicationData')

if ($Target -eq 'kaset-gui') {
    $root = Join-Path $localAppData 'Kaset GUI'
    $siblingTools = Join-Path (Join-Path $localAppData 'Kaset Desktop') 'app\tools'
    $exeName = 'kaset-gui.exe'
    $displayName = 'Kaset GUI'
    $registry = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\KasetGUI'
    $shortcut = Join-Path ([Environment]::GetFolderPath('Programs')) 'Kaset GUI.lnk'
} else {
    $root = Join-Path $localAppData 'Kaset Desktop'
    $siblingTools = Join-Path (Join-Path $localAppData 'Kaset GUI') 'app\tools'
    $exeName = 'kaset.exe'
    $displayName = 'Kaset'
    $registry = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Uninstall\Kaset'
    $shortcut = Join-Path ([Environment]::GetFolderPath('Programs')) 'Kaset.lnk'
}
$app = Join-Path $root 'app'

# Uninstall removes ONLY this frontend's install directory, shortcut, and registry entry.
# It NEVER touches the shared data/config directories (%LOCALAPPDATA%\kaset, %APPDATA%\kaset)
# or the sibling frontend installation.
if ($Uninstall) {
    if (Test-Path -LiteralPath $app) {
        Remove-Item -LiteralPath $app -Recurse -Force
    }
    if (Test-Path -LiteralPath $shortcut) {
        Remove-Item -LiteralPath $shortcut -Force
    }
    if (Test-Path -LiteralPath $registry) {
        Remove-Item -LiteralPath $registry -Force
    }
    exit 0
}

[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$ProgressPreference = 'SilentlyContinue'
$tar = Join-Path $env:SystemRoot 'System32\tar.exe'
if (!(Test-Path -LiteralPath $tar -PathType Leaf)) {
    throw 'Windows tar.exe was not found.'
}

function Find-SystemTool([string] $Name) {
    $cmd = Get-Command $Name -ErrorAction SilentlyContinue
    if ($cmd -and $cmd.Source -and (Test-Path -LiteralPath $cmd.Source -PathType Leaf)) {
        return $cmd.Source
    }
    $candidates = @(
        (Join-Path $localAppData "Microsoft\WinGet\Links\$Name"),
        (Join-Path $env:ProgramFiles "MPV Player\$Name"),
        (Join-Path ${env:ProgramW6432} "MPV Player\$Name")
    )
    foreach ($candidate in $candidates) {
        if ($candidate -and (Test-Path -LiteralPath $candidate -PathType Leaf)) {
            return $candidate
        }
    }
    return $null
}

function Find-BundledTool([string] $Name) {
    foreach ($dir in @((Join-Path $app 'tools'), $siblingTools)) {
        if ($dir) {
            $candidate = Join-Path $dir $Name
            if (Test-Path -LiteralPath $candidate -PathType Leaf) {
                return $candidate
            }
        }
    }
    return $null
}

function Download-Asset([string] $Url, [string] $Name, [string] $Hash) {
    $path = Join-Path $PSScriptRoot $Name
    Write-Host "Downloading $Name"
    Invoke-WebRequest -UseBasicParsing -Uri $Url -OutFile $path -TimeoutSec 240
    if ((Get-FileHash -LiteralPath $path -Algorithm SHA256).Hash -ne $Hash) {
        throw "SHA-256 check failed for $Name"
    }
    return $path
}

function Get-SevenZip {
    $cmd = Get-Command '7z.exe' -ErrorAction SilentlyContinue
    if ($cmd) { return $cmd.Source }
    foreach ($candidate in @(
        (Join-Path $env:ProgramFiles '7-Zip\7z.exe'),
        (Join-Path ${env:ProgramFiles(x86)} '7-Zip\7z.exe')
    )) {
        if ($candidate -and (Test-Path -LiteralPath $candidate -PathType Leaf)) {
            return $candidate
        }
    }
    return Download-Asset 'https://github.com/ip7z/7zip/releases/download/26.06/7zr.exe' '7zr.exe' 'e80db2dad715a6c5adabe292d31ed54e11f4e9b99ca349827b50573b175891bc'
}

function Expand-Asset([string] $Archive, [string] $Name) {
    $folder = Join-Path $PSScriptRoot $Name
    New-Item -ItemType Directory -Path $folder | Out-Null
    if ($Archive.EndsWith('.7z', [System.StringComparison]::OrdinalIgnoreCase)) {
        $sevenZip = Get-SevenZip
        & $sevenZip x -y "-o$folder" $Archive | Out-Null
    } else {
        & $tar -xf $Archive -C $folder
    }
    if ($LASTEXITCODE -ne 0) { throw "Could not extract $Name" }
    return $folder
}

function Copy-Tool([string] $Folder, [string] $Name, [string] $Destination) {
    $files = @(Get-ChildItem -LiteralPath $Folder -Filter $Name -Recurse -File)
    if ($files.Count -ne 1) { throw "Expected one $Name in $Folder" }
    Copy-Item -LiteralPath $files[0].FullName -Destination $Destination
}

$stage = Join-Path $root ('stage-' + [guid]::NewGuid())
$backup = Join-Path $root ('backup-' + [guid]::NewGuid())
$tools = Join-Path $stage 'tools'
New-Item -ItemType Directory -Path $tools -Force | Out-Null

try {
    # 1. mpv (+ vulkan loader when bundling mpv locally)
    $existingMpv = Find-BundledTool 'mpv.exe'
    $existingVulkan = Find-BundledTool 'vulkan-1.dll'
    if ($existingMpv) {
        Copy-Item -LiteralPath $existingMpv -Destination $tools
        if ($existingVulkan) { Copy-Item -LiteralPath $existingVulkan -Destination $tools }
    } elseif (!(Find-SystemTool 'mpv.exe')) {
        $mpv = Download-Asset 'https://github.com/shinchiro/mpv-winbuild-cmake/releases/download/20261111/mpv-x86_64-20261111-git-bcde6b93cc.7z' 'mpv.7z' 'f259b5fd4b5c395617c948a4fadcdf55bba1c5282fb7c13e88626b3f71072baf'
        Copy-Tool (Expand-Asset $mpv 'mpv') 'mpv.exe' $tools
        $systemVulkan = Join-Path $env:SystemRoot 'System32\vulkan-1.dll'
        if (!(Test-Path -LiteralPath $systemVulkan -PathType Leaf)) {
            $vulkan = Download-Asset 'https://vulkan.lunarg.com/sdk/download/1.4.363.0/windows/VulkanRT-X64-1.4.363.0-Components.zip' 'vulkan.zip' 'a25a927aa8b9f0371048f1861cf88ac3b9bc9b1fb332c42d897c8ab32695769a'
            $runtime = Expand-Asset $vulkan 'vulkan'
            $loader = @(Get-ChildItem -LiteralPath $runtime -Filter 'vulkan-1.dll' -Recurse -File |
                Where-Object { $_.FullName -notmatch '\\(32|x86|Win32|SysWOW64)(\\|$)' })
            if ($loader.Count -ne 1) { throw 'Could not identify the x64 Vulkan loader.' }
            Copy-Item -LiteralPath $loader[0].FullName -Destination $tools
        }
    }

    # 2. ffmpeg + ffprobe
    $existingFfmpeg = Find-BundledTool 'ffmpeg.exe'
    $existingFfprobe = Find-BundledTool 'ffprobe.exe'
    if ($existingFfmpeg -and $existingFfprobe) {
        Copy-Item -LiteralPath $existingFfmpeg -Destination $tools
        Copy-Item -LiteralPath $existingFfprobe -Destination $tools
    } elseif (!(Find-SystemTool 'ffmpeg.exe') -or !(Find-SystemTool 'ffprobe.exe')) {
        $ffmpeg = Download-Asset 'https://github.com/GyanD/codexffmpeg/releases/download/9.1/ffmpeg-9.1-essentials_build.zip' 'ffmpeg.zip' 'b9bbbb3acece000cbeec994f856649354e52c773807841e78908374b24d658fd'
        $ffmpegFiles = Expand-Asset $ffmpeg 'ffmpeg'
        Copy-Tool $ffmpegFiles 'ffmpeg.exe' $tools
        Copy-Tool $ffmpegFiles 'ffprobe.exe' $tools
    }

    # 3. yt-dlp (+ deno JS runtime helper when bundling yt-dlp)
    $existingYtdlp = Find-BundledTool 'yt-dlp.exe'
    $existingDeno = Find-BundledTool 'deno.exe'
    if ($existingYtdlp) {
        Copy-Item -LiteralPath $existingYtdlp -Destination $tools
        if ($existingDeno) { Copy-Item -LiteralPath $existingDeno -Destination $tools }
    } elseif (!(Find-SystemTool 'yt-dlp.exe')) {
        $ytdlp = Download-Asset 'https://github.com/yt-dlp/yt-dlp/releases/download/2026.10.26/yt-dlp.exe' 'yt-dlp.exe' 'f5389d3698ecde4ef06f4e6b1ce0294fe9ac1396228c8990b8d3416d6d177a7d'
        Copy-Item -LiteralPath $ytdlp -Destination $tools
        if (!(Find-SystemTool 'deno.exe')) {
            $deno = Download-Asset 'https://github.com/denoland/deno/releases/download/v2.9.8/deno-x86_64-pc-windows-msvc.zip' 'deno.zip' 'cba84b26e0df5ae7f74fc66b86a95b866872a86292ebd84fa1e959927edd93bf'
            Copy-Tool (Expand-Asset $deno 'deno') 'deno.exe' $tools
        }
    }

    Copy-Item -LiteralPath (Join-Path $PSScriptRoot $exeName) -Destination $stage
    Copy-Item -LiteralPath $PSCommandPath -Destination (Join-Path $stage 'uninstall.ps1')

    if (Test-Path -LiteralPath $app) { Move-Item -LiteralPath $app -Destination $backup }
    try {
        Move-Item -LiteralPath $stage -Destination $app
    } catch {
        if (Test-Path -LiteralPath $backup) { Move-Item -LiteralPath $backup -Destination $app }
        throw
    }

    $shell = New-Object -ComObject WScript.Shell
    $link = $shell.CreateShortcut($shortcut)
    $link.TargetPath = Join-Path $app $exeName
    $link.WorkingDirectory = $app
    $link.Save()
    $powershell = Join-Path $env:SystemRoot 'System32\WindowsPowerShell\v1.0\powershell.exe'
    $uninstallScript = Join-Path $app 'uninstall.ps1'
    New-Item -Path $registry -Force | Out-Null
    Set-ItemProperty -Path $registry -Name DisplayName -Value $displayName
    Set-ItemProperty -Path $registry -Name DisplayVersion -Value $Version
    Set-ItemProperty -Path $registry -Name InstallLocation -Value $app
    Set-ItemProperty -Path $registry -Name UninstallString -Value ('"{0}" -NoProfile -ExecutionPolicy Bypass -File "{1}" -Target {2} -Uninstall' -f $powershell, $uninstallScript, $Target)
    New-ItemProperty -Path $registry -Name NoModify -Value 1 -PropertyType DWord -Force | Out-Null
    New-ItemProperty -Path $registry -Name NoRepair -Value 1 -PropertyType DWord -Force | Out-Null

    if (Test-Path -LiteralPath $backup) { Remove-Item -LiteralPath $backup -Recurse -Force }
} finally {
    if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Recurse -Force }
}
