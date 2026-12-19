#!/bin/bash
# Hook: Executado quando um stage falha
# Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"
source "$AGENTFACTORY_ROOT/engine/notify.sh"

SPEC_FILE="$1"
STAGE_NAME="$2"
ERROR_MSG="$3"

log() { echo "[$(date '+%H:%M:%S')] [hook:stage-error] $1"; }

log "ERRO no stage: $STAGE_NAME da spec: $SPEC_FILE"
log "Mensagem: $ERROR_MSG"

# Cria diretório de erros se não existir
ERROR_DIR="$AGENTFACTORY_ROOT/specs/error"
mkdir -p "$ERROR_DIR"

# Move spec para erro com timestamp
ERROR_FILE="$ERROR_DIR/$(basename "$SPEC_FILE" .yaml)-$(date +%s).error.yaml"
cp "$SPEC_FILE" "$ERROR_FILE"

# Atualiza estado com falha
STATE_FILE="$AGENTFACTORY_ROOT/engine/state.json"
jq -n \
    --arg spec "$SPEC_FILE" \
    --arg stage "$STAGE_NAME" \
    --arg error "$ERROR_MSG" \
    --arg error_file "$ERROR_FILE" \
    '{current_spec: $spec, current_stage: $stage, error: $error, error_file: $error_file, failed_at: (now | todate)}' \
    > "$STATE_FILE"

# Notifica desktop (erro com som de alerta)
notify "ERRO no Stage" "$STAGE_NAME - $(basename "$SPEC_FILE")" "Basso"

log "Spec copiada para: $ERROR_FILE"
log "Pipeline parado. Resolver manualmente ou corrigir e reexecutar."