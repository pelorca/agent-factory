> ⚠️ Documento histórico da visão original. O desenho vigente está nos docs 09–11 e o estado real do código em `docs/11-estado-da-implementacao.md`.

# Tabela de Requisitos x Implementado

## Requisitos Funcionais

| # | Requisito | Status | Implementação |
|---|-----------|--------|---------------|
| RF01 | 3 harness disponíveis (Kiro, Copilot, Claude) | ✅ | Pastas `harnesses/{kiro,copilot,claude}` com prompt-template.md |
| RF02 | Qualquer harness pode ser entry point | ✅ | Campo `entry_point` na spec YAML |
| RF03 | Spec define harness por etapa | ✅ | Campo `harness` por stage na spec |
| RF04 | Modelo definido por etapa | ✅ | Campo `model` por stage na spec |
| RF05 | Auto-trigger obrigatório | ✅ | Watchers monitoram trigger_files |
| RF06 | Kiro e Copilot têm hooks próprios | ✅ | Binário Go `agentfactory-hooks` com subcomandos |
| RF07 | Skills injection points | ✅ | Campo `skills` na spec YAML + `internal/spec` |
| RF08 | Suporte Mac e Windows | ✅ | Binário Go compila para ambos (GOOS=darwin/windows) |
| RF09 | Installers por plataforma | ✅ | `install-mac.sh` / `install-windows.ps1` (wrappers Go) |
| RF10 | Loop contínuo dos 4 agentes | ✅ | Watchers + pipeline de stages |
| RF11 | Goldfish review (sem contexto do dev) | ✅ | Prompt template instrui review apenas spec + código |
| RF12 | Commit + PR ao final | ✅ | Hook `on-pr-created` (git add/commit/push + gh pr create) |
| RF13 | Spec arquivada após PR | ✅ | Hook move spec para `specs/archive/` |
| RF14 | Múltiplas specs simultâneas | ✅ | Comando `multi-run` com goroutines (máx 5 concorrentes) |
| RF15 | Recuperação de falha com retry | ✅ | Campo `max_retries` por stage + estado por spec |
| RF16 | Pausa entre stages | ✅ | Campo `pause_before_next` + arquivo `.resume` |

## Requisitos Não-Funcionais

| # | Requisito | Status | Implementação |
|---|-----------|--------|---------------|
| RNF01 | Dual platform (Mac + Windows) | ✅ | Binário Go único, compilado para ambos |
| RNF02 | Git versionado | ✅ | Repositório no GitHub, branch `main` |
| RNF03 | Estado por spec (não global) | ✅ | Arquivo `.state.json` dentro da pasta de cada spec |
| RNF04 | Logs separados por harness | ✅ | LaunchAgents/NSSM configuram stdout/stderr separados |
| RNF05 | Execução manual possível | ✅ | `agentfactory run <spec>` |
| RNF06 | Self-check de integridade | ✅ | `agentfactory test` |

## Pacotes Internos Go

| Pacote | Responsabilidade |
|--------|-----------------|
| `cmd/agentfactory` | Entry point CLI (run, multi-run, test) |
| `internal/spec` | Parsing e validação de spec YAML |
| `internal/state` | Estado por spec (.state.json) |
| `internal/runner` | Execução de pipeline de estágios |
| `internal/watcher` | (planejado) File watchers |
| `internal/hooks` | (planejado) Hooks de ciclo de vida |
| `internal/notify` | (planejado) Notificações desktop |
| `internal/status` | (planejado) Status centralizado |
| `internal/recovery` | (planejado) Recuperação de falha |
| `internal/cleanup` | (planejado) Limpeza de logs |
| `internal/config` | (planejado) Configuração global |

## Arquivos por Componente

| Componente | Arquivo |
|------------|---------|
| Entry point | `go-agentfactory/cmd/agentfactory/main.go` |
| Spec parsing | `go-agentfactory/internal/spec/spec.go` |
| State management | `go-agentfactory/internal/state/state.go` |
| Pipeline runner | `go-agentfactory/internal/runner/runner.go` |
| Installer Go | `install/install.go` |
| Installer Mac | `install/install-mac.sh` |
| Installer Windows | `install/install-windows.ps1` |
| Specs example | `specs/pending/example-feature.yaml` |

## Git Status

- Repositório: `https://github.com/pelorca/agent-factory`
- Branch: `main`
- Último commit: `feat: suporte a múltiplas specs simultâneas`

## Como Evoluir

### Adicionar novo pacote interno
1. Criar pasta `internal/<nome>/`
2. Criar arquivo `<nome>.go` com package `<nome>`
3. Importar em `cmd/agentfactory/main.go` ou em outros pacotes internos

### Adicionar novo comando CLI
1. Adicionar caso no `switch` em `main.go`
2. Criar função `cmd<Nome>()`
3. Atualizar a lista de comandos no help
