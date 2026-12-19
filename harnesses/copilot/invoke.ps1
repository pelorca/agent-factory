#!/usr/bin/env pwsh
# Copilot Harness Invoke - Windows

param(
    [string]$SpecFile,
    [string]$StageName,
    [string]$Model,
    [string]$Input,
    [string]$Output,
    [string]$Skill,
    [string]$TriggerFile
)

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"
. "$AGENTFACTORY_ROOT/engine/load-skills.ps1"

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
if (Get-Command gh -ErrorAction SilentlyContinue) {
    $prompt | gh copilot suggest --prompt-stdin
} else {
    Log "GitHub Copilot CLI não encontrado, simulando..."
    $prompt | Set-Content "$outputResolved/copilot-prompt.md"
}

if ($TriggerFile -and $TriggerFile -ne "null") {
    $triggerResolved = $ExecutionContext.InvokeCommand.ExpandString($TriggerFile)
    New-Item -ItemType Directory -Force -Path (Split-Path $triggerResolved) | Out-Null
    New-Item -ItemType File -Force -Path $triggerResolved | Out-Null
    Log "Trigger file criado: $triggerResolved"
}

Log "Stage concluído"