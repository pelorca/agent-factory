#!/bin/bash
# Hook: Executado quando PR é criado
# Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"
source "$AGENTFACTORY_ROOT/engine/notify.sh"

PR_URL="$1"
SPEC_FILE="$2"

log() { echo "[$(date '+%H:%M:%S')] [hook:pr-created] $1"; }

log "PR criado: $PR_URL para spec: $SPEC_FILE"

# Move spec para archive
ARCHIVE_DIR="$SPECS_DIR/archive"
mkdir -p "$ARCHIVE_DIR"
mv "$SPEC_FILE" "$ARCHIVE_DIR/"

log "Spec arquivada em: $ARCHIVE_DIR/$(basename "$SPEC_FILE")"

# Notifica desktop
notify "PR Criado" "$PR_URL" "default"

# Atualiza estado final
jq -n --arg pr "$PR_URL" --arg spec "$SPEC_FILE" \
    '{pr_url: $pr, spec_archived: $spec, completed_at: now | todate}' \
    > "$AGENTFACTORY_ROOT/engine/state.json"