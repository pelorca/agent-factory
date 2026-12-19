#!/usr/bin/env pwsh
# Kiro Harness Invoke - Windows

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

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [kiro] $args" }

Log "Iniciando stage: $StageName (model: $Model)"

$inputResolved = $ExecutionContext.InvokeCommand.ExpandString($Input)
$outputResolved = $ExecutionContext.InvokeCommand.ExpandString($Output)

New-Item -ItemType Directory -Force -Path (Split-Path $outputResolved) | Out-Null

# Constrói prompt
$prompt = Get-Content "$AGENTFACTORY_ROOT/harnesses/kiro/prompt-template.md" -Raw
$prompt = $prompt -replace '{{SPEC_FILE}}', $SpecFile
$prompt = $prompt -replace '{{STAGE_NAME}}', $StageName
$prompt = $prompt -replace '{{INPUT}}', $inputResolved
$prompt = $prompt -replace '{{OUTPUT}}', $outputResolved
$prompt = $prompt -replace '{{MODEL}}', $Model

# Injeta skill se definida
if ($Skill -and $Skill -ne "null") {
    if ($Skill -like "skill:*") {
        $prompt += "`n`nUse a skill: $($Skill -replace 'skill:', '')"
    } elseif (Test-Path $Skill) {
        $prompt += "`n`nExecute a skill em: $Skill"
    } else {
        $prompt += "`n`nExecute: $Skill"
    }
}

# Executa Kiro
Log "Executando Kiro CLI..."
if (Get-Command kiro -ErrorAction SilentlyContinue) {
    $prompt | kiro --model $Model --prompt-stdin
} else {
    Log "Kiro CLI não encontrado, simulando..."
    $prompt | Set-Content "$outputResolved/kiro-prompt.md"
}

# Cria trigger file para próximo stage
if ($TriggerFile -and $TriggerFile -ne "null") {
    $triggerResolved = $ExecutionContext.InvokeCommand.ExpandString($TriggerFile)
    New-Item -ItemType Directory -Force -Path (Split-Path $triggerResolved) | Out-Null
    New-Item -ItemType File -Force -Path $triggerResolved | Out-Null
    Log "Trigger file criado: $triggerResolved"
}

Log "Stage concluído"