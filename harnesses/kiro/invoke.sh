#!/bin/bash
# Kiro Harness Invoke - Mac/Linux
# Com suporte a retry (max_retries) e estado de recuperação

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
PAUSE_BEFORE_NEXT=""

while [[ $# -gt 0 ]]; do
    case $1 in
        --spec) SPEC_FILE="$2"; shift 2 ;;
        --stage) STAGE_NAME="$2"; shift 2 ;;
        --model) MODEL="$2"; shift 2 ;;
        --input) INPUT="$2"; shift 2 ;;
        --output) OUTPUT="$2"; shift 2 ;;
        --skill) SKILL_CMD="$2"; shift 2 ;;
        --trigger-file) TRIGGER_FILE="$2"; shift 2 ;;
        --pause-before-next) PAUSE_BEFORE_NEXT="$2"; shift 2 ;;
        *) shift ;;
    esac
done

[[ -z "$SPEC_FILE" ]] && { echo "Erro: --spec obrigatório"; exit 1; }

log() { echo "[$(date '+%H:%M:%S')] [kiro] $1"; }

log "Iniciando stage: $STAGE_NAME (model: $MODEL)"

INPUT_RESOLVED=$(eval echo "$INPUT")
OUTPUT_RESOLVED=$(eval echo "$OUTPUT")

mkdir -p "$(dirname "$OUTPUT_RESOLVED")"

PROMPT=$(cat "$AGENTFACTORY_ROOT/harnesses/kiro/prompt-template.md" | \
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

# Executa Kiro com tratamento de erro
log "Executando Kiro CLI..."
EXEC_ERROR=""
if command -v kiro &> /dev/null; then
    if ! echo "$PROMPT" | kiro --model "$MODEL" --prompt-stdin; then
        EXEC_ERROR="Kiro CLI falhou com código de saída $?"
    fi
else
    log "Kiro CLI não encontrado, simulando..."
    echo "$PROMPT" > "$OUTPUT_RESOLVED/kiro-prompt.md"
fi

if [[ -n "$EXEC_ERROR" ]]; then
    log "ERRO: $EXEC_ERROR"
    # Incrementa retry_count no state
    STATE_FILE="$AGENTFACTORY_ROOT/engine/state.json"
    if [[ -f "$STATE_FILE" ]]; then
        local retry_count=$(yq -r '.retry_count // 0' "$STATE_FILE")
        retry_count=$((retry_count + 1))
        yq -i ".retry_count = $retry_count | .failed_stage = \"$STAGE_NAME\" | .failed_at = (now | todate)" "$STATE_FILE"
    fi
    "$AGENTFACTORY_ROOT/hooks/on-stage-error.sh" "$SPEC_FILE" "$STAGE_NAME" "$EXEC_ERROR"
    exit 1
fi

# Cria trigger file para próximo stage
if [[ -n "$TRIGGER_FILE" && "$TRIGGER_FILE" != "null" ]]; then
    TRIGGER_RESOLVED=$(eval echo "$TRIGGER_FILE")
    mkdir -p "$(dirname "$TRIGGER_RESOLVED")"
    touch "$TRIGGER_RESOLVED"
    log "Trigger file criado: $TRIGGER_RESOLVED"
fi

# Chama hook de stage completo
"$AGENTFACTORY_ROOT/hooks/on-stage-complete.sh" "$TRIGGER_FILE" || true

# Pausa se configurado
if [[ "$PAUSE_BEFORE_NEXT" == "true" ]]; then
    log "Pausa antes do próximo stage. Criando arquivo de pausa..."
    PAUSE_FILE="$AGENTFACTORY_ROOT/specs/pause/${STAGE_NAME}.resume"
    mkdir -p "$(dirname "$PAUSE_FILE")"
    touch "$PAUSE_FILE"
    log "Aguardando remoção de: $PAUSE_FILE"
fi

log "Stage concluído"