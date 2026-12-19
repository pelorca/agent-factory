#!/bin/bash
# Carrega skills definidas no config

get_skill_cmd() {
    local skill_key="$1"
    local skill_var="SKILL_${skill_key^^}"
    local skill_value="${!skill_var:-}"

    if [[ -n "$skill_value" && "$skill_value" != "null" ]]; then
        # Se for caminho para skill local
        if [[ -f "$AGENTFACTORY_ROOT/skills/$skill_value/main.sh" ]]; then
            echo "$AGENTFACTORY_ROOT/skills/$skill_value/main.sh"
        # Se for comando direto
        elif command -v "$skill_value" &> /dev/null; then
            echo "$skill_value"
        else
            echo "skill:$skill_value"  # placeholder para CLI do harness
        fi
    fi
}

find_spec_for_trigger() {
    local trigger_file="$1"
    # Busca spec que tenha este trigger_file
    find "$SPECS_DIR" -name "*.yaml" -exec grep -l "$trigger_file" {} \; | head -1
}

get_current_stage() {
    local spec_file="$1"
    local state_file="$AGENTFACTORY_ROOT/engine/state.json"

    if [[ -f "$state_file" ]]; then
        jq -r '.current_stage // "spec_refinement"' "$state_file"
    else
        yq -r '.stages[0].name' "$spec_file"
    fi
}

get_skills_for_stage() {
    local spec_file="$1"
    local stage_name="$2"

    yq -r ".stages[] | select(.name == \"$stage_name\") | .skill // \"\"" "$spec_file"
}