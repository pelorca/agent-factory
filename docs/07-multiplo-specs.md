> ⚠️ Documento histórico da visão original. O desenho vigente está nos docs 09–11 e o estado real do código em `docs/11-estado-da-implementacao.md`.

# Múltiplas Specs Simultâneas - AgentFactory

## Visão Geral

O AgentFactory suporta execução de múltiplas specs simultâneas usando o comando `multi-run`. Cada spec roda de forma independente com seu próprio estado, permitindo que diferentes features sejam desenvolvidas em paralelo sem interferir umas nas outras.

## Como Funciona

### 1. Detecção de Specs Pendentes

O comando `multi-run` escaneia a pasta `specs/pending/` em busca de arquivos `.yaml`:

```bash
agentfactory multi-run
```

### 2. Execução Concorrente

Cada spec é executada em uma **goroutine separada**. Por padrão, no máximo 5 specs rodam simultaneamente (controlado por um canal bufferizado).

### 3. Estado Isolado por Spec

Cada spec tem seu próprio arquivo de estado `.state.json` dentro da sua própria pasta. Isso significa que:
- Spec A e Spec B podem estar em estágios diferentes ao mesmo tempo
- Uma falha na Spec A não afeta a Spec B
- O progresso de cada spec é independente

### 4. Relatório Individual

Ao final, o `multi-run` imprime o resultado de cada spec:

```
[multi-run] Encontradas 3 specs pendentes.
✅ feature-auth.yaml: concluído com sucesso
❌ feature-pagamento.yaml: erro no pipeline: erro no stage backend_impl
✅ feature-relatorio.yaml: concluído com sucesso
[multi-run] Todas as specs foram processadas.
```

## Exemplo de Uso

```bash
# 1. Coloque múltiplas specs em specs/pending/
cp feature-a.yaml specs/pending/
cp feature-b.yaml specs/pending/
cp feature-c.yaml specs/pending/

# 2. Execute todas em paralelo
agentfactory multi-run

# 3. Verifique o status de cada uma
ls specs/done/
ls specs/error/
```

## Exemplo de Spec com Múltiplas Specs

```yaml
# specs/pending/feature-a.yaml
spec_id: "feature-a"
title: "Feature A"
entry_point: "kiro"
default_model: "kiro/sonnet-4"
stages:
  - name: "backend_impl"
    harness: "kiro"
    model: "kiro/sonnet-4"
    input: "specs/pending/feature-a.yaml"
    output: "specs/done/feature-a/backend/"
    trigger_file: "specs/done/feature-a/backend/.done"
    next: "pr_creation"
  - name: "pr_creation"
    harness: "claude"
    model: "claude/haiku-3.5"
    input: "specs/done/feature-a/backend/"
    output: "pr:#1"
    trigger_file: "specs/archive/feature-a.yaml"
    next: null

# specs/pending/feature-b.yaml
spec_id: "feature-b"
title: "Feature B"
entry_point: "copilot"
default_model: "copilot/gpt-4o"
stages:
  - name: "frontend_impl"
    harness: "copilot"
    model: "copilot/gpt-4o"
    input: "specs/pending/feature-b.yaml"
    output: "specs/done/feature-b/frontend/"
    trigger_file: "specs/done/feature-b/frontend/.done"
    next: "pr_creation"
  - name: "pr_creation"
    harness: "claude"
    model: "claude/haiku-3.5"
    input: "specs/done/feature-b/backend/"
    output: "pr:#2"
    trigger_file: "specs/archive/feature-b.yaml"
    next: null
```

## Limites e Considerações

| Aspecto | Valor |
|---------|-------|
| Execuções concorrentes máximas | 5 (controlado por canal bufferizado) |
| Estado isolado | Sim, um `.state.json` por spec |
| Isolamento de falha | Sim, falha em uma spec não afeta outras |
| Ordem de execução | Não garantida (concorrente) |

## Comandos Relacionados

| Comando | Descrição |
|---------|-----------|
| `agentfactory run <spec>` | Executa uma única spec (síncrono) |
| `agentfactory multi-run` | Executa múltiplas specs em paralelo |
| `agentfactory test` | Self-check de integridade |
