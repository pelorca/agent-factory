#!/bin/bash
# Limpeza - rotação de logs e arquivamento de specs antigas
# Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"

DAYS_TO_KEEP_LOGS="${1:-30}"
DAYS_TO_KEEP_SPECS="${2:-90}"

log() { echo "[$(date '+%H:%M:%S')] [cleanup] $1"; }

log "Iniciando limpeza (logs > $DAYS_TO_KEEP_LOGS dias, specs > $DAYS_TO_KEEP_SPECS dias)"

# Rota logs
if [[ -d "$AGENTFACTORY_ROOT/logs" ]]; then
    find "$AGENTFACTORY_ROOT/logs" -name "*.log" -mtime +"$DAYS_TO_KEEP_LOGS" -delete 2>/dev/null || true
    find "$AGENTFACTORY_ROOT/logs" -name "*.error.log" -mtime +"$DAYS_TO_KEEP_LOGS" -delete 2>/dev/null || true
    log "Logs antigos removidos (> $DAYS_TO_KEEP_LOGS dias)"
fi

# Arquiva specs antigas em done/
if [[ -d "$SPECS_DIR/done" ]]; then
    find "$SPECS_DIR/done" -name "*.yaml" -mtime +"$DAYS_TO_KEEP_SPECS" -exec mv {} "$SPECS_DIR/archive/" \; 2>/dev/null || true
    log "Specs antigas de done/ arquivadas (> $DAYS_TO_KEEP_SPECS dias)"
fi

# Remove specs de erro muito antigas
if [[ -d "$SPECS_DIR/error" ]]; then
    find "$SPECS_DIR/error" -name "*.error.yaml" -mtime +"$DAYS_TO_KEEP_SPECS" -delete 2>/dev/null || true
    log "Specs de erro antigas removidas (> $DAYS_TO_KEEP_SPECS dias)"
fi

# Limpa arquivos de pausa órfãos (mais de 7 dias)
if [[ -d "$SPECS_DIR/pause" ]]; then
    find "$SPECS_DIR/pause" -name "*.resume" -mtime +7 -delete 2>/dev/null || true
    log "Arquivos de pausa órfãos removidos (> 7 dias)"
fi

log "Limpeza concluída"