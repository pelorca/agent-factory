#!/bin/bash
# Kiro File Watcher - Mac/Linux (fswatch)
# Com state-lock para prevenir race condition

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"
source "$AGENTFACTORY_ROOT/engine/load-skills.sh"

WATCH_DIR="$SPECS_DIR"
HARNESS_NAME="kiro"
STATE_FILE="$AGENTFACTORY_ROOT/engine/state.json"
LOCK_SCRIPT="$AGENTFACTORY_ROOT/engine/state-lock.sh"

log() { echo "[$(date '+%H:%M:%S')] [$HARNESS_NAME] $1"; }

is_my_turn() {
    local trigger_file="$1"
    local spec_file=$(find_spec_for_trigger "$trigger_file")
    [[ -z "$spec_file" ]] && return 1

    local current_stage=$(get_current_stage "$spec_file")
    local stage_harness=$(yq -r ".stages[] | select(.name == \"$current_stage\") | .harness" "$spec_file")
    [[ "$stage_harness" == "kiro" ]]
}

execute_stage() {
    local trigger_file="$1"
    local spec_file=$(find_spec_for_trigger "$trigger_file")
    local stage_name=$(get_current_stage "$spec_file")
    local skill_key=$(get_skills_for_stage "$spec_file" "$stage_name")
    local skill_cmd=$(get_skill_cmd "$skill_key")
    local pause_next=$(yq -r ".stages[] | select(.name == \"$stage_name\") | .pause_before_next // \"false\"" "$spec_file")

    log "Executando stage: $stage_name"
    "$AGENTFACTORY_ROOT/harnesses/kiro/invoke.sh" \
        --spec "$spec_file" \
        --stage "$stage_name" \
        --skill "$skill_cmd" \
        --trigger-file "$(yq -r ".stages[] | select(.name == \"$stage_name\") | .trigger_file" "$spec_file")" \
        --pause-before-next "$pause_next"
}

log "Iniciando watcher Kiro em $WATCH_DIR"

if ! command -v fswatch &> /dev/null; then
    log "ERRO: fswatch não instalado. Instale: brew install fswatch"
    exit 1
fi

fswatch -0 -r -e ".*" -i "\.done$" -i "trigger_" "$WATCH_DIR" 2>/dev/null | while read -d "" event; do
    trigger_file=$(echo "$event" | cut -d' ' -f1)
    [[ -f "$trigger_file" ]] || continue

    # Adquire lock antes de verificar se é minha vez
    bash "$LOCK_SCRIPT" 30 || continue

    if is_my_turn "$trigger_file"; then
        log "Trigger detectado: $trigger_file"
        execute_stage "$trigger_file"
    fi

    # Libera lock
    rm -rf "$AGENTFACTORY_ROOT/engine/state.lock" 2>/dev/null || true
done