#!/usr/bin/env pwsh
# Limpeza - rotação de logs e arquivamento de specs antigas
# Windows

param(
    [int]$DaysToKeepLogs = 30,
    [int]$DaysToKeepSpecs = 90
)

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [cleanup] $args" }

Log "Iniciando limpeza (logs > $DaysToKeepLogs dias, specs > $DaysToKeepSpecs dias)"

# Rota logs
if (Test-Path "$AGENTFACTORY_ROOT\logs") {
    Get-ChildItem "$AGENTFACTORY_ROOT\logs" -Filter "*.log" -File | Where-Object { $_.LastWriteTime -lt (Get-Date).AddDays(-$DaysToKeepLogs) } | Remove-Item -Force -ErrorAction SilentlyContinue
    Get-ChildItem "$AGENTFACTORY_ROOT\logs" -Filter "*.error.log" -File | Where-Object { $_.LastWriteTime -lt (Get-Date).AddDays(-$DaysToKeepLogs) } | Remove-Item -Force -ErrorAction SilentlyContinue
    Log "Logs antigos removidos (> $DaysToKeepLogs dias)"
}

# Arquiva specs antigas em done/
if (Test-Path "$SPECS_DIR\done") {
    Get-ChildItem "$SPECS_DIR\done" -Filter "*.yaml" -File -Recurse | Where-Object { $_.LastWriteTime -lt (Get-Date).AddDays(-$DaysToKeepSpecs) } | Move-Item -Destination "$SPECS_DIR\archive\" -Force -ErrorAction SilentlyContinue
    Log "Specs antigas de done/ arquivadas (> $DaysToKeepSpecs dias)"
}

# Remove specs de erro muito antigas
if (Test-Path "$SPECS_DIR\error") {
    Get-ChildItem "$SPECS_DIR\error" -Filter "*.error.yaml" -File | Where-Object { $_.LastWriteTime -lt (Get-Date).AddDays(-$DaysToKeepSpecs) } | Remove-Item -Force -ErrorAction SilentlyContinue
    Log "Specs de erro antigas removidas (> $DaysToKeepSpecs dias)"
}

# Limpa arquivos de pausa órfãos (mais de 7 dias)
if (Test-Path "$SPECS_DIR\pause") {
    Get-ChildItem "$SPECS_DIR\pause" -Filter "*.resume" -File | Where-Object { $_.LastWriteTime -lt (Get-Date).AddDays(-7) } | Remove-Item -Force -ErrorAction SilentlyContinue
    Log "Arquivos de pausa órfãos removidos (> 7 dias)"
}

Log "Limpeza concluída"