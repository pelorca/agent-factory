#!/usr/bin/env pwsh
# Kiro Harness Invoke - Windows
# Com suporte a retry (max_retries) e estado de recuperação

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

# Executa Kiro com tratamento de erro
Log "Executando Kiro CLI..."
$execError = $null
try {
    if (Get-Command kiro -ErrorAction SilentlyContinue) {
        $prompt | kiro --model $Model --prompt-stdin
    } else {
        Log "Kiro CLI não encontrado, simulando..."
        $prompt | Set-Content "$outputResolved/kiro-prompt.md"
    }
} catch {
    $execError = $_.Exception.Message
}

if ($execError) {
    Log "ERRO: $execError"
    # Incrementa retry_count no state
    $stateFile = "$AGENTFACTORY_ROOT\engine\state.json"
    if (Test-Path $stateFile) {
        $state = Get-Content $stateFile | ConvertFrom-Json
        $state.retry_count = ($state.retry_count // 0) + 1
        $state.failed_stage = $StageName
        $state.failed_at = Get-Date -Format u
        $state | ConvertTo-Json | Set-Content $stateFile
    }
    & "$AGENTFACTORY_ROOT\hooks\on-stage-error.ps1" $SpecFile $StageName $execError
    exit 1
}

# Cria trigger file para próximo stage
if ($TriggerFile -and $TriggerFile -ne "null") {
    $triggerResolved = $ExecutionContext.InvokeCommand.ExpandString($TriggerFile)
    New-Item -ItemType Directory -Force -Path (Split-Path $triggerResolved) | Out-Null
    New-Item -ItemType File -Force -Path $triggerResolved | Out-Null
    Log "Trigger file criado: $triggerResolved"
}

# Chama hook de stage completo
& "$AGENTFACTORY_ROOT\hooks\on-stage-complete.ps1" $TriggerFile | Out-Null

# Pausa se configurado
if ($PauseBeforeNext -eq "true") {
    Log "Pausa antes do próximo stage. Criando arquivo de pausa..."
    $pauseFile = "$AGENTFACTORY_ROOT\specs\pause\$StageName.resume"
    New-Item -ItemType Directory -Force -Path (Split-Path $pauseFile) | Out-Null
    New-Item -ItemType File -Force -Path $pauseFile | Out-Null
    Log "Aguardando remoção de: $pauseFile"
}

Log "Stage concluído"