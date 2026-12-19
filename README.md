# AgentFactory

Fábrica de agentes multi-harness (Kiro, Copilot, Claude) para desenvolvimento dirigido por specs.

## Arquitetura

```
┌─────────────┐     ┌─────────────┐     ┌─────────────┐     ┌─────────────┐     ┌─────────────┐
│  spec_writer│────▶│   watcher   │────▶│  developer  │────▶│  reviewer   │────▶│  pr_manager │
│  (qualquer) │     │ (auto-trigger)     │ (harness/spec)    │ (goldfish)  │     │  (commit)   │
└─────────────┘     └─────────────┘     └─────────────┘     └─────────────┘     └─────────────┘
```

- **Spec-driven**: Cada feature é uma spec YAML que define todo o pipeline
- **Multi-harness**: Cada stage roda no harness especificado (Kiro/Copilot/Claude)
- **Auto-trigger**: Watchers por harness monitoram `trigger_files` e executam automaticamente
- **Skills injection**: Suas skills customizadas injetadas via config

## Instalação

### Mac/Linux
```bash
cd /d/agent-factory
./install/install-mac.sh ~/AgentFactory
```

### Windows
```powershell
cd D:\agent-factory
.\install\install-windows.ps1 -AgentFactoryRoot $env:USERPROFILE\AgentFactory
```

## Uso

1. **Crie uma spec** em `specs/pending/minha-feature.yaml` (baseie-se no exemplo)
2. **Aprove a spec** movendo para `specs/approved/`:
   ```bash
   mv specs/pending/minha-feature.yaml specs/approved/
   ```
3. **Pipeline executa automaticamente**:
   - Watcher do harness do stage 1 detecta trigger_file
   - Executa stage, cria trigger_file do próximo
   - Watcher do próximo harness pega e continua
   - Até PR criado e spec arquivada

## Estrutura de Spec

```yaml
spec_id: "feature-xyz"
title: "Descrição"
entry_point: "kiro"              # harness inicial
default_model: "kiro/sonnet-4"   # modelo default

stages:
  - name: "stage_name"
    harness: "kiro|copilot|claude"
    model: "harness/model"       # opcional, sobrescreve default
    skill: "skill_key"           # opcional, usa skill do config
    input: "caminho/input"
    output: "caminho/output"
    trigger_file: "caminho/.done"  # arquivo que dispara próximo stage
    next: "proximo_stage"        # null = fim
```

## Skills

Configure em `config.yaml`:

```yaml
skills:
  spec_creation: "minha-skill-spec-creator"
  code_review: "minha-skill-goldfish-review"
  pr_creation: "minha-skill-pr-manager"
  spec_validation: "minha-skill-spec-validator"
```

Coloque suas skills em `skills/<nome>/main.sh` (Mac) ou `main.ps1` (Windows).

## Watchers (Auto-trigger)

Cada harness tem seu watcher que roda como serviço:

- **Mac**: LaunchAgents (`~/Library/LaunchAgents/com.agentfactory.*.plist`)
- **Windows**: Serviços NSSM (`AgentFactory-kiro`, `AgentFactory-copilot`, `AgentFactory-claude`)

Logs em `logs/<harness>.log`.

## Comandos Úteis

```bash
# Mac - Ver logs
tail -f ~/AgentFactory/logs/kiro.log

# Mac - Reiniciar watcher
launchctl kickstart -k gui/$(id -u)/com.agentfactory.kiro

# Windows - Ver logs
Get-Content ~/AgentFactory/logs/kiro.log -Wait

# Windows - Reiniciar watcher
Restart-Service AgentFactory-kiro

# Executar pipeline manualmente
./engine/runner.sh specs/approved/minha-feature.yaml
```

## Exemplo Completo

Veja `specs/pending/example-feature.yaml` para um pipeline completo:
1. `spec_refinement` (Claude Opus) - Refina spec
2. `backend_impl` (Kiro Sonnet) - Backend
3. `frontend_impl` (Copilot GPT-4o) - Frontend  
4. `goldfish_review` (Claude Sonnet) - Review sem contexto
5. `pr_creation` (Claude Haiku) - Commit + PR