# Instalador por usuario do Folio para Windows (sem exigir admin)
$ErrorActionPreference = "Stop"

$InstallDir = Join-Path $env:LOCALAPPDATA "Programs\Folio"
$SourceExe  = Join-Path $PSScriptRoot "Folio.exe"
$TargetExe  = Join-Path $InstallDir "Folio.exe"

if (-not (Test-Path $SourceExe)) {
    Write-Host "Coloque o Folio.exe na mesma pasta deste script antes de executar." -ForegroundColor Red
    exit 1
}

New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
Copy-Item -Force $SourceExe $TargetExe

# Criar atalhos no Menu Iniciar e na Area de Trabalho
$WshShell = New-Object -ComObject WScript.Shell
$StartMenu = Join-Path $env:APPDATA "Microsoft\Windows\Start Menu\Programs\Folio.lnk"
$Desktop   = Join-Path ([Environment]::GetFolderPath("Desktop")) "Folio.lnk"

foreach ($lnkPath in @($StartMenu, $Desktop)) {
    $shortcut = $WshShell.CreateShortcut($lnkPath)
    $shortcut.TargetPath = $TargetExe
    $shortcut.WorkingDirectory = $InstallDir
    $shortcut.Description = "Folio — Biblioteca 3D offline de PDF, EPUB e texto"
    $shortcut.Save()
}

# Registrar associacoes de arquivo (.pdf, .epub, .txt, .md) em HKCU
Start-Process -FilePath $TargetExe -ArgumentList "--register-files" -Wait

Write-Host "Folio instalado em $InstallDir" -ForegroundColor Green
Write-Host "Atalhos criados e associacoes registradas (.pdf, .epub, .txt, .md)." -ForegroundColor Green
