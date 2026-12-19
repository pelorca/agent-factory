# Estrutura Inicial - AgentFactory

## Árvore de Diretórios

```
agent-factory/
├── README.md
├── config.yaml                                    # Config global + skills injection points
├── engine/                                        # Core engine (agnóstico de harness)
│   ├── runner.sh                                  # Runner Mac/Linux (bash)
│   ├── runner.ps1                                 # Runner Windows (PowerShell)
│   ├── load-config.sh                             # Carrega config.yaml (bash)
│   ├── load-config.ps1                            # Carrega config.yaml (pwsh)
│   ├── load-skills.sh                             # Resolve skills (bash)
│   └── load-skills.ps1                            # Resolve skills (pwsh)
├── harnesses/                                     # Adapters por harness
│   ├── kiro/
│   │   ├── invoke.sh                              # Invoca Kiro CLI (bash)
│   │   ├── invoke.ps1                             # Invoca Kiro CLI (pwsh)
│   │   ├── watcher.sh                             # File watcher Mac (fswatch)
│   │   ├── watcher.ps1                            # File watcher Windows (FileSystemWatcher)
│   │   └── prompt-template.md                     # System prompt base
│   ├── copilot/
│   │   ├── invoke.sh                              # Invoca gh copilot CLI (bash)
│   │   ├── invoke.ps1                             # Invoca gh copilot CLI (pwsh)
│   │   ├── watcher.sh                             # File watcher Mac (fswatch)
│   │   ├── watcher.ps1                            # File watcher Windows (FileSystemWatcher)
│   │   └── prompt-template.md                     # System prompt base
│   └── claude/
│       ├── invoke.sh                              # Invoca Claude Code CLI (bash)
│       ├── invoke.ps1                             # Invoca Claude Code CLI (pwsh)
│       ├── watcher.sh                             # File watcher Mac (fswatch)
│       ├── watcher.ps1                            # File watcher Windows (FileSystemWatcher)
│       └── prompt-template.md                     # System prompt base (inclui goldfish review)
├── hooks/                                         # Hooks de ciclo de vida
│   ├── on-spec-approved.sh / .ps1                 # Executa quando spec aprovada
│   ├── on-stage-complete.sh / .ps1                # Executa quando stage completa
│   └── on-pr-created.sh / .ps1                    # Executa quando PR criado
├── install/                                       # Installers por plataforma
│   ├── install-mac.sh                             # Mac: cria LaunchAgents, cópia arquivos
│   └── install-windows.ps1                        # Windows: cria serviços NSSM, cópia arquivos
├── specs/
│   ├── pending/                                   # Novas specs aguardando aprovação
│   ├── approved/                                  # Specs aprovadas, aguardando execução
│   ├── done/                                      # Output dos stages concluídos
│   ├── review/                                    # Output do goldfish review
│   └── archive/                                   # Specs arquivadas após PR
├── skills/                                        # Skills customizadas do usuário (injection points)
│   └── <nome-da-skill>/main.sh ou main.ps1
└── docs/                                          # Documentação
    ├── 01-contexto-inicial.md
    ├── 02-estrutura-inicial.md
    └── 03-requisitos-implementados.md
```

## Spec YAML - Estrutura

```yaml
spec_id: "feature-xyz"
title: "Descrição da feature"
entry_point: "kiro|copilot|claude"        # Harness inicial
default_model: "kiro/sonnet-4"              # Modelo default

# Skills - descomentar e configurar
# skills:
#   spec_creation: "minha-skill-spec-creator"
#   code_review: "minha-skill-goldfish-review"
#   pr_creation: "minha-skill-pr-manager"
#   spec_validation: "minha-skill-spec-validator"

stages:
  - name: "nome-do-stage"
    harness: "kiro|copilot|claude"         # Harness responsável
    model: "harness/modelo"                 # Modelo específico (opcional)
    skill: "skill_key"                      # Skill injetada (opcional)
    input: "caminho/do/input"               # Arquivo ou diretório de input
    output: "caminho/do/output"             # Diretório de output
    trigger_file: "caminho/.done"           # Arquivo que dispara próximo stage
    next: "proximo_stage"                   # Nome do próximo stage ou null
```

## Config YAML

```yaml
agentfactory:
  root: "{{AGENTFACTORY_ROOT}}"
  specs_dir: "{{AGENTFACTORY_ROOT}}/specs"
  
  skills:
    spec_creation: ""
    code_review: ""
    pr_creation: ""
    spec_validation: ""
  
  harnesses:
    kiro:
      cli: "kiro"
      models: ["sonnet-4", "opus-4", "haiku-3.5"]
    copilot:
      cli: "gh copilot"
      models: ["gpt-4o", "gpt-4o-mini", "o1-preview"]
    claude:
      cli: "claude"
      models: ["opus-4", "sonnet-4", "haiku-3.5"]
  
  hooks:
    on_spec_approved: true
    on_stage_complete: true
    on_pr_created: true
```

## Exemplo de Spec Completa

Veja `specs/pending/example-feature.yaml` - pipeline de 5 stages:
1. `spec_refinement` (Claude Opus) - refina spec
2. `backend_impl` (Kiro Sonnet) - backend
3. `frontend_impl` (Copilot GPT-4o) - frontend
4. `goldfish_review` (Claude Sonnet) - review sem contexto do dev
5. `pr_creation` (Claude Haiku) - commit + PR
