#!/bin/bash
# Carrega config.yaml e exporta variáveis

CONFIG_FILE="${AGENTFACTORY_ROOT}/config.yaml"

if [[ ! -f "$CONFIG_FILE" ]]; then
    echo "[$(date '+%H:%M:%S')] [config] Arquivo não encontrado: $CONFIG_FILE" >&2
    return 1
fi

export AGENTFACTORY_ROOT
export SPECS_DIR=$(yq -r '.agentfactory.specs_dir' "$CONFIG_FILE" | sed "s|{{AGENTFACTORY_ROOT}}|$AGENTFACTORY_ROOT|g")
export KIRO_CLI=$(yq -r '.agentfactory.harnesses.kiro.cli' "$CONFIG_FILE")
export COPILOT_CLI=$(yq -r '.agentfactory.harnesses.copilot.cli' "$CONFIG_FILE")
export CLAUDE_CLI=$(yq -r '.agentfactory.harnesses.claude.cli' "$CONFIG_FILE")

# Skills
export SKILL_SPEC_CREATION=$(yq -r '.agentfactory.skills.spec_creation' "$CONFIG_FILE")
export SKILL_CODE_REVIEW=$(yq -r '.agentfactory.skills.code_review' "$CONFIG_FILE")
export SKILL_PR_CREATION=$(yq -r '.agentfactory.skills.pr_creation' "$CONFIG_FILE")
export SKILL_SPEC_VALIDATION=$(yq -r '.agentfactory.skills.spec_validation' "$CONFIG_FILE")