#!/usr/bin/env pwsh
# AgentFactory Installer - Windows (wrapper para binário Go)
param(
    [string]$AgentFactoryRoot = "$env:USERPROFILE\AgentFactory"
)

$ErrorActionPreference = 'Stop'
$AgentFactoryRoot = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($AgentFactoryRoot)
$RepoRoot = Split-Path -Parent $PSScriptRoot
$Go = Get-Command go -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1
if (-not $Go) {
    throw 'Go não encontrado no PATH. Instale o Go e execute este script novamente.'
}

$TempDir = Join-Path ([IO.Path]::GetTempPath()) ('agentfactory-install-' + [Guid]::NewGuid().ToString('N'))
$Installer = Join-Path $TempDir 'agentfactory-install.exe'
$PreviousRoot = $env:AGENTFACTORY_ROOT
$PreviousRepo = $env:AGENTFACTORY_REPO_ROOT

$null = New-Item -ItemType Directory -Path $TempDir
try {
    $env:AGENTFACTORY_ROOT = $AgentFactoryRoot
    $env:AGENTFACTORY_REPO_ROOT = $RepoRoot
    Push-Location -LiteralPath $PSScriptRoot
    try {
        & $Go.Source build -o $Installer ./install.go
        if ($LASTEXITCODE -ne 0) { throw 'Falha ao compilar o instalador do AgentFactory.' }
        & $Installer
        if ($LASTEXITCODE -ne 0) { throw 'A instalação do AgentFactory não foi concluída.' }
    } finally {
        Pop-Location
    }
} finally {
    $env:AGENTFACTORY_ROOT = $PreviousRoot
    $env:AGENTFACTORY_REPO_ROOT = $PreviousRepo
    Remove-Item -LiteralPath $TempDir -Recurse -Force
}
