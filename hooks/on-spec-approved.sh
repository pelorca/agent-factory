#!/bin/bash
# Hook: Executado quando spec é movida para approved/
# Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"
source "$AGENTFACTORY_ROOT/engine/notify.sh"

SPEC_FILE="$1"

log() { echo "[$(date '+%H:%M:%S')] [hook:spec-approved] $1"; }

log "Spec aprovada: $SPEC_FILE"

# Valida spec se skill configurada
if [[ -n "$SKILL_SPEC_VALIDATION" && "$SKILL_SPEC_VALIDATION" != "null" ]]; then
    log "Executando validação de spec..."
    if [[ -f "$AGENTFACTORY_ROOT/skills/$SKILL_SPEC_VALIDATION/main.sh" ]]; then
        "$AGENTFACTORY_ROOT/skills/$SKILL_SPEC_VALIDATION/main.sh" "$SPEC_FILE"
    fi
fi

# Notifica desktop
notify "Spec Aprovada" "$(basename "$SPEC_FILE")" "default"

# Notifica watchers (cria trigger_file do primeiro stage)
FIRST_STAGE=$(yq -r '.stages[0].name' "$SPEC_FILE")
TRIGGER_FILE=$(yq -r ".stages[] | select(.name == \"$FIRST_STAGE\") | .trigger_file" "$SPEC_FILE")
TRIGGER_RESOLVED=$(eval echo "$TRIGGER_FILE")

mkdir -p "$(dirname "$TRIGGER_RESOLVED")"
touch "$TRIGGER_RESOLVED"

log "Trigger file criado para stage inicial: $TRIGGER_RESOLVED"