#!/usr/bin/env pwsh
# Copilot Harness Invoke - Windows
# Chama hooks via binário Go (cross-platform)

param(
    [string]$SpecFile,
    [string]$StageName,
    [string]$Model,
    [string]$Input,
    [string]$Output,
    [string]$Skill,
    [string]$TriggerFile,
    [string]$PauseBeforeNext = ""
)

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"
. "$AGENTFACTORY_ROOT/engine/load-skills.ps1"

$HOOKS_BIN = "$AGENTFACTORY_ROOT\hooks\agentfactory-hooks.exe"
if (-not (Test-Path $HOOKS_BIN)) {
    $HOOKS_BIN = "$AGENTFACTORY_ROOT\hooks\agentfactory-hooks"
}

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [copilot] $args" }

Log "Iniciando stage: $StageName (model: $Model)"

$inputResolved = $ExecutionContext.InvokeCommand.ExpandString($Input)
$outputResolved = $ExecutionContext.InvokeCommand.ExpandString($Output)

New-Item -ItemType Directory -Force -Path (Split-Path $outputResolved) | Out-Null

$prompt = Get-Content "$AGENTFACTORY_ROOT/harnesses/copilot/prompt-template.md" -Raw
$prompt = $prompt -replace '{{SPEC_FILE}}', $SpecFile
$prompt = $prompt -replace '{{STAGE_NAME}}', $StageName
$prompt = $prompt -replace '{{INPUT}}', $inputResolved
$prompt = $prompt -replace '{{OUTPUT}}', $outputResolved
$prompt = $prompt -replace '{{MODEL}}', $Model

if ($Skill -and $Skill -ne "null") {
    if ($Skill -like "skill:*") {
        $prompt += "`n`nUse a skill: $($Skill -replace 'skill:', '')"
    } elseif (Test-Path $Skill) {
        $prompt += "`n`nExecute a skill em: $Skill"
    } else {
        $prompt += "`n`nExecute: $Skill"
    }
}

Log "Executando GitHub Copilot CLI..."
$execError = $null
try {
    if (Get-Command gh -ErrorAction SilentlyContinue) {
        $prompt | gh copilot suggest --prompt-stdin
    } else {
        Log "GitHub Copilot CLI não encontrado, simulando..."
        $prompt | Set-Content "$outputResolved/copilot-prompt.md"
    }
} catch {
    $execError = $_.Exception.Message
}

if ($execError) {
    Log "ERRO: $execError"
    $stateFile = "$AGENTFACTORY_ROOT\engine\state.json"
    if (Test-Path $stateFile) {
        $state = Get-Content $stateFile | ConvertFrom-Json
        $state.retry_count = ($state.retry_count // 0) + 1
        $state.failed_stage = $StageName
        $state.failed_at = Get-Date -Format u
        $state | ConvertTo-Json | Set-Content $stateFile
    }
    & $HOOKS_BIN on-stage-error $SpecFile $StageName $execError
    exit 1
}

if ($TriggerFile -and $TriggerFile -ne "null") {
    $triggerResolved = $ExecutionContext.InvokeCommand.ExpandString($TriggerFile)
    New-Item -ItemType Directory -Force -Path (Split-Path $triggerResolved) | Out-Null
    New-Item -ItemType File -Force -Path $triggerResolved | Out-Null
    Log "Trigger file criado: $triggerResolved"
}

& $HOOKS_BIN on-stage-complete $TriggerFile | Out-Null

if ($PauseBeforeNext -eq "true") {
    Log "Pausa antes do próximo stage. Criando arquivo de pausa..."
    $pauseFile = "$AGENTFACTORY_ROOT\specs\pause\$StageName.resume"
    New-Item -ItemType Directory -Force -Path (Split-Path $pauseFile) | Out-Null
    New-Item -ItemType File -Force -Path $pauseFile | Out-Null
    Log "Aguardando remoção de: $pauseFile"
}

Log "Stage concluído"