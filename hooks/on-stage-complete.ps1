#!/usr/bin/env pwsh
# Hook: Executado quando stage completa (trigger_file criado)
# Windows

param([string]$TriggerFile)

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [hook:stage-complete] $args" }

Log "Stage completo. Trigger: $TriggerFile"

$specFile = Get-ChildItem "$SPECS_DIR" -Filter "*.yaml" -Recurse |
    Where-Object { $_ | Select-String -Pattern $TriggerFile } |
    Select-Object -First 1 -ExpandProperty FullName

if (-not $specFile) {
    Log "AVISO: Spec não encontrada para trigger"
    exit 0
}

$currentStage = (Get-Content $specFile -Raw | yq -r ".stages[] | select(.trigger_file | test(\"$(Split-Path $TriggerFile -Leaf)\")) | .name")
$nextStage = (Get-Content $specFile -Raw | yq -r ".stages[] | select(.name == \"$currentStage\") | .next // \"null\"")

Log "Stage atual: $currentStage, Próximo: $nextStage"

if ($nextStage -eq "goldfish_review") {
    Log "Próximo stage é goldfish_review - preparando contexto"
}

if ($nextStage -eq "pr_creation") {
    Log "Próximo stage é pr_creation"
}