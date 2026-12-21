> ⚠️ Documento histórico da visão original. O desenho vigente está nos docs 09–11 e o estado real do código em `docs/11-estado-da-implementacao.md`.

# Contexto Inicial - AgentFactory

## Objetivo

Construir uma fábrica de agentes local com 4 agentes funcionando em loop, cada um com responsabilidade específica, suportando múltiplos harness (Kiro, Copilot, Claude) onde a spec define qual harness executa cada etapa e qual modelo é usado.

## Os 4 Agentes

| Agente | Responsabilidade | Trigger |
|--------|------------------|---------|
| **spec-writer** | Co-escrita de specs técnicas com o usuário | Invocação manual do usuário |
| **watcher** | Monitora diretório de specs, detecta novos arquivos, inicia fluxo | File watcher (fswatch / FileSystemWatcher) |
| **developer** | Implementa a spec após aprovação manual | Auto-trigger via trigger_file |
| **reviewer** | Goldfish review: apenas spec + código, sem contexto do dev | Auto-trigger via trigger_file |
| **pr-manager** | Commit + abertura de PR, indica spec feita | Auto-trigger via trigger_file |

## Requisitos do Usuário

1. **3 licenças**: Kiro, Copilot, Claude - todos podem ser entry point
2. **Qualquer harness pode iniciar**: não necessariamente Claude
3. **Spec define roteamento**: qual harness executa cada etapa
4. **Modelo por etapa**: cada stage pode usar modelo diferente
5. **Auto-trigger obrigatório**: watchers escutam pastas, não é opcional
6. **Kiro e Copilot têm hooks próprios**: não depende só de Claude Code hooks
7. **Skills injection**: pontos de comentário para skills existentes do usuário
8. **Dual platform**: Mac (final) e Windows (desenvolvimento)
9. **Installers**: uma versão para cada plataforma

## Decisões de Arquitetura

### Spec como Workflow Definition
A spec YAML não é apenas documento técnico, é a definição completa do pipeline:
- `entry_point`: qual harness começa
- `stages[]`: cada stage com harness, modelo, input, output, trigger_file, next
- `skills[]`: injeção de skills customizadas do usuário

### Engine Agnóstico
O runner (`runner.sh` / `runner.ps1`) não sabe qual harness está executando. Lê a spec, invoca o harness correto, aguarda trigger_file, avança para próximo stage.

### Auto-trigger por File Watcher
Cada harness tem seu próprio watcher rodando como serviço/LaunchAgent:
- **Mac**: `fswatch` + LaunchAgents (`~/Library/LaunchAgents/com.agentfactory.*.plist`)
- **Windows**: `FileSystemWatcher` + NSSM services (`AgentFactory-kiro`, `AgentFactory-copilot`, `AgentFactory-claude`)

### Diretório de Trabalho
- Desenvolvimento: `D:\agent-factory` (Windows)
- Produção: `~/AgentFactory` (Mac)
- Git: repositório em `D:\agent-factory`, push para `main`

## Fluxo de Execução

```
1. Usuário cria spec em specs/pending/
2. Usuário move spec para specs/approved/
3. Hook on-spec-approved cria trigger_file do stage 1
4. Watcher do harness do stage 1 detecta trigger_file
5. Watcher executa invoke.sh/.ps1 do harness
6. Harness cria trigger_file do stage 2 no output
7. Watcher do harness do stage 2 detecta e executa
8. ... repete até próximo == null
9. PR criado, spec movida para specs/archive/
```
