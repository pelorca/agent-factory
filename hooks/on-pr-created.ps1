#!/usr/bin/env pwsh
# Hook: Executado quando PR é criado
# Windows

param([string]$PrUrl, [string]$SpecFile)

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
. "$AGENTFACTORY_ROOT/engine/load-config.ps1"
. "$AGENTFACTORY_ROOT/engine/notify.ps1"

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [hook:pr-created] $args" }

Log "PR criado: $PrUrl para spec: $SpecFile"

$archiveDir = "$SPECS_DIR/archive"
New-Item -ItemType Directory -Force -Path $archiveDir | Out-Null
Move-Item $SpecFile $archiveDir

Log "Spec arquivada em: $archiveDir/$(Split-Path $SpecFile -Leaf)"

# Notifica desktop
Notify "PR Criado" $PrUrl

@{
    pr_url = $PrUrl
    spec_archived = $SpecFile
    completed_at = Get-Date -Format u
} | ConvertTo-Json | Set-Content "$AGENTFACTORY_ROOT/engine/state.json"