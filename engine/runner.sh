#!/bin/bash
# AgentFactory Runner - Mac/Linux
# Entry point agnóstico de harness

set -euo pipefail

AGENTFACTORY_ROOT="${AGENTFACTORY_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}"
export AGENTFACTORY_ROOT

SPEC_FILE="${1:-}"
STAGE_NAME="${2:-}"

if [[ -z "$SPEC_FILE" || ! -f "$SPEC_FILE" ]]; then
    echo "Uso: $0 <spec-file.yaml> [stage-name]"
    echo "  Se stage-name omitido, executa o primeiro stage da spec"
    exit 1
fi

# Carrega config e skills
source "$AGENTFACTORY_ROOT/engine/load-config.sh"
source "$AGENTFACTORY_ROOT/engine/load-skills.sh"

# Parse spec
SPEC_CONTENT=$(cat "$SPEC_FILE")
DEFAULT_MODEL=$(echo "$SPEC_CONTENT" | yq -r '.default_model // "kiro/sonnet-4"')
ENTRY_POINT=$(echo "$SPEC_CONTENT" | yq -r '.entry_point // "kiro"')

# Determina stage inicial
if [[ -z "$STAGE_NAME" ]]; then
    STAGE_NAME=$(echo "$SPEC_CONTENT" | yq -r '.stages[0].name')
fi

echo "[$(date '+%H:%M:%S')] [runner] Iniciando spec: $(basename "$SPEC_FILE")"
echo "[$(date '+%H:%M:%S')] [runner] Stage: $STAGE_NAME"

# Atualiza estado
jq -n --arg spec "$SPEC_FILE" --arg stage "$STAGE_NAME" \
    '{current_spec: $spec, current_stage: $stage, started_at: now | todate}' \
    > "$AGENTFACTORY_ROOT/engine/state.json"

# Executa pipeline de stages
execute_pipeline "$SPEC_FILE" "$STAGE_NAME"

echo "[$(date '+%H:%M:%S')] [runner] Pipeline concluído"

execute_pipeline() {
    local spec_file="$1"
    local current_stage="$2"
    local spec_content=$(cat "$spec_file")

    while [[ "$current_stage" != "null" && -n "$current_stage" ]]; do
        local stage=$(echo "$spec_content" | yq -r ".stages[] | select(.name == \"$current_stage\")")

        if [[ -z "$stage" || "$stage" == "null" ]]; then
            echo "[$(date '+%H:%M:%S')] [runner] Stage não encontrado: $current_stage"
            break
        fi

        local harness=$(echo "$stage" | yq -r '.harness')
        local model=$(echo "$stage" | yq -r ".model // \"$DEFAULT_MODEL\"")
        local input=$(echo "$stage" | yq -r '.input')
        local output=$(echo "$stage" | yq -r '.output')
        local trigger_file=$(echo "$stage" | yq -r '.trigger_file')
        local next=$(echo "$stage" | yq -r '.next // "null"')
        local skill_key=$(echo "$stage" | yq -r '.skill // ""')

        echo "[$(date '+%H:%M:%S')] [runner] Executando: $current_stage ($harness / $model)"

        # Resolve skill se definida
        local skill_cmd=""
        if [[ -n "$skill_key" && "$skill_key" != "null" ]]; then
            skill_cmd=$(get_skill_cmd "$skill_key")
        fi

        # Invoca harness
        "$AGENTFACTORY_ROOT/harnesses/$harness/invoke.sh" \
            --spec "$spec_file" \
            --stage "$current_stage" \
            --model "$model" \
            --input "$input" \
            --output "$output" \
            --skill "$skill_cmd" \
            --trigger-file "$trigger_file"

        # Atualiza estado
        jq --arg stage "$current_stage" --arg next "$next" \
            '.current_stage = $next | .last_completed = $stage | .updated_at = (now | todate)' \
            "$AGENTFACTORY_ROOT/engine/state.json" > "$AGENTFACTORY_ROOT/engine/state.json.tmp" \
            && mv "$AGENTFACTORY_ROOT/engine/state.json.tmp" "$AGENTFACTORY_ROOT/engine/state.json"

        # Próximo stage
        current_stage="$next"
    done
}