#!/bin/bash
# Self-check / testes de integridade do AgentFactory
# Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"

PASS=0
FAIL=0

log_ok() { echo "✅ $1"; PASS=$((PASS + 1)); }
log_fail() { echo "❌ $1"; FAIL=$((FAIL + 1)); }
log_info() { echo "ℹ️  $1"; }

echo "========================================="
echo "  AgentFactory - Self Check"
echo "========================================="
echo ""

# 1. Estrutura de diretórios
log_info "Verificando estrutura de diretórios..."
for dir in engine harnesses/kiro harnesses/copilot harnesses/claude hooks specs/pending specs/approved specs/done specs/review specs/archive specs/pause specs/error skills logs; do
    if [[ -d "$AGENTFACTORY_ROOT/$dir" ]]; then
        log_ok "Diretório existe: $dir"
    else
        log_fail "Diretório ausente: $dir"
    fi
done
echo ""

# 2. Arquivos essenciais
log_info "Verificando arquivos essenciais..."
for file in config.yaml engine/runner.sh engine/load-config.sh engine/load-skills.sh engine/notify.sh engine/validate-spec.sh engine/state-lock.sh engine/recovery.sh engine/cleanup.sh engine/status.sh; do
    if [[ -f "$AGENTFACTORY_ROOT/$file" && -x "$AGENTFACTORY_ROOT/$file" ]]; then
        log_ok "Arquivo executável: $file"
    elif [[ -f "$AGENTFACTORY_ROOT/$file" ]]; then
        log_ok "Arquivo existe (não executável): $file"
    else
        log_fail "Arquivo ausente: $file"
    fi
done
echo ""

# 3. Harnesses têm invoke e watcher
log_info "Verificando harnesses..."
for harness in kiro copilot claude; do
    for suffix in invoke.sh watcher.sh prompt-template.md; do
        if [[ -f "$AGENTFACTORY_ROOT/harnesses/$harness/$suffix" ]]; then
            log_ok "Harness $harness: $suffix"
        else
            log_fail "Harness $harness: $suffix ausente"
        fi
    done
done
echo ""

# 4. Hooks existem
log_info "Verificando hooks..."
for hook in on-spec-approved.sh on-stage-complete.sh on-stage-error.sh on-pr-created.sh; do
    if [[ -f "$AGENTFACTORY_ROOT/hooks/$hook" && -x "$AGENTFACTORY_ROOT/hooks/$hook" ]]; then
        log_ok "Hook executável: $hook"
    elif [[ -f "$AGENTFACTORY_ROOT/hooks/$hook" ]]; then
        log_ok "Hook existe: $hook"
    else
        log_fail "Hook ausente: $hook"
    fi
done
echo ""

# 5. Installers existem
log_info "Verificando installers..."
for installer in install/install-mac.sh install/install-windows.ps1; do
    if [[ -f "$AGENTFACTORY_ROOT/$installer" ]]; then
        log_ok "Installer: $installer"
    else
        log_fail "Installer ausente: $installer"
    fi
done
echo ""

# 6. Valida spec de exemplo
log_info "Validando spec de exemplo..."
if [[ -f "$SPECS_DIR/pending/example-feature.yaml" ]]; then
    if "$AGENTFACTORY_ROOT/engine/validate-spec.sh" "$SPECS_DIR/pending/example-feature.yaml" > /dev/null 2>&1; then
        log_ok "Spec de exemplo é válida"
    else
        log_fail "Spec de exemplo falhou na validação"
    fi
else
    log_fail "Spec de exemplo não encontrada"
fi
echo ""

# 7. Dependências externas
log_info "Verificando dependências externas..."
for dep in fswatch yq jq git; do
    if command -v "$dep" &> /dev/null; then
        log_ok "Dependência: $dep"
    else
        log_fail "Dependência ausente: $dep"
    fi
done
for cli in kiro gh claude; do
    if command -v "$cli" &> /dev/null; then
        log_ok "CLI: $cli"
    else
        log_info "CLI opcional não encontrada: $cli"
    fi
done
echo ""

# Resumo
echo "========================================="
echo "  Resultado: $PASS aprovados, $FAIL falhas"
echo "========================================="

if [[ $FAIL -gt 0 ]]; then
    exit 1
fi
exit 0