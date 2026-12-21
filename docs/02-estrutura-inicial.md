> ⚠️ Documento histórico da visão original. O desenho vigente está nos docs 09–11 e o estado real do código em `docs/11-estado-da-implementacao.md`.

# Estrutura Inicial - AgentFactory

## Arquitetura (Monolito Go com Pacotes Internos)

O AgentFactory é distribuído como um único binário Go (`agentfactory`), mas o código interno é organizado em pacotes com responsabilidades únicas para facilitar manutenção:

```
go-agentfactory/
├── cmd/agentfactory/          → Entry point CLI (run, multi-run, test)
├── internal/spec/             → Parsing e validação de spec YAML
├── internal/state/            → Gerenciamento de estado por spec (.state.json)
├── internal/runner/           → Execução de pipeline de estágios
├── internal/watcher/          → (planejado) File watchers por harness
├── internal/hooks/            → (planejado) Hooks de ciclo de vida
├── internal/notify/           → (planejado) Notificações desktop
├── internal/status/           → (planejado) Status centralizado
├── internal/recovery/         → (planejado) Recuperação de falha
├── internal/cleanup/          → (planejado) Limpeza de logs e specs
└── internal/config/           → (planejado) Configuração global
```

## Diretório de Trabalho

```
AgentFactory/
├── agentfactory               # Binário Go monolito (compilado pelo instalador)
├── agentfactory-install       # Instalador Go (compilado pelo instalador)
├── go-agentfactory/           # Código fonte Go
│   ├── cmd/agentfactory/      → Entry point CLI
│   ├── internal/              → Pacotes com responsabilidade única
│   └── go.mod                 # Módulo Go
├── config.yaml                # Configuração global (skills, harnesses, etc.)
├── specs/                     # Pasta de specs
│   ├── pending/               # Novas specs aguardando execução
│   ├── approved/              # Specs aprovadas (disparo automático)
│   ├── done/                  # Output dos stages concluídos
│   ├── review/                # Output do goldfish review
│   ├── archive/               # Specs arquivadas (concluídas)
│   ├── pause/                 # Arquivos de pausa entre stages
│   └── error/                 # Specs com erro
├── skills/                    # Skills customizadas do usuário
├── hooks/                     # Binário agentfactory-hooks (gerado pelo instalador)
├── logs/                      # Logs de execução
├── install/                   # Installers (wrapper .sh/.ps1 + install.go)
└── docs/                      # Documentação
```

## Spec YAML - Estrutura

```yaml
spec_id: "feature-xyz"
title: "Descrição da feature"
entry_point: "kiro|copilot|claude"
default_model: "kiro/sonnet-4"

skills:
  spec_creation: "minha-skill-spec-creator"
  code_review: "minha-skill-goldfish-review"
  pr_creation: "minha-skill-pr-manager"
  spec_validation: "minha-skill-spec-validator"

stages:
  - name: "nome-do-stage"
    harness: "kiro|copilot|claude"
    model: "harness/modelo"
    max_retries: 3
    skill: "skill_key"
    input: "caminho/do/input"
    output: "caminho/do/output"
    trigger_file: "caminho/.done"
    pause_before_next: true
    next: "proximo_stage"
```

## Multi-Specs Simultâneas

O AgentFactory suporta execução de múltiplas specs simultâneas usando o comando `multi-run`:

```bash
agentfactory multi-run
```

Este comando:
1. Lê todas as specs em `specs/pending/`
2. Executa cada spec em uma goroutine separada (máximo 5 concorrentes)
3. Cada spec tem seu próprio estado (.state.json)
4. Reporta o resultado de cada spec individualmente

Exemplo de saída:
```
[multi-run] Encontradas 3 specs pendentes.
✅ feature-a.yaml: concluído com sucesso
❌ feature-b.yaml: erro no pipeline: ...
✅ feature-c.yaml: concluído com sucesso
[multi-run] Todas as specs foram processadas.
```

## Comandos

| Comando | Propósito |
|---------|-----------|
| `agentfactory run <spec>` | Executa uma única spec |
| `agentfactory multi-run` | Executa múltiplas specs em paralelo |
| `agentfactory test` | Self-check de integridade |
