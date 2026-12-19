#!/bin/bash
# Copilot Harness Invoke - Mac/Linux

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)}"
source "$AGENTFACTORY_ROOT/engine/load-config.sh"
source "$AGENTFACTORY_ROOT/engine/load-skills.sh"

SPEC_FILE=""
STAGE_NAME=""
MODEL=""
INPUT=""
OUTPUT=""
SKILL_CMD=""
TRIGGER_FILE=""

while [[ $# -gt 0 ]]; do
    case $1 in
        --spec) SPEC_FILE="$2"; shift 2 ;;
        --stage) STAGE_NAME="$2"; shift 2 ;;
        --model) MODEL="$2"; shift 2 ;;
        --input) INPUT="$2"; shift 2 ;;
        --output) OUTPUT="$2"; shift 2 ;;
        --skill) SKILL_CMD="$2"; shift 2 ;;
        --trigger-file) TRIGGER_FILE="$2"; shift 2 ;;
        *) shift ;;
    esac
done

[[ -z "$SPEC_FILE" ]] && { echo "Erro: --spec obrigatório"; exit 1; }

log() { echo "[$(date '+%H:%M:%S')] [copilot] $1"; }

log "Iniciando stage: $STAGE_NAME (model: $MODEL)"

INPUT_RESOLVED=$(eval echo "$INPUT")
OUTPUT_RESOLVED=$(eval echo "$OUTPUT")

mkdir -p "$(dirname "$OUTPUT_RESOLVED")"

PROMPT=$(cat "$AGENTFACTORY_ROOT/harnesses/copilot/prompt-template.md" | \
    sed "s|{{SPEC_FILE}}|$SPEC_FILE|g" | \
    sed "s|{{STAGE_NAME}}|$STAGE_NAME|g" | \
    sed "s|{{INPUT}}|$INPUT_RESOLVED|g" | \
    sed "s|{{OUTPUT}}|$OUTPUT_RESOLVED|g" | \
    sed "s|{{MODEL}}|$MODEL|g")

if [[ -n "$SKILL_CMD" && "$SKILL_CMD" != "null" ]]; then
    if [[ "$SKILL_CMD" == skill:* ]]; then
        PROMPT="${PROMPT}\n\nUse a skill: ${SKILL_CMD#skill:}"
    elif [[ -f "$SKILL_CMD" ]]; then
        PROMPT="${PROMPT}\n\nExecute a skill em: $SKILL_CMD"
    else
        PROMPT="${PROMPT}\n\nExecute: $SKILL_CMD"
    fi
fi

log "Executando GitHub Copilot CLI..."
if command -v gh &> /dev/null && gh extension list | grep -q copilot; then
    echo "$PROMPT" | gh copilot suggest --prompt-stdin
else
    log "GitHub Copilot CLI não encontrado, simulando..."
    echo "$PROMPT" > "$OUTPUT_RESOLVED/copilot-prompt.md"
fi

if [[ -n "$TRIGGER_FILE" && "$TRIGGER_FILE" != "null" ]]; then
    TRIGGER_RESOLVED=$(eval echo "$TRIGGER_FILE")
    mkdir -p "$(dirname "$TRIGGER_RESOLVED")"
    touch "$TRIGGER_RESOLVED"
    log "Trigger file criado: $TRIGGER_RESOLVED"
fi

log "Stage concluído"