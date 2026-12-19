# Tabela de Requisitos x Implementado

## Requisitos Funcionais

| # | Requisito | Status | Implementação |
|---|-----------|--------|---------------|
| RF01 | 3 harness disponíveis (Kiro, Copilot, Claude) | ✅ | Pastas `harnesses/{kiro,copilot,claude}` com invoke e watcher |
| RF02 | Qualquer harness pode ser entry point | ✅ | Campo `entry_point` na spec YAML |
| RF03 | Spec define harness por etapa | ✅ | Campo `harness` por stage na spec |
| RF04 | Modelo definido por etapa | ✅ | Campo `model` por stage na spec |
| RF05 | Auto-trigger obrigatório (não opcional) | ✅ | Watchers rodando como serviços/LaunchAgents |
| RF06 | Kiro e Copilot têm hooks próprios | ✅ | Watchers nativos por harness (fswatch / FileSystemWatcher) |
| RF07 | Skills injection points | ✅ | Comentados na spec + `config.yaml` + `load-skills.sh/.ps1` |
| RF08 | Suporte Mac e Windows | ✅ | Arquivos `.sh` (Mac) + `.ps1` (Windows) paralelos |
| RF09 | Installers por plataforma | ✅ | `install-mac.sh` + `install-windows.ps1` |
| RF10 | Loop contínuo dos 4 agentes | ✅ | Watchers detectam trigger_files e avançam pipeline |
| RF11 | Goldfish review (sem contexto do dev) | ✅ | Prompt template Claude instrui review apenas spec + código |
| RF12 | Commit + PR ao final | ✅ | Stage `pr_creation` + hook `on-pr-created` |
| RF13 | Spec arquivada após PR | ✅ | Hook move spec para `specs/archive/` |

## Requisitos Não-Funcionais

| # | Requisito | Status | Implementação |
|---|-----------|--------|---------------|
| RNF01 | Dual platform (dev Windows, prod Mac) | ✅ | Scripts bash + PowerShell, paths Unix/Windows |
| RNF02 | Git versionado | ✅ | Repositório em `D:\agent-factory`, branch `main` |
| RNF03 | Logs separados por harness | ✅ | LaunchAgents/NSSM configuram stdout/stderr separados |
| RNF04 | Estado persistente | ✅ | `engine/state.json` armazena stage atual |
| RNF05 | Execução manual possível | ✅ | `runner.sh` / `runner.ps1` aceitam spec e stage |

## Arquivos por Componente

| Componente | Arquivo Mac | Arquivo Windows |
|------------|-------------|-----------------|
| Engine runner | `engine/runner.sh` | `engine/runner.ps1` |
| Engine config | `engine/load-config.sh` | `engine/load-config.ps1` |
| Engine skills | `engine/load-skills.sh` | `engine/load-skills.ps1` |
| Kiro invoke | `harnesses/kiro/invoke.sh` | `harnesses/kiro/invoke.ps1` |
| Kiro watcher | `harnesses/kiro/watcher.sh` | `harnesses/kiro/watcher.ps1` |
| Copilot invoke | `harnesses/copilot/invoke.sh` | `harnesses/copilot/invoke.ps1` |
| Copilot watcher | `harnesses/copilot/watcher.sh` | `harnesses/copilot/watcher.ps1` |
| Claude invoke | `harnesses/claude/invoke.sh` | `harnesses/claude/invoke.ps1` |
| Claude watcher | `harnesses/claude/watcher.sh` | `harnesses/claude/watcher.ps1` |
| Hook spec-approved | `hooks/on-spec-approved.sh` | `hooks/on-spec-approved.ps1` |
| Hook stage-complete | `hooks/on-stage-complete.sh` | `hooks/on-stage-complete.ps1` |
| Hook pr-created | `hooks/on-pr-created.sh` | `hooks/on-pr-created.ps1` |
| Installer | `install/install-mac.sh` | `install/install-windows.ps1` |

## Git Status

- Repositório: `https://github.com/pelorca/agent-factory`
- Branch: `main`
- Último commit: `feat: AgentFactory complete` (18 files, 951 insertions)

## Como Evoluir

### Adicionar novo harness
1. Criar pasta `harnesses/<novo>/`
2. Criar `invoke.sh` / `invoke.ps1` (segue template existente)
3. Criar `watcher.sh` / `watcher.ps1` (segue template existente)
4. Criar `prompt-template.md`
5. Adicionar entrada em `config.yaml` na seção `harnesses`

### Adicionar nova skill
1. Criar pasta `skills/<nome-da-skill>/`
2. Criar `main.sh` (Mac) ou `main.ps1` (Windows)
3. Configurar em `config.yaml` na seção `skills`
4. Referenciar na spec YAML via campo `skill` por stage

### Adicionar novo tipo de hook
1. Criar `hooks/on-<evento>.sh` / `.ps1`
2. Chamar do watcher ou invoke conforme necessário
3. Documentar em `config.yaml` seção `hooks`
