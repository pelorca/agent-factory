#!/bin/bash
# State lock - previne race condition entre watchers
# Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
LOCK_FILE="$AGENTFACTORY_ROOT/engine/state.lock"
STATE_FILE="$AGENTFACTORY_ROOT/engine/state.json"
TIMEOUT="${1:-30}"

log() { echo "[$(date '+%H:%M:%S')] [state-lock] $1"; }

# Tenta adquirir lock com timeout
acquire_lock() {
    local start=$(date +%s)
    while true; do
        if mkdir "$LOCK_FILE" 2>/dev/null; then
            return 0
        fi
        local now=$(date +%s)
        if (( now - start > TIMEOUT )); then
            log "ERRO: Timeout aguardando lock ($TIMEOUTs)"
            return 1
        fi
        sleep 0.5
    done
}

release_lock() {
    rm -rf "$LOCK_FILE" 2>/dev/null || true
}

# Executa comando com lock
with_lock() {
    acquire_lock || exit 1
    trap release_lock EXIT
    "$@"
}

# Verifica se outro watcher está com lock
is_locked() {
    [[ -d "$LOCK_FILE" ]]
}