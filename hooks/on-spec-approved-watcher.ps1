#!/usr/bin/env pwsh
# Watcher dedicado para specs/approved/
# Detecta novas specs aprovadas e dispara on-spec-approved.ps1
# Windows

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"

$WATCH_DIR = "$SPECS_DIR\approved"
$HOOK_SCRIPT = "$AGENTFACTORY_ROOT\hooks\on-spec-approved.ps1"
$STATE_FILE = "$AGENTFACTORY_ROOT\engine\state.json"

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [watcher:approved] $args" }

Log "Iniciando watcher specs/approved/ em $WATCH_DIR"

# Processa specs já aprovadas que ainda não foram iniciadas
$specs = Get-ChildItem $WATCH_DIR -Filter "*.yaml" -File
foreach ($spec in $specs) {
    Log "Spec já aprovada detectada: $($spec.Name)"
    & $HOOK_SCRIPT $spec.FullName
}

# Monitora novas specs aprovadas
$watcher = New-Object System.IO.FileSystemWatcher
$watcher.Path = $WATCH_DIR
$watcher.IncludeSubdirectories = $false
$watcher.EnableRaisingEvents = $true
$watcher.Filter = "*.yaml"

$action = {
    $specFile = $Event.SourceEventArgs.FullPath
    if (Test-Path $specFile) {
        Log "Nova spec aprovada: $specFile"
        & $AGENTFACTORY_ROOT\hooks\on-spec-approved.ps1 $specFile
    }
}

Register-ObjectEvent -InputObject $watcher -EventName Created -Action $action | Out-Null

Log "Watcher ativo. Pressione Ctrl+C para parar."
try {
    while ($true) { Start-Sleep -Seconds 10 }
} finally {
    Unregister-Event -SourceIdentifier "FileCreated" -ErrorAction SilentlyContinue
    $watcher.Dispose()
}