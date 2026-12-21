> ⚠️ Documento histórico da visão original. O desenho vigente está nos docs 09–11 e o estado real do código em `docs/11-estado-da-implementacao.md`.

# Notificações Desktop

## Visão geral

Notificações nativas por plataforma para todos os eventos do pipeline:

| Evento | Título | Som |
|--------|--------|-----|
| Spec aprovada | Spec Aprovada | default |
| Stage concluído | Stage Concluído | default |
| Stage com erro | ERRO no Stage | Basso (alerta) |
| PR criado | PR Criado | default |

## Implementação

### Mac
Usa `osascript` (nativo do macOS), zero dependência externa:
```bash
osascript -e 'display notification "msg" with title "AgentFactory"'
```

### Windows
Tenta `BurntToast` primeiro (se instalado), fallback para `Windows.Forms.NotifyIcon` (nativo, sem dependência).

## Arquivos

| Arquivo | Descrição |
|---------|-----------|
| `engine/notify.sh` | Notificação Mac/Linux (bash) |
| `engine/notify.ps1` | Notificação Windows (PowerShell) |
| `hooks/on-spec-approved.sh` / `.ps1` | Notifica quando spec aprovada |
| `hooks/on-stage-complete.sh` / `.ps1` | Notifica quando stage conclui |
| `hooks/on-stage-error.sh` / `.ps1` | Notifica erro (som de alerta) |
| `hooks/on-pr-created.sh` / `.ps1` | Notifica PR criado |

## Como testar

### Mac
```bash
source engine/notify.sh
notify "Teste" "Notificação funcionando"
```

### Windows
```powershell
. engine/notify.ps1
Notify "Teste" "Notificação funcionando"
```

## Instaladores

Ambos os installers (`install-mac.sh` e `install-windows.ps1`) copiam `engine/notify.sh` / `notify.ps1` automaticamente.
