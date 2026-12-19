#!/bin/bash
# Valida estrutura da spec YAML antes de iniciar pipeline
# Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"

SPEC_FILE="$1"

log() { echo "[$(date '+%H:%M:%S')] [validate-spec] $1"; }

if [[ -z "$SPEC_FILE" || ! -f "$SPEC_FILE" ]]; then
    log "ERRO: Spec file não encontrado: $SPEC_FILE"
    exit 1
fi

ERRORS=0

# Verifica campos obrigatórios
for field in spec_id title entry_point default_model stages; do
    if ! yq -e ".$field" "$SPEC_FILE" &> /dev/null; then
        log "ERRO: Campo obrigatório ausente: $field"
        ERRORS=$((ERRORS + 1))
    fi
done

# Verifica entry_point é um harness válido
ENTRY_POINT=$(yq -r '.entry_point' "$SPEC_FILE")
case "$ENTRY_POINT" in
    kiro|copilot|claude) ;;
    *)
        log "ERRO: entry_point inválido: $ENTRY_POINT (deve ser kiro|copilot|claude)"
        ERRORS=$((ERRORS + 1))
        ;;
esac

# Verifica cada stage
STAGE_COUNT=$(yq -r '.stages | length' "$SPEC_FILE")
if [[ "$STAGE_COUNT" == "null" || "$STAGE_COUNT" -eq 0 ]]; then
    log "ERRO: Spec deve ter pelo menos um stage"
    ERRORS=$((ERRORS + 1))
fi

for i in $(seq 0 $((STAGE_COUNT - 1))); do
    STAGE_PREFIX=".stages[$i]"

    for field in name harness input output trigger_file next; do
        if ! yq -e "${STAGE_PREFIX}.${field}" "$SPEC_FILE" &> /dev/null; then
            log "ERRO: Stage[$i] campo obrigatório ausente: $field"
            ERRORS=$((ERRORS + 1))
        fi
    done

    HARNESS=$(yq -r "${STAGE_PREFIX}.harness" "$SPEC_FILE")
    case "$HARNESS" in
        kiro|copilot|claude) ;;
        *)
            log "ERRO: Stage[$i] harness inválido: $HARNESS"
            ERRORS=$((ERRORS + 1))
            ;;
    esac
done

if [[ $ERRORS -gt 0 ]]; then
    log "ERRO: $ERRORS erro(s) encontrado(s) na spec"
    exit 1
fi

log "Spec válida: $SPEC_FILE"
exit 0