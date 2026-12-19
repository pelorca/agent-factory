#!/bin/bash
# Hook: Executado quando stage completa (trigger_file criado)
# Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"
source "$AGENTFACTORY_ROOT/engine/notify.sh"

TRIGGER_FILE="$1"
SPEC_FILE=$(find "$SPECS_DIR" -name "*.yaml" -exec grep -l "$TRIGGER_FILE" {} \; | head -1)

log() { echo "[$(date '+%H:%M:%S')] [hook:stage-complete] $1"; }

log "Stage completo. Trigger: $TRIGGER_FILE"

if [[ -z "$SPEC_FILE" ]]; then
    log "AVISO: Spec não encontrada para trigger"
    exit 0
fi

CURRENT_STAGE=$(yq -r ".stages[] | select(.trigger_file | test(\"$(basename "$TRIGGER_FILE")\")) | .name" "$SPEC_FILE")
NEXT_STAGE=$(yq -r ".stages[] | select(.name == \"$CURRENT_STAGE\") | .next // \"null\"" "$SPEC_FILE")
HARNESS=$(yq -r ".stages[] | select(.name == \"$CURRENT_STAGE\") | .harness" "$SPEC_FILE")

log "Stage atual: $CURRENT_STAGE ($HARNESS), Próximo: $NEXT_STAGE"

# Notifica desktop
notify "Stage Concluído" "$CURRENT_STAGE ($HARNESS) - $(basename "$SPEC_FILE")" "default"

# Se próximo stage for review, executa hook de review
if [[ "$NEXT_STAGE" == "goldfish_review" ]]; then
    log "Próximo stage é goldfish_review - preparando contexto"
fi

# Se próximo stage for pr_creation
if [[ "$NEXT_STAGE" == "pr_creation" ]]; then
    log "Próximo stage é pr_creation"
fi