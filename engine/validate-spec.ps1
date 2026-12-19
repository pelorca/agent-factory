#!/usr/bin/env pwsh
# Valida estrutura da spec YAML antes de iniciar pipeline
# Windows

param(
    [Parameter(Mandatory=$true)]
    [string]$SpecFile
)

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [validate-spec] $args" }

if (-not (Test-Path $SpecFile)) {
    Log "ERRO: Spec file não encontrado: $SpecFile"
    exit 1
}

$Errors = 0

# Verifica campos obrigatórios
$fields = @("spec_id", "title", "entry_point", "default_model", "stages")
foreach ($field in $fields) {
    $val = (Get-Content $SpecFile -Raw | yq -r ".$field")
    if (-not $val -or $val -eq "null") {
        Log "ERRO: Campo obrigatório ausente: $field"
        $Errors++
    }
}

# Verifica entry_point
$entryPoint = (Get-Content $SpecFile -Raw | yq -r '.entry_point')
if (@("kiro", "copilot", "claude") -notcontains $entryPoint) {
    Log "ERRO: entry_point inválido: $entryPoint (deve ser kiro|copilot|claude)"
    $Errors++
}

# Verifica stages
$stageCount = (Get-Content $SpecFile -Raw | yq -r '.stages | length')
if (-not $stageCount -or $stageCount -eq 0 -or $stageCount -eq "null") {
    Log "ERRO: Spec deve ter pelo menos um stage"
    $Errors++
} else {
    for ($i = 0; $i -lt $stageCount; $i++) {
        $prefix = ".stages[$i]"
        $stageFields = @("name", "harness", "input", "output", "trigger_file", "next")
        foreach ($field in $stageFields) {
            $val = (Get-Content $SpecFile -Raw | yq -r "$prefix.$field")
            if (-not $val -or $val -eq "null") {
                Log "ERRO: Stage[$i] campo obrigatório ausente: $field"
                $Errors++
            }
        }
        $harness = (Get-Content $SpecFile -Raw | yq -r "$prefix.harness")
        if (@("kiro", "copilot", "claude") -notcontains $harness) {
            Log "ERRO: Stage[$i] harness inválido: $harness"
            $Errors++
        }
    }
}

if ($Errors -gt 0) {
    Log "ERRO: $Errors erro(s) encontrado(s) na spec"
    exit 1
}

Log "Spec válida: $SpecFile"
exit 0