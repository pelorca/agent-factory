#!/bin/bash
# Watcher dedicado para specs/approved/
# Detecta novas specs aprovadas e dispara on-spec-approved.sh
# Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"

WATCH_DIR="$SPECS_DIR/approved"
HOOK_SCRIPT="$AGENTFACTORY_ROOT/hooks/on-spec-approved.sh"
STATE_FILE="$AGENTFACTORY_ROOT/engine/state.json"

log() { echo "[$(date '+%H:%M:%S')] [watcher:approved] $1"; }

log "Iniciando watcher specs/approved/ em $WATCH_DIR"

if ! command -v fswatch &> /dev/null; then
    log "ERRO: fswatch não instalado. Instale: brew install fswatch"
    exit 1
fi

# Processa specs já aprovadas que ainda não foram iniciadas
for spec in "$WATCH_DIR"/*.yaml; do
    [[ -f "$spec" ]] || continue
    log "Spec já aprovada detectada: $(basename "$spec")"
    "$HOOK_SCRIPT" "$spec"
done

# Monitora novas specs aprovadas
fswatch -0 "$WATCH_DIR" | while read -d "" event; do
    spec_file=$(echo "$event" | cut -d' ' -f1)
    [[ -f "$spec_file" ]] || continue
    [[ "$spec_file" == *.yaml ]] || continue

    log "Nova spec aprovada: $spec_file"
    "$HOOK_SCRIPT" "$spec_file"
done