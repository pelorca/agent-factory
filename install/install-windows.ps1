#!/usr/bin/env pwsh
# AgentFactory Installer - Windows (wrapper para binário Go)

param(
    [string]$AgentFactoryRoot = "$env:USERPROFILE\AgentFactory"
)

$env:AGENTFACTORY_ROOT = $AgentFactoryRoot
$RepoRoot = (Split-Path (Split-Path $PSScriptRoot))

Write-Host "🚀 Instalando AgentFactory em $AgentFactoryRoot" -ForegroundColor Green

if (Get-Command go -ErrorAction SilentlyContinue) {
    Push-Location "$RepoRoot\install"
    & go build -o "$RepoRoot\agentfactory-install.exe" ./install.go
    & "$RepoRoot\agentfactory-install.exe" $AgentFactoryRoot
    Pop-Location
} else {
    Write-Host "⚠️  Go não encontrado. Execute manualmente após instalar Go:" -ForegroundColor Yellow
    Write-Host "   cd $RepoRoot\install && go run install.go $AgentFactoryRoot" -ForegroundColor Yellow
}