#!/usr/bin/env pwsh
# Hook: Executado quando um stage falha
# Windows

param(
    [string]$SpecFile,
    [string]$StageName,
    [string]$ErrorMsg
)

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"
. "$AGENTFACTORY_ROOT/engine/notify.ps1"

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [hook:stage-error] $args" }

Log "ERRO no stage: $StageName da spec: $SpecFile"
Log "Mensagem: $ErrorMsg"

# Cria diretório de erros se não existir
$errorDir = "$AGENTFACTORY_ROOT\specs\error"
New-Item -ItemType Directory -Force -Path $errorDir | Out-Null

# Move spec para erro com timestamp
$errorFile = "$errorDir\$([System.IO.Path]::GetFileNameWithoutExtension($SpecFile))-$(Get-Date -Format 'yyyyMMdd-HHmmss').error.yaml"
Copy-Item $SpecFile $errorFile

# Atualiza estado com falha
$stateFile = "$AGENTFACTORY_ROOT\engine\state.json"
$state = @{
    current_spec = $SpecFile
    current_stage = $StageName
    error = $ErrorMsg
    error_file = $errorFile
    failed_at = Get-Date -Format u
}
$state | ConvertTo-Json | Set-Content $stateFile

# Notifica desktop (erro com som de alerta)
Notify "ERRO no Stage" "$StageName - $(Split-Path $SpecFile -Leaf)"

Log "Spec copiada para: $errorFile"
Log "Pipeline parado. Resolver manualmente ou corrigir e reexecutar."