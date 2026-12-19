#!/usr/bin/env pwsh
# Self-check / testes de integridade do AgentFactory
# Windows

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"

$Pass = 0
$Fail = 0

function Log-Ok($msg) { Write-Host "✅ $msg" -ForegroundColor Green; $script:Pass++ }
function Log-Fail($msg) { Write-Host "❌ $msg" -ForegroundColor Red; $script:Fail++ }
function Log-Info($msg) { Write-Host "ℹ️  $msg" -ForegroundColor Gray }

Write-Host "=========================================" -ForegroundColor Cyan
Write-Host "  AgentFactory - Self Check" -ForegroundColor Cyan
Write-Host "=========================================" -ForegroundColor Cyan
Write-Host ""

# 1. Estrutura de diretórios
Log-Info "Verificando estrutura de diretórios..."
$dirs = @("engine", "harnesses\kiro", "harnesses\copilot", "harnesses\claude", "hooks",
          "specs\pending", "specs\approved", "specs\done", "specs\review", "specs\archive",
          "specs\pause", "specs\error", "skills", "logs")
foreach ($dir in $dirs) {
    if (Test-Path "$AGENTFACTORY_ROOT\$dir" -PathType Container) {
        Log-Ok "Diretório existe: $dir"
    } else {
        Log-Fail "Diretório ausente: $dir"
    }
}
Write-Host ""

# 2. Arquivos essenciais
Log-Info "Verificando arquivos essenciais..."
$files = @("config.yaml", "engine\runner.ps1", "engine\load-config.ps1", "engine\load-skills.ps1",
           "engine\notify.ps1", "engine\validate-spec.ps1", "engine\state-lock.ps1", "engine\recovery.ps1",
           "engine\cleanup.ps1", "engine\status.ps1")
foreach ($file in $files) {
    if (Test-Path "$AGENTFACTORY_ROOT\$file") {
        Log-Ok "Arquivo existe: $file"
    } else {
        Log-Fail "Arquivo ausente: $file"
    }
}
Write-Host ""

# 3. Harnesses têm invoke e watcher
Log-Info "Verificando harnesses..."
$harnesses = @("kiro", "copilot", "claude")
$suffixes = @("invoke.ps1", "watcher.ps1", "prompt-template.md")
foreach ($harness in $harnesses) {
    foreach ($suffix in $suffixes) {
        if (Test-Path "$AGENTFACTORY_ROOT\harnesses\$harness\$suffix") {
            Log-Ok "Harness $harness: $suffix"
        } else {
            Log-Fail "Harness $harness: $suffix ausente"
        }
    }
}
Write-Host ""

# 4. Hooks existem
Log-Info "Verificando hooks..."
$hooks = @("on-spec-approved.ps1", "on-stage-complete.ps1", "on-stage-error.ps1", "on-pr-created.ps1")
foreach ($hook in $hooks) {
    if (Test-Path "$AGENTFACTORY_ROOT\hooks\$hook") {
        Log-Ok "Hook existe: $hook"
    } else {
        Log-Fail "Hook ausente: $hook"
    }
}
Write-Host ""

# 5. Installers existem
Log-Info "Verificando installers..."
$installers = @("install\install-mac.sh", "install\install-windows.ps1")
foreach ($installer in $installers) {
    if (Test-Path "$AGENTFACTORY_ROOT\$installer") {
        Log-Ok "Installer: $installer"
    } else {
        Log-Fail "Installer ausente: $installer"
    }
}
Write-Host ""

# 6. Valida spec de exemplo
Log-Info "Validando spec de exemplo..."
if (Test-Path "$SPECS_DIR\pending\example-feature.yaml") {
    $result = & "$AGENTFACTORY_ROOT\engine\validate-spec.ps1" $SPECS_DIR\pending\example-feature.yaml 2>$null
    if ($LASTEXITCODE -eq 0) {
        Log-Ok "Spec de exemplo é válida"
    } else {
        Log-Fail "Spec de exemplo falhou na validação"
    }
} else {
    Log-Fail "Spec de exemplo não encontrada"
}
Write-Host ""

# 7. Dependências externas
Log-Info "Verificando dependências externas..."
$deps = @("fswatch", "yq", "jq", "git")
foreach ($dep in $deps) {
    if (Get-Command $dep -ErrorAction SilentlyContinue) {
        Log-Ok "Dependência: $dep"
    } else {
        Log-Fail "Dependência ausente: $dep"
    }
}
$clis = @("kiro", "gh", "claude")
foreach ($cli in $clis) {
    if (Get-Command $cli -ErrorAction SilentlyContinue) {
        Log-Ok "CLI: $cli"
    } else {
        Log-Info "CLI opcional não encontrada: $cli"
    }
}
Write-Host ""

# Resumo
Write-Host "=========================================" -ForegroundColor Cyan
Write-Host "  Resultado: $Pass aprovados, $Fail falhas" -ForegroundColor Cyan
Write-Host "=========================================" -ForegroundColor Cyan

if ($Fail -gt 0) {
    exit 1
}
exit 0