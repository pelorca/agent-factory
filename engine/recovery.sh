#!/bin/bash
# Recuperação de falha - retry e resume de stages quebrados
# Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"
source "$AGENTFACTORY_ROOT/engine/load-skills.sh"

SPEC_FILE="$1"
STAGE_NAME="${2:-}"

log() { echo "[$(date '+%H:%M:%S')] [recovery] $1"; }

if [[ -z "$SPEC_FILE" || ! -f "$SPEC_FILE" ]]; then
    log "Uso: $0 <spec-file.yaml> [stage-name]"
    echo ""
    echo "Especs com erro disponíveis:"
    find "$SPECS_DIR/error" -name "*.error.yaml" -type f 2>/dev/null | while read -f err; do
        echo "  $err"
    done
    exit 1
fi

# Carrega estado se existir
STATE_FILE="$AGENTFACTORY_ROOT/engine/state.json"
if [[ -f "$STATE_FILE" ]]; then
    local current_spec=$(yq -r '.current_spec // ""' "$STATE_FILE")
    local current_stage=$(yq -r '.current_stage // ""' "$STATE_FILE")
    local error=$(yq -r '.error // ""' "$STATE_FILE")

    if [[ -n "$current_spec" && -z "$SPEC_FILE" ]]; then
        SPEC_FILE="$current_spec"
    fi
    if [[ -n "$current_stage" && -z "$STAGE_NAME" ]]; then
        STAGE_NAME="$current_stage"
    fi
    if [[ -n "$error" ]]; then
        log "Estado anterior: erro em $current_stage - $error"
    fi
fi

# Determina stage para recuperar
if [[ -z "$STAGE_NAME" ]]; then
    STAGE_NAME=$(yq -r '.stages[0].name' "$SPEC_FILE")
fi

# Verifica max_retries da spec
local max_retries=$(yq -r ".stages[] | select(.name == \"$STAGE_NAME\") | .max_retries // 3" "$SPEC_FILE")
local retry_count=0
if [[ -f "$STATE_FILE" ]]; then
    retry_count=$(yq -r ".retry_count // 0" "$STATE_FILE")
fi

log "Recuperando spec: $(basename "$SPEC_FILE")"
log "Stage: $STAGE_NAME (tentativa $((retry_count + 1)) de $max_retries)"

if (( retry_count >= max_retries )); then
    log "ERRO: Número máximo de tentativas ($max_retries) excedido para $STAGE_NAME"
    exit 1
fi

# Determina harness e modelo do stage
local harness=$(yq -r ".stages[] | select(.name == \"$STAGE_NAME\") | .harness" "$SPEC_FILE")
local model=$(yq -r ".stages[] | select(.name == \"$STAGE_NAME\") | .model // \"$(yq -r '.default_model' "$SPEC_FILE")\"" "$SPEC_FILE")
local input=$(yq -r ".stages[] | select(.name == \"$STAGE_NAME\") | .input" "$SPEC_FILE")
local output=$(yq -r ".stages[] | select(.name == \"$STAGE_NAME\") | .output" "$SPEC_FILE")
local trigger_file=$(yq -r ".stages[] | select(.name == \"$STAGE_NAME\") | .trigger_file" "$SPEC_FILE")
local skill_key=$(yq -r ".stages[] | select(.name == \"$STAGE_NAME\") | .skill // \"\"" "$SPEC_FILE")
local pause_next=$(yq -r ".stages[] | select(.name == \"$STAGE_NAME\") | .pause_before_next // \"false\"" "$SPEC_FILE")

local skill_cmd=""
if [[ -n "$skill_key" && "$skill_key" != "null" ]]; then
    skill_cmd=$(get_skill_cmd "$skill_key")
fi

log "Executando via $harness (model: $model)..."

# Executa o stage
"$AGENTFACTORY_ROOT/harnesses/$harness/invoke.sh" \
    --spec "$SPEC_FILE" \
    --stage "$STAGE_NAME" \
    --model "$model" \
    --input "$input" \
    --output "$output" \
    --skill "$skill_cmd" \
    --trigger-file "$trigger_file" \
    --pause-before-next "$pause_next"

# Se chegou aqui, o stage succeeded
log "Stage $STAGE_NAME recuperado com sucesso!"

# Remove spec do diretório de erro se estava lá
if [[ "$SPEC_FILE" == *"specs/error/"* ]]; then
    local archive_target="$SPECS_DIR/archive/$(basename "$SPEC_FILE" .error.yaml).yaml"
    mv "$SPEC_FILE" "$archive_target"
    log "Spec movida para archive: $archive_target"
fi

# Atualiza estado
jq -n \
    --arg spec "$SPEC_FILE" \
    --arg stage "$STAGE_NAME" \
    --arg next "$(yq -r ".stages[] | select(.name == \"$STAGE_NAME\") | .next // \"null\"" "$SPEC_FILE")" \
    '{current_spec: $spec, current_stage: $next, recovered_at: (now | todate), retry_count: 0}' \
    > "$STATE_FILE"