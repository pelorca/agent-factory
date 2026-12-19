#!/usr/bin/env pwsh
# Hook: Executado quando spec é movida para approved/
# Windows

param([string]$SpecFile)

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"
. "$AGENTFACTORY_ROOT/engine/notify.ps1"

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [hook:spec-approved] $args" }

Log "Spec aprovada: $SpecFile"

# Valida spec se skill configurada
if ($env:SKILL_SPEC_VALIDATION -and $env:SKILL_SPEC_VALIDATION -ne "null") {
    Log "Executando validação de spec..."
    if (Test-Path "$AGENTFACTORY_ROOT/skills/$env:SKILL_SPEC_VALIDATION/main.ps1") {
        & "$AGENTFACTORY_ROOT/skills/$env:SKILL_SPEC_VALIDATION/main.ps1" $SpecFile
    }
}

# Notifica desktop
Notify "Spec Aprovada" (Split-Path $SpecFile -Leaf)

# Notifica watchers (cria trigger_file do primeiro stage)
$firstStage = (Get-Content $SpecFile -Raw | yq -r '.stages[0].name')
$triggerFile = (Get-Content $SpecFile -Raw | yq -r ".stages[] | select(.name == \"$firstStage\") | .trigger_file")
$triggerResolved = $ExecutionContext.InvokeCommand.ExpandString($triggerFile)

New-Item -ItemType Directory -Force -Path (Split-Path $triggerResolved) | Out-Null
New-Item -ItemType File -Force -Path $triggerResolved | Out-Null

Log "Trigger file criado para stage inicial: $triggerResolved"