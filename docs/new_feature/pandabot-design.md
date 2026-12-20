# AgentFactory Operator — Design Document

## 1. Contexto

O AgentFactory é uma fábrica de agentes multi-harness (Kiro, Copilot, Claude) que executa desenvolvimento dirigido por specs. Uma spec YAML define todo o pipeline: stages, harness por etapa, modelo, skills, trigger_files e dependências entre etapas.

Atualmente o fluxo funciona por watchers de arquivos (file watchers) que disparam automaticamente quando trigger_files aparecem. Não há uma interface unificada para:

- Iniciar specs rapidamente
- Acompanhar o status de múltiplos pipelines em paralelo
- Receber notificações quando uma spec termina ou falha
- Ver PRs criados e responder a comentários/review
- Fazer goldfish review com contexto limitado

O **PandaBot** resolve isso.

---

## 2. Escopo

### Objetivo
Criar um aplicativo desktop em **Go** (GUI nativa) que funcione como interface para o AgentFactory, permitindo ao usuário:

1. Adicionar specs (arquivos YAML) para iniciarem o pipeline de agentes
2. Monitorar o progresso de todas as specs em execução
3. Receber notificações desktop quando etapas concluírem ou falharem
4. Monitorar o GitHub para PRs criados, aprovações e comentários
5. Fazer goldfish review: avaliar apenas spec + código gerado, sem contexto do desenvolvimento anterior
6. Aprovar ou solicitar mudanças no código gerado
+7. Fazer commit e push quando aprovado

### Não está no escopo (para esta fase)
- Interface web ou mobile
- Integração com múltiplos provedores Git (apenas GitHub)
- IA própria para escrita de código (usa os CLIs existentes: kiro, copilot, claude)
- Execução remota/cloud (roda localmente)

---

## 3. Arquitetura

```
┌─────────────────────────────────────────────────────────┐
│                   AgentFactory GUI                      │
│  (Go + webview / native desktop)                        │
│                                                         │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────┐ │
│  │  Spec List  │  │   Pipeline  │  │   Notifications │ │
│  │  (pending)  │  │   Status    │  │   Center        │ │
│  └─────────────┘  └─────────────┘  └─────────────────┘ │
│                                                         │
│  ┌─────────────┐  ┌─────────────┐  ┌─────────────────┐ │
│  │ Spec Editor │  │  PR Review  │  │   GitHub Sync   │ │
│  │  (upload)   │  │  (goldfish) │  │   (commits/PRs) │ │
│  └─────────────┘  └─────────────┘  └─────────────────┘ │
└─────────────────────────────────────────────────────────┘
                              │
                              ▼
        ┌─────────────────────────────────────────┐
        │         AgentFactory CLI (binário)      │
        │  run / invoke / watcher / status         │
        └─────────────────────────────────────────┘
                              │
        ┌─────────────────────┼─────────────────────────┐
        ▼                     ▼                         ▼
   specs/pending/       specs/done/              specs/archive/
   specs/approved/      specs/review/              logs/
   specs/done/*/        specs/pause/               logs/*.log
   specs/archive/*/     engine/state.json

Hooks de controle:
- on-spec-approved: dispara quando spec é aprovada
- on-stage-complete: dispara quando um stage termina
- on-stage-error: dispara quando um stage falha
- on-pr-created: dispara quando PR é criado

Watchers nativos (FileSystemWatcher/fswatch):
- kiro, copilot, claude: observam trigger_files
- approved-watcher: observa specs/approved/
```

---

## 4. Requisitos Funcionais

| ID | Requisito | Detalhes |
|----|-----------|----------|
| RF01 | Upload de spec | O usuário pode arrastar e soltar um arquivo `.yaml` ou selecionar via diálogo. O arquivo vai para `specs/pending/`. |
| RF02 | Início automático | Ao mover/colocar uma spec em `pending/`, o sistema dispara o `on-spec-approved` que cria o trigger_file do primeiro stage. |
| RF03 | Visualização de pipeline | Cada spec mostra: nome, status (pending/approved/running/done/review/error), stage atual, harness atual, modelo atual, progresso %. |
| RF04 | Auto-trigger | Watchers monitoram trigger_files. Quando um stage termina, o próximo harness é automaticamente acionado. |
| RF05 | Pausa entre stages | Se `pause_before_next: true`, o fluxo pausa. O usuário deve clicar em "Próximo" para continuar. |
| RF06 | Goldfish Review | O usuário pode abrir o código gerado e a spec lado a lado. Marca: "Aprovado", "Requer alterações", "Rejeitado". |
| RF07 | Commit & PR | Quando aprovado, o agente executa commit + push + `gh pr create`. O PR URL aparece na interface. |
| RF08 | Monitoramento de PR | O sistema monitora o PR criado via `gh` CLI. Detecta: aprovação, comentário, fechamento, merge. Notifica o usuário. |
| RF09 | Notificações desktop | Notificações nativas para: stage concluído, stage com erro, PR criado, PR aprovado, PR com comentário, pipeline finalizado. |
| RF10 | Logs | Cada stage gera log. O usuário pode abrir o log de qualquer estágio. |

---

## 5. Requisitos Não-Funcionais

| ID | Requisito | Detalhe |
|----|-----------|---------|
| NF01 | Single binary | Distribuído como um único executável `.exe` (Windows) / `.app` (Mac). |
| NF02 | Cross-platform | Funciona em Windows 10/11 e macOS 10.15+. |
| NF03 | Background | Roda em segundo plano (tray icon) sem ocupar a janela principal. |
| NF04 | Estado persistente | Estado salvo em `engine/state.json` e `.state.json` por spec. |
| NF05 | Não depende de fswatch | O GUI usa polling ou FileSystemWatcher nativo do Go; não exige instalação externa. |
| NF05 | Compatível com specs existentes | Qualquer spec criada pelo sistema antigo funciona sem alteração. |

---

## 6. Fluxo de Uso

```
1. Usuário clica "Adicionar Spec" ou arrasta arquivo .yaml para a janela.
2. O arquivo é copiado para specs/pending/.
3. O hook on-spec-approved executa:
   - Valida a spec (config.yaml skills, campos obrigatórios)
   - Cria trigger_file do primeiro stage
   - Notifica: "Spec aprovada: <nome>"
4. O watcher do harness do stage 1 detecta o trigger_file.
5. Executa o stage via invoke.sh/.ps1.
6. Ao terminar:
   - Cria trigger_file do próximo stage
   - Notifica: "Stage concluído: <nome> ($harness)"
   - Se houver erro: notifica com erro, move spec para specs/error/
7. No final (pr_creation):
   - Executa git add/commit/push
   - Cria PR via gh CLI
   - Notifica: "PR criado: #123"
8. O sistema monitora o PR via gh CLI:
   - Detalha aprovações
   - Detecta comentários
   - Notifica o usuário
9. Spec movida para specs/archive/.
```

---

## 7. Telas e Componentes

### 7.1 Dashboard Principal
- Lista de specs com status por cor:
  - Cinza: pending
  - Azul: approved / running
  - Verde: done (review concluído)
  - Amarelo: review (espera ação do usuário)
  - Vermelho: error
- Barra de progresso por stage atual.
- Botão "Abrir logs" para cada spec.

### 7.2 Detalhe da Spec
- Conteúdo da spec (YAML exibido em modo texto).
- Lista de stages com status.
- Botão "Abrir pasta do output".
- Botão "Abrir no GitHub" (se houver PR).

### 7.3 Goldfish Review
- Janela dividida: esquerda = spec, direita = código gerado.
- Checklist de requisitos da spec.
- Botões: "Aprovar", "Solicitar alterações", "Rejeitar".
- Campo de comentário para o desenvolvedor (humano ou agent).

### 7.4 Painel de Notificações
- Lista cronológica de notificações.
- Filtro por tipo: erro, conclusão, PR, review.
- Botão "Limpar todas".

### 7.5 Caixa de Entrada de Texto (Prompt Bar / Chat Input)

**Container principal**
- Formato retangular com cantos bem arredondados (border-radius).
- Fundo branco, borda cinza fina e sombra sutil.
- Layout dividido em duas linhas (vertical): área de texto no topo e barra de controles na base.

**1. Área Superior — Input de Texto**
- Campo de texto multilinha.
- Placeholder em cinza: "Como posso ajudar você hoje?".

**2. Barra Inferior — Controles e Ações**
- Alinhado à esquerda:
  - Botão de Anexo: ícone de adição (+) em preto, sem borda e sem fundo visível.
  - Segmented Control (Toggle de Modo): container arredondado cinza claro com duas opções:
    - Chat (ativo): fundo branco elevado, texto preto.
    - Cowork (inativo): fundo transparente, texto preto.
- Alinhado à direita:
  - Seletor de Modelo/Esforço: texto horizontal exibindo "Sonnet 5.5" (preto) seguido de "Médio" (cinza).
  - Entrada de Voz: ícone de microfone em contorno preto.
  - Modo de Áudio/Conversa: ícone de ondas sonoras verticais (waveform) em preto.

---

## 8. Estrutura de Pastas

```
AgentFactory/
├── AgentFactory.exe              # Binário principal (GUI)
├── engine/
│   ├── runner.sh                 # Runner legacy (mantido para compat)
│   └── state.json                # Estado global (legado)
├── harnesses/
│   ├── kiro/
│   │   ├── invoke.sh
│   │   ├── watcher.sh            # File watcher
│   │   └── prompt-template.md
│   ├── copilot/
│   │   ├── invoke.sh
│   │   ├── watcher.sh
│   │   └── prompt-template.md
│   └── claude/
│       ├── invoke.sh
│       ├── watcher.sh
│       └── prompt-template.md
├── hooks/
│   ├── on-spec-approved.sh
│   ├── on-stage-complete.sh
│   ├── on-stage-error.sh
│   └── on-pr-created.sh
├── install/
│   ├── install-mac.sh
│   └── install-windows.ps1
├── specs/
│   ├── pending/                  # Entrada de novas specs
│   ├── approved/                 # Specs aprovadas
│   ├── done/                     # Output dos stages
│   ├── review/                   # Output do goldfish review
│   ├── archive/                  # Specs concluídas
│   ├── pending/                  # Nova entrada (via GUI)
│   └── error/                    # Specs com erro
├── skills/                       # Skills customizadas do usuário
│   ├── spec-creation/
│   │   └── main.sh
│   ├── code-review/
│   │   └── main.sh
│   └── pr-creation/
│       └── main.sh
├── logs/
│   ├── kiro.log
│   ├── copilot.log
│   └── claude.log
├── config.yaml                   # Configuração global
└── specs/pending/example-feature.yaml  # Exemplo de spec
```

---

## 8. Tecnologias

| Camada | Tecnologia | Justificativa |
|--------|-----------|---------------|
| GUI | Go + WebView2 (Windows) / WebKit (macOS) | Native, leve, permite HTML/CSS/JS para interface |
| CLI subjacente | Bash + PowerShell | Reutiliza scripts existentes do AgentFactory |
| Hooks | Shell scripts + Claude Code hooks | Integração nativa com o ecossistema existente |
| Git/GitHub | git + gh CLI | Já instalado e configurado no ambiente do usuário |
| Comunicação | Arquivos .done e state.json | Simples, não requer servidor |

---

## 9. Implementação (Fases)

### Fase 1: MVP (Mínimo Viável)
- [ ] GUI básica com lista de specs e status
- [ ] Botão "Adicionar Spec" → move para specs/pending/
- [ ] Watcher automático para trigger_files
- [ ] Notificação desktop simples (via biblioteca Go)
- [ ] Execução de `runner.sh` para cada stage
- [ ] Commit/PR automático via `gh`

### Fase 2: Revisão e PR
- [ ] Interface de goldfish review
- [ ] Monitoramento de PR (aprovações, comentários)
- [ ] Notificação de PR criado e aprovado

### Fase 3: Polish
- [ ] Tray icon / minimizar para bandeja
- [ ] Logs visíveis na interface
- [ ] Seleção múltipla de specs para processar em lote
- [ ] Configuração de modelos e harness via GUI

---

## 10. Critérios de Sucesso

- [ ] O usuário consegue adicionar uma spec via arrastar-e-soltar.
- [ ] O pipeline executa automaticamente sem intervenção manual.
- [ ] Notificações aparecem no desktop para cada mudança de estado.
- [ ] O goldfish review permite aprovar ou rejeitar com comentários.
+   - O commit, push e PR acontecem automaticamente após aprovação.
- [ ] O usuário consegue visualizar o status de todas as specs em uma única tela.
- [ ] Não há necessidade de instalar dependências adicionais além do Go e dos CLIs existentes.

---

## 11. Perguntas em Aberto (para o usuário)

1. Qual linguagem de interface prefere para o desktop: HTML/CSS/JS via WebView ou interface nativa Go (fyne/walk)?
2. Você quer que o PandaBot seja um aplicativo instalável (.msi/.dmg) ou um executável portátil?
3. O review goldfish deve ser feito por você (humano) ou pode ser automático pelo agente?
4. Quantas specs simultâneas você espera rodar normalmente? (afeta o limite de concorrência)

---

**Próximo passo:** Após sua aprovação deste design, iniciamos a implementação fase a fase, começando pelo MVP.