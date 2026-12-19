#!/usr/bin/env pwsh
# Carrega skills definidas no config

function Get-SkillCmd($skillKey) {
    $skillVar = "SKILL_$($skillKey.ToUpper())"
    $skillValue = $env:$skillVar

    if ($skillValue -and $skillValue -ne "null") {
        if (Test-Path "$AGENTFACTORY_ROOT/skills/$skillValue/main.ps1") {
            return "$AGENTFACTORY_ROOT/skills/$skillValue/main.ps1"
        } elseif (Get-Command $skillValue -ErrorAction SilentlyContinue) {
            return $skillValue
        } else {
            return "skill:$skillValue"
        }
    }
}

function Find-SpecForTrigger($triggerFile) {
    Get-ChildItem "$SPECS_DIR" -Filter "*.yaml" -Recurse |
        Where-Object { $_ | Select-String -Pattern $triggerFile } |
        Select-Object -First 1 -ExpandProperty FullName
}

function Get-CurrentStage($specFile) {
    $stateFile = "$AGENTFACTORY_ROOT/engine/state.json"
    if (Test-Path $stateFile) {
        $state = Get-Content $stateFile | ConvertFrom-Json
        return $state.current_stage ?? "spec_refinement"
    } else {
        return (Get-Content $specFile -Raw | yq -r '.stages[0].name')
    }
}

function Get-SkillsForStage($specFile, $stageName) {
    Get-Content $specFile -Raw | yq -r ".stages[] | select(.name == \"$stageName\") | .skill // \"\""
}