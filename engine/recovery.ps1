#!/usr/bin/env pwsh
# Recuperação de falha - retry e resume de stages quebrados
# Windows

param(
    [string]$SpecFile,
    [string]$StageName = ""
)

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"
. "$AGENTFACTORY_ROOT/engine/load-skills.ps1"

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [recovery] $args" }

if (-not $SpecFile -or -not (Test-Path $SpecFile)) {
    Log "Uso: $0 <spec-file.yaml> [stage-name]"
    Write-Host ""
    Write-Host "Especs com erro disponíveis:"
    if (Test-Path "$SPECS_DIR\error") {
        Get-ChildItem "$SPECS_DIR\error" -Filter "*.error.yaml" -File | ForEach-Object {
            Write-Host "  $($_.FullName)"
        }
    }
    exit 1
}

# Carrega estado se existir
$STATE_FILE = "$AGENTFACTORY_ROOT\engine\state.json"
if (Test-Path $STATE_FILE) {
    $state = Get-Content $STATE_FILE | ConvertFrom-Json
    if (-not $SpecFile -and $state.current_spec) {
        $SpecFile = $state.current_spec
    }
    if (-not $StageName -and $state.current_stage) {
        $StageName = $state.current_stage
    }
    if ($state.error) {
        Log "Estado anterior: erro em $($state.current_stage) - $($state.error)"
    }
}

# Determina stage para recuperar
if (-not $StageName) {
    $StageName = (Get-Content $SpecFile -Raw | yq -r '.stages[0].name')
}

# Verifica max_retries da spec
$specContent = Get-Content $SpecFile -Raw
$maxRetries = ($specContent | yq -r ".stages[] | select(.name == \"$StageName\") | .max_retries // 3")
$retryCount = 0
if (Test-Path $STATE_FILE) {
    $retryCount = ($state.retry_count // 0)
}

Log "Recuperando spec: $(Split-Path $SpecFile -Leaf)"
Log "Stage: $StageName (tentativa $($retryCount + 1) de $maxRetries)"

if ($retryCount -ge $maxRetries) {
    Log "ERRO: Número máximo de tentativas ($maxRetries) excedido para $StageName"
    exit 1
}

# Determina harness e modelo do stage
$defaultModel = ($specContent | yq -r '.default_model')
$harness = ($specContent | yq -r ".stages[] | select(.name == \"$StageName\") | .harness")
$model = ($specContent | yq -r ".stages[] | select(.name == \"$StageName\") | .model // `"$defaultModel`"")
$input = ($specContent | yq -r ".stages[] | select(.name == \"$StageName\") | .input")
$output = ($specContent | yq -r ".stages[] | select(.name == \"$StageName\") | .output")
$triggerFile = ($specContent | yq -r ".stages[] | select(.name == \"$StageName\") | .trigger_file")
$skillKey = ($specContent | yq -r ".stages[] | select(.name == \"$StageName\") | .skill // `"'`"")
$pauseNext = ($specContent | yq -r ".stages[] | select(.name == \"$StageName\") | .pause_before_next // `"false`"")

$skillCmd = ""
if ($skillKey -and $skillKey -ne "null") {
    $skillCmd = (Get-SkillCmd $skillKey)
}

Log "Executando via $harness (model: $model)..."

# Executa o stage
& "$AGENTFACTORY_ROOT\harnesses\$harness\invoke.ps1" `
    -Spec $SpecFile `
    -Stage $StageName `
    -Model $model `
    -Input $input `
    -Output $output `
    -Skill $skillCmd `
    -TriggerFile $triggerFile `
    -PauseBeforeNext $pauseNext

# Se chegou aqui, o stage succeeded
Log "Stage $StageName recuperado com sucesso!"

# Remove spec do diretório de erro se estava lá
if ($SpecFile -like "*specs\error*") {
    $baseName = [System.IO.Path]::GetFileNameWithoutExtension($SpecFile) -replace '\.error',''
    $archiveTarget = "$SPECS_DIR\archive\$baseName.yaml"
    Move-Item $SpecFile $archiveTarget
    Log "Spec movida para archive: $archiveTarget"
}

# Atualiza estado
$next = ($specContent | yq -r ".stages[] | select(.name == \"$StageName\") | .next // `"null`"")
$state = @{
    current_spec = $SpecFile
    current_stage = $next
    recovered_at = Get-Date -Format u
    retry_count = 0
}
$state | ConvertTo-Json | Set-Content $STATE_FILE