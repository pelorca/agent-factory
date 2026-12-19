#!/usr/bin/env pwsh
# State lock - previne race condition entre watchers
# Windows

$AGENTFACTORY_ROOT = $env:AGENTFACTORY_ROOT
$LOCK_FILE = "$AGENTFACTORY_ROOT\engine\state.lock"
$STATE_FILE = "$AGENTFACTORY_ROOT\engine\state.json"
$TIMEOUT = 30

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [state-lock] $args" }

function Acquire-Lock {
    $start = Get-Date
    while ($true) {
        try {
            New-Item -ItemType Directory -Path $LOCK_FILE -ErrorAction Stop | Out-Null
            return $true
        } catch {
            $now = Get-Date
            if ((New-TimeSpan -Start $start -End $now).TotalSeconds -gt $TIMEOUT) {
                Log "ERRO: Timeout aguardando lock ($TIMEOUTs)"
                return $false
            }
            Start-Sleep -Milliseconds 500
        }
    }
}

function Release-Lock {
    Remove-Item -Recurse -Force $LOCK_FILE -ErrorAction SilentlyContinue
}

function Is-Locked {
    Test-Path $LOCK_FILE -PathType Container
}

function With-Lock {
    param([scriptblock]$ScriptBlock)
    if (-not (Acquire-Lock)) { exit 1 }
    try {
        & $ScriptBlock
    } finally {
        Release-Lock
    }
}