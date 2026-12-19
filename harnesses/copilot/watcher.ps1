#!/usr/bin/env pwsh
# Copilot File Watcher - Windows (FileSystemWatcher)
# Com state-lock para prevenir race condition

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"
. "$AGENTFACTORY_ROOT/engine/load-skills.ps1"

$WATCH_DIR = $SPECS_DIR
$HARNESS_NAME = "copilot"
$STATE_FILE = "$AGENTFACTORY_ROOT\engine\state.json"
$LOCK_SCRIPT = "$AGENTFACTORY_ROOT\engine\state-lock.ps1"

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [$HARNESS_NAME] $args" }

function Is-MyTurn($triggerFile) {
    $specFile = Find-SpecForTrigger $triggerFile
    if (-not $specFile) { return $false }

    $currentStage = Get-CurrentStage $specFile
    $stageHarness = (Get-Content $specFile -Raw | yq -r ".stages[] | select(.name == \"$currentStage\") | .harness")
    return $stageHarness -eq "copilot"
}

function Execute-Stage($triggerFile) {
    $specFile = Find-SpecForTrigger $triggerFile
    $stageName = Get-CurrentStage $specFile
    $skillKey = Get-SkillsForStage $specFile $stageName
    $skillCmd = Get-SkillCmd $skillKey
    $triggerFilePattern = (Get-Content $specFile -Raw | yq -r ".stages[] | select(.name == \"$stageName\") | .trigger_file")
    $pauseNext = (Get-Content $specFile -Raw | yq -r ".stages[] | select(.name == \"$stageName\") | .pause_before_next // 'false'")

    Log "Executando stage: $stageName"
    & "$AGENTFACTORY_ROOT\harnesses\copilot\invoke.ps1" `
        -Spec $specFile `
        -Stage $stageName `
        -Skill $skillCmd `
        -TriggerFile $triggerFilePattern `
        -PauseBeforeNext $pauseNext
}

Log "Iniciando watcher Copilot em $WATCH_DIR"

$watcher = New-Object System.IO.FileSystemWatcher
$watcher.Path = $WATCH_DIR
$watcher.IncludeSubdirectories = $true
$watcher.EnableRaisingEvents = $true
$watcher.NotifyFilter = [IO.NotifyFilters]'FileName, LastWrite'

$action = {
    $triggerFile = $Event.SourceEventArgs.FullPath
    if (Test-Path $triggerFile -and ($triggerFile -like "*.done" -or $triggerFile -like "*trigger_*")) {
        & $LOCK_SCRIPT -ScriptBlock {
            if (Is-MyTurn $triggerFile) {
                Log "Trigger detectado: $triggerFile"
                Execute-Stage $triggerFile
            }
        }
    }
}

Register-ObjectEvent -InputObject $watcher -EventName Created -Action $action | Out-Null
Register-ObjectEvent -InputObject $watcher -EventName Changed -Action $action | Out-Null

Log "Watcher ativo. Pressione Ctrl+C para parar."
try {
    while ($true) { Start-Sleep -Seconds 10 }
} finally {
    Unregister-Event -SourceIdentifier "FileCreated" -ErrorAction SilentlyContinue
    Unregister-Event -SourceIdentifier "FileChanged" -ErrorAction SilentlyContinue
    $watcher.Dispose()
}