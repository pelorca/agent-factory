#!/usr/bin/env pwsh
# AgentFactory Installer - Windows

param(
    [string]$AgentFactoryRoot = "$env:USERPROFILE\AgentFactory",
    [string]$RepoRoot = (Split-Path (Split-Path $PSScriptRoot))
)

Write-Host "🚀 Instalando AgentFactory em $AgentFactoryRoot" -ForegroundColor Green

function Check-Deps {
    $deps = @("fswatch", "yq", "jq", "git")
    $missing = @()

    foreach ($dep in $deps) {
        if (-not (Get-Command $dep -ErrorAction SilentlyContinue)) {
            $missing += $dep
        }
    }

    if ($missing.Count -gt 0) {
        Write-Host "⚠️  Dependências faltando: $($missing -join ', ')" -ForegroundColor Yellow
        Write-Host "   Instale com: winget install $($missing -join ' ')" -ForegroundColor Yellow
        $confirm = Read-Host "Continuar mesmo assim? (y/n)"
        if ($confirm -ne 'y') { exit 1 }
    }

    foreach ($cli in @("kiro", "gh", "claude")) {
        if (-not (Get-Command $cli -ErrorAction SilentlyContinue)) {
            Write-Host "⚠️  $cli não encontrado no PATH" -ForegroundColor Yellow
        }
    }
}

function Create-Structure {
    $dirs = @("engine", "specs\pending", "specs\approved", "specs\done", "specs\review", "specs\archive",
              "harnesses\kiro", "harnesses\copilot", "harnesses\claude", "skills", "hooks", "logs")
    foreach ($dir in $dirs) {
        New-Item -ItemType Directory -Force -Path "$AgentFactoryRoot\$dir" | Out-Null
    }
}

function Copy-Files {
    Copy-Item -Recurse -Force "$RepoRoot\engine\*" "$AgentFactoryRoot\engine\"
    Copy-Item -Recurse -Force "$RepoRoot\harnesses\*" "$AgentFactoryRoot\harnesses\"
    Copy-Item -Recurse -Force "$RepoRoot\hooks\*" "$AgentFactoryRoot\hooks\"
    Copy-Item "$RepoRoot\config.yaml" "$AgentFactoryRoot\"
}

function Create-Services {
    if (-not (Get-Command nssm -ErrorAction SilentlyContinue)) {
        Write-Host "⚠️  NSSM não encontrado. Instale: winget install nssm" -ForegroundColor Yellow
        Write-Host "   Watchers precisarão ser iniciados manualmente." -ForegroundColor Yellow
        return
    }

    foreach ($harness in @("kiro", "copilot", "claude")) {
        $serviceName = "AgentFactory-$harness"
        $scriptPath = "$AgentFactoryRoot\harnesses\$harness\watcher.ps1"
        $wrapperPath = "$AgentFactoryRoot\harnesses\$harness\service-wrapper.ps1"

        @"
`$env:AGENTFACTORY_ROOT = "$AgentFactoryRoot"
& "`$AgentFactoryRoot\harnesses\$harness\watcher.ps1"
"@ | Set-Content $wrapperPath

        & nssm install $serviceName "powershell.exe" "-ExecutionPolicy Bypass -File `"$wrapperPath`""
        & nssm set $serviceName AppEnvironmentExtra "AGENTFACTORY_ROOT=$AgentFactoryRoot"
        & nssm set $serviceName Description "AgentFactory $harness Watcher"
        & nssm set $serviceName AppStdout "$AgentFactoryRoot\logs\$harness.log"
        & nssm set $serviceName AppStderr "$AgentFactoryRoot\logs\$harness.error.log"
        & nssm start $serviceName

        Write-Host "✅ Serviço $serviceName criado e iniciado" -ForegroundColor Green
    }
}

function Setup-Env {
    [Environment]::SetEnvironmentVariable("AGENTFACTORY_ROOT", $AgentFactoryRoot, "User")
    Write-Host "✅ AGENTFACTORY_ROOT adicionado às variáveis de ambiente do usuário" -ForegroundColor Green
}

function Setup-Profile {
    $profilePath = $PROFILE
    if (-not (Test-Path $profilePath)) {
        New-Item -ItemType File -Force -Path $profilePath | Out-Null
    }
    if (-not (Get-Content $profilePath -Raw -ErrorAction SilentlyContinue) -like "*AGENTFACTORY_ROOT*") {
        "`$env:AGENTFACTORY_ROOT = `"$AgentFactoryRoot`"" | Add-Content $profilePath
        Write-Host "✅ AGENTFACTORY_ROOT adicionado ao PowerShell Profile" -ForegroundColor Green
    }
}

Check-Deps
Create-Structure
Copy-Files
Create-Services
Setup-Env
Setup-Profile

Write-Host ""
Write-Host "✅ Instalação completa!" -ForegroundColor Green
Write-Host "📁 Specs em: $AgentFactoryRoot\specs\pending\" -ForegroundColor Cyan
Write-Host "🔧 Serviços Windows: AgentFactory-kiro, AgentFactory-copilot, AgentFactory-claude" -ForegroundColor Cyan
Write-Host "📝 Logs em: $AgentFactoryRoot\logs\" -ForegroundColor Cyan
Write-Host ""
Write-Host "🚀 Para testar:" -ForegroundColor Yellow
Write-Host "   Copy-Item sua-spec.yaml $AgentFactoryRoot\specs\pending\" -ForegroundColor Yellow
Write-Host "   Move-Item $AgentFactoryRoot\specs\pending\sua-spec.yaml $AgentFactoryRoot\specs\approved\" -ForegroundColor Yellow
Write-Host ""
Write-Host "🔄 Para reiniciar watchers: Restart-Service AgentFactory-kiro, AgentFactory-copilot, AgentFactory-claude" -ForegroundColor Yellow