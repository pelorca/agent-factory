#!/bin/bash
# Notificação desktop - Mac/Linux
# Mac: osascript (nativo)
# Linux: notify-send (se disponível)

log() { echo "[$(date '+%H:%M:%S')] [notify] $1"; }

notify() {
    local title="$1"
    local message="$2"
    local sound="${3:-default}"

    # Mac - osascript
    if command -v osascript &> /dev/null; then
        osascript -e "display notification \"$message\" with title \"$title\" subtitle \"AgentFactory\" sound name \"$sound\"" 2>/dev/null || true
        log "Notificação enviada (Mac): $title"
        return 0
    fi

    # Linux - notify-send
    if command -v notify-send &> /dev/null; then
        notify-send -t 5000 -a "AgentFactory" "$title" "$message" 2>/dev/null || true
        log "Notificação enviada (Linux): $title"
        return 0
    fi

    log "Nenhuma ferramenta de notificação encontrada"
    return 1
}