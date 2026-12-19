#!/usr/bin/env pwsh
# AgentFactory Runner - Windows
# Entry point agnóstico de harness

param(
    [Parameter(Mandatory=$true)]
    [string]$SpecFile,

    [string]$StageName = ""
)

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT ?? (Split-Path (Split-Path $PSScriptRoot))
$env:AGENTFACTORY_ROOT = $AGENTFACTORY_ROOT

if (-not (Test-Path $SpecFile)) {
    Write-Error "Spec file não encontrado: $SpecFile"
    exit 1
}

# Carrega config e skills
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"
. "$AGENTFACTORY_ROOT/engine/load-skills.ps1"

$specContent = Get-Content $SpecFile -Raw
$defaultModel = ($specContent | yq -r '.default_model // "kiro/sonnet-4"')
$entryPoint = ($specContent | yq -r '.entry_point // "kiro"')

if (-not $StageName) {
    $StageName = ($specContent | yq -r '.stages[0].name')
}

Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [runner] Iniciando spec: $(Split-Path $SpecFile -Leaf)" -ForegroundColor Cyan
Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [runner] Stage: $StageName" -ForegroundColor Cyan

# Atualiza estado
@{
    current_spec = $SpecFile
    current_stage = $StageName
    started_at = Get-Date -Format u
} | ConvertTo-Json | Set-Content "$AGENTFACTORY_ROOT/engine/state.json"

Execute-Pipeline $SpecFile $StageName

Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [runner] Pipeline concluído" -ForegroundColor Green

function Execute-Pipeline($specFile, $currentStage) {
    $specContent = Get-Content $specFile -Raw

    while ($currentStage -ne "null" -and $currentStage) {
        $stage = ($specContent | yq ".stages[] | select(.name == \"$currentStage\")")

        if (-not $stage) {
            Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [runner] Stage não encontrado: $currentStage" -ForegroundColor Red
            break
        }

        $harness = $stage.harness
        $model = $stage.model ?? $defaultModel
        $input = $stage.input
        $output = $stage.output
        $triggerFile = $stage.trigger_file
        $next = $stage.next ?? "null"
        $skillKey = $stage.skill ?? ""

        Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [runner] Executando: $currentStage ($harness / $model)" -ForegroundColor Yellow

        $skillCmd = ""
        if ($skillKey -and $skillKey -ne "null") {
            $skillCmd = Get-SkillCmd $skillKey
        }

        & "$AGENTFACTORY_ROOT/harnesses/$harness/invoke.ps1" `
            -Spec $specFile `
            -Stage $currentStage `
            -Model $model `
            -Input $input `
            -Output $output `
            -Skill $skillCmd `
            -TriggerFile $triggerFile

        # Atualiza estado
        $state = Get-Content "$AGENTFACTORY_ROOT/engine/state.json" | ConvertFrom-Json
        $state.current_stage = $next
        $state.last_completed = $currentStage
        $state.updated_at = Get-Date -Format u
        $state | ConvertTo-Json | Set-Content "$AGENTFACTORY_ROOT/engine/state.json"

        $currentStage = $next
    }
}