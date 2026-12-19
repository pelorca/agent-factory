#!/usr/bin/env pwsh
# Status centralizado - exibe todas as specs em andamento, concluídas e com erro
# Windows

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"

$SPECS_DIR = $env:SPECS_DIR
$STATE_FILE = "$AGENTFACTORY_ROOT\engine\state.json"

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [status] $args" }

Write-Host ""
Write-Host "=========================================" -ForegroundColor Cyan
Write-Host "  AgentFactory - Status de Specs" -ForegroundColor Cyan
Write-Host "=========================================" -ForegroundColor Cyan
Write-Host ""

# Specs pendentes
$pendingCount = 0
if (Test-Path "$SPECS_DIR\pending") {
    $pendingCount = (Get-ChildItem "$SPECS_DIR\pending" -Filter "*.yaml" -File).Count
}
Write-Host "📋 Pending: $pendingCount" -ForegroundColor Gray
if ($pendingCount -gt 0) {
    Get-ChildItem "$SPECS_DIR\pending" -Filter "*.yaml" -File | ForEach-Object {
        Write-Host "   • $($_.Name)"
    }
}
Write-Host ""

# Specs aprovadas
$approvedCount = 0
if (Test-Path "$SPECS_DIR\approved") {
    $approvedCount = (Get-ChildItem "$SPECS_DIR\approved" -Filter "*.yaml" -File).Count
}
Write-Host "✅ Approved: $approvedCount" -ForegroundColor Green
if ($approvedCount -gt 0) {
    Get-ChildItem "$SPECS_DIR\approved" -Filter "*.yaml" -File | ForEach-Object {
        $sid = (Get-Content $_.FullName -Raw | yq -r '.spec_id // "?"')
        Write-Host "   • $($_.Name) [id: $sid]"
    }
}
Write-Host ""

# Specs em andamento
$doingCount = 0
if (Test-Path "$SPECS_DIR\done") {
    $doingCount = (Get-ChildItem "$SPECS_DIR\done" -Recurse -Filter "*.yaml" -File).Count
}
Write-Host "🔄 Em andamento: $doingCount" -ForegroundColor Yellow
if (Test-Path $STATE_FILE) {
    $state = Get-Content $STATE_FILE | ConvertFrom-Json
    Write-Host "   • Atual: $(Split-Path $state.current_spec -Leaf) [stage: $state.current_stage]"
}
Write-Host ""

# Specs em review
$reviewCount = 0
if (Test-Path "$SPECS_DIR\review") {
    $reviewCount = (Get-ChildItem "$SPECS_DIR\review" -Filter "*.md" -File).Count
}
Write-Host "👀 Review: $reviewCount" -ForegroundColor Cyan
if ($reviewCount -gt 0) {
    Get-ChildItem "$SPECS_DIR\review" -Filter "*.md" -File | ForEach-Object {
        Write-Host "   • $($_.Name)"
    }
}
Write-Host ""

# Specs com erro
$errorCount = 0
if (Test-Path "$SPECS_DIR\error") {
    $errorCount = (Get-ChildItem "$SPECS_DIR\error" -Filter "*.error.yaml" -File).Count
}
Write-Host "❌ Erro: $errorCount" -ForegroundColor Red
if ($errorCount -gt 0) {
    Get-ChildItem "$SPECS_DIR\error" -Filter "*.error.yaml" -File | ForEach-Object {
        Write-Host "   • $($_.Name)"
    }
}
Write-Host ""

# Specs arquivadas (concluídas)
$archivedCount = 0
if (Test-Path "$SPECS_DIR\archive") {
    $archivedCount = (Get-ChildItem "$SPECS_DIR\archive" -Filter "*.yaml" -File).Count
}
Write-Host "📦 Arquivadas (concluídas): $archivedCount" -ForegroundColor Gray
Write-Host ""