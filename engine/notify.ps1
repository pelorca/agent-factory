#!/usr/bin/env pwsh
# Notificação desktop - Windows
# Usa Windows Forms ou BurntToast se disponível

function Log { Write-Host "[$(Get-Date -Format 'HH:mm:ss')] [notify] $args" }

function Notify($title, $message, $sound = "default") {
    # Tenta BurntToast primeiro (moderno, Windows 10/11)
    if (Get-Module -ListAvailable -Name BurntToast -ErrorAction SilentlyContinue) {
        Import-Module BurntToast -ErrorAction SilentlyContinue
        if (Get-Command New-BurntToastNotification -ErrorAction SilentlyContinue) {
            New-BurntToastNotification -Text $title, $message -AppId "AgentFactory"
            Log "Notificação enviada (BurntToast): $title"
            return
        }
    }

    # Fallback: Windows Forms (nativo, sem dependência externa)
    try {
        Add-Type -AssemblyName System.Windows.Forms
        $notify = New-Object System.Windows.Forms.NotifyIcon
        $notify.Icon = [System.Drawing.SystemIcons]::Information
        $notify.BalloonTitle = $title
        $notify.BalloonText = $message
        $notify.BalloonTipIcon = "Info"
        $notify.Visible = $true
        $notify.ShowBalloonTip(5000)
        Start-Sleep -Milliseconds 100
        $notify.Dispose()
        Log "Notificação enviada (WinForms): $title"
        return
    } catch {
        Log "Não foi possível enviar notificação: $($_.Exception.Message)"
    }
}