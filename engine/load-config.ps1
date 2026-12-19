#!/usr/bin/env pwsh
# Carrega config.yaml e exporta variáveis

$CONFIG_FILE = "$AGENTFACTORY_ROOT/config.yaml"

if (-not (Test-Path $CONFIG_FILE)) {
    Write-Error "[$(Get-Date -Format 'HH:mm:ss')] [config] Arquivo não encontrado: $CONFIG_FILE"
    exit 1
}

$config = Get-Content $CONFIG_FILE -Raw | yq -o=json | ConvertFrom-Json

$env:SPECS_DIR = $config.agentfactory.specs_dir -replace '\{\{AGENTFACTORY_ROOT\}\}', $AGENTFACTORY_ROOT
$env:KIRO_CLI = $config.agentfactory.harnesses.kiro.cli
$env:COPILOT_CLI = $config.agentfactory.harnesses.copilot.cli
$env:CLAUDE_CLI = $config.agentfactory.harnesses.claude.cli

$env:SKILL_SPEC_CREATION = $config.agentfactory.skills.spec_creation
$env:SKILL_CODE_REVIEW = $config.agentfactory.skills.code_review
$env:SKILL_PR_CREATION = $config.agentfactory.skills.pr_creation
$env:SKILL_SPEC_VALIDATION = $config.agentfactory.skills.spec_validation