# 13 — Ecossistema panda-cli: ACP nos três harnesses e geração de specs

> Status: **discussão / desenho** (22/12/2026). Nada aqui está implementado
> além do protótipo de chat ACP do PR #41. As issues geradas a partir
> deste documento são o backlog para decidir e construir por partes.

## 1. A ideia

Hoje o panda-cli já é o instalador do time: instala e atualiza **skills**
e **MCPs**. Com um cliente **ACP (Agent Client Protocol)** dentro do
PandaBot, ele vira um **ecossistema**:

1. **Instala** skills, MCPs — e também os **harnesses** (Claude via
   adaptador ACP, Copilot e Kiro nativos) e o adaptador do Claude.
2. **Conversa** com qualquer um dos três harnesses num chat embutido,
   sem sair do PandaBot.
3. **Gera specs** nessa conversa: o dev discute o PRD com o harness de
   sua preferência, a skill de PRD→spec roda ali dentro, e a spec
   gerada cai **direto na fila da fábrica** — sem arrastar arquivo,
   sem trocar de ferramenta.
4. **Executa e aprova** como já faz: fila, fases em caixinhas, popup
   de aprovação (que também é o canal de permissão ACP).

O ciclo inteiro — ideia → conversa → spec → lote → execução → PR —
dentro de um app de bandeja local, por dev, como sempre foi o desenho.

## 2. ACP nos três harnesses

ACP é JSON-RPC 2.0 sobre stdio entre um **cliente** (PandaBot) e um
**agente** (harness). O cliente abre sessão (`session/new`), manda
prompt (`session/prompt`), recebe streaming (`session/update`: texto,
tool calls, diffs, TODOs) e responde pedidos de permissão
(`session/request_permission`).

| Harness | ACP | Como entra |
|---|---|---|
| GitHub Copilot | nativo | `copilot --acp` |
| Kiro | nativo | `kiro-cli acp` |
| Claude Code | via adaptador | `claude-agent-acp` (pacote atual `@agentclientprotocol/claude-agent-acp`; os nomes `@zed-industries/*` estão depreciados). Binários standalone Windows/macOS/Linux acompanhados do CLI do Claude; login por assinatura Pro/Max ou API key |

Um cliente só no PandaBot (`internal/acp`, PR #41) fala com os três.
Comando de cada agente sobrescrevível por
`AGENTFACTORY_ACP_<NOME>_CMD` — é o gancho para o panda-cli apontar
para os binários que ele mesmo instalou, com versão conhecida.

### O que o protótipo já faz (PR #41)

- Cliente ACP em Go: initialize, session/new, session/prompt,
  streaming de updates, permissão assíncrona.
- Painel "💬 Chat do agente" com seletor Claude/Copilot/Kiro,
  streaming via SSE, permissão caindo no popup de aprovação.
- Teste com agente ACP falso (prompt + update + permissão + fim).

### O que falta para o chat ser produto

- **Capacidades do lado do cliente**: `fs/read_text_file`,
  `fs/write_text_file`, `terminal/*` — hoje respondemos "não
  suportado". Sem isso, o agente não lê/escreve pelo cliente nem roda
  comandos com terminal visível.
- **Renderização rica**: diffs com aceitar/rejeitar por trecho, tool
  calls expansíveis, TODOs, markdown, imagens/@-menções de contexto.
- **Sessões**: histórico, retomar sessão, uma sessão por spec/fase,
  cancelar turno (`session/cancel`), trocar modelo/modo.
- **Autenticação**: fluxo de login de cada harness dentro do app
  (o adaptador do Claude pede `/login`; Copilot/Kiro têm os seus).
- **Robustez**: agente que morre no meio, timeout, reconexão, logs
  do protocolo para depurar (sem vazar segredo — redaction já existe).

## 3. Gerar specs no chat e enfileirar

Hoje a entrada é: skill gera YAML fora → dev arrasta para o PandaBot →
revisa o lote → libera. Com o chat ACP, o caminho encurta:

```
dev abre chat (harness à escolha)
  → cola/discute o PRD
  → skill PRD→spec roda na conversa (a mesma skill do time)
  → harness devolve a spec YAML (arquivo ou bloco estruturado)
  → PandaBot valida contra o template/schema na hora
  → dev revisa no popup (critérios, open_questions, risco)
  → "Enviar para a fila" → batch check → fila da fábrica
```

Pontos de desenho a decidir:

- **Contrato de saída**: como a spec volta do chat? Arquivo escrito no
  workspace pelo agente (precisa de `fs/write_text_file`), bloco de
  código YAML na resposta (frágil), ou tool/MCP própria
  (`submit_spec`) que o harness chama com a spec estruturada — a
  opção mais confiável, e o panda-cli já instala MCPs.
- **Validação imediata**: schema fechado, `open_questions` sem
  resposta bloqueiam, `prd_hash` da conversa — o mesmo `batch check`
  que já existe, rodando antes de enfileirar.
- **Revisão humana continua**: gerar no chat não pula o gate do lote.
  A spec gerada entra como rascunho revisável, não como ordem.
- **Lote de N specs**: uma conversa pode gerar várias specs (o caso
  "recebe N PRDs" do desenho original) — agrupar, mostrar DAG e
  conflitos antes de liberar.
- **Proveniência**: registrar harness, modelo, skill e versão que
  geraram cada spec (o template já tem `generated_by`).

## 4. panda-cli como instalador do ecossistema

Além de skills e MCPs, o panda-cli passaria a gerenciar:

- Binários dos harnesses e do adaptador ACP do Claude, com **versão
  fixada e atualização segura** (nunca no meio de uma spec — regra que
  já vale para skills/MCPs).
- O próprio PandaBot (bandeja + janela) e o AgentFactory.
- `doctor` unificado: harness instalado? logado? versão compatível?
  adaptador presente? — diagnóstico antes de falhar na fila.
- Configuração dos comandos ACP (`AGENTFACTORY_ACP_*_CMD`) apontando
  para o que foi instalado.

## 5. Riscos e perguntas abertas

- **Licenças/termos**: cada harness tem seu billing e termos; o
  PandaBot é só a interface (como o Zed faz). Assinatura vs API key
  por dev precisa ficar claro para o time.
- **Ambiente corporativo**: binários novos (adaptador, harnesses)
  precisam passar pelo crivo da empresa; nada de baixar executável
  sem origem conhecida — versão fixada, checksum, fonte oficial.
- **Segurança do cliente ACP**: `fs/*` e `terminal/*` dão ao agente
  acesso à máquina do dev pelo PandaBot; escopo por workspace da
  spec, permissão sempre visível, auditoria local.
- **Qual harness gera spec melhor?** Vale medir com golden specs
  antes de recomendar um padrão ao time.
- **Mac**: janela nativa WKWebView ainda é fallback para navegador;
  o ecossistema precisa dos dois sistemas no mesmo nível.

## 6. Backlog (issues geradas deste documento)

Ver issues `[ecossistema]` no repositório. Ordem sugerida:
capacidades do cliente ACP → renderização rica → sessões/login →
contrato `submit_spec` → revisão/enfileirar a partir do chat →
instalador de harnesses no panda-cli → doctor unificado.

## 7. Decisões do Eduardo (22/12/2026)

1. **Contrato de saída da spec**: vale o que já foi feito (template +
   schema fechado + validação + `batch check`). Acréscimos propostos
   pelo Muse para fechar o contrato no chat:
   - `generated_by` completo: harness, **modelo**, skill e versão,
     sessão ACP de origem — é a matéria-prima da comparação automática
     (item 4).
   - `source.prd` pode ser a **conversa** (id da sessão + hash do
     texto discutido), não só um arquivo .md.
   - **Proveniência por critério**: cada acceptance criterion aponta
     para o trecho da conversa/PRD que o originou (`prd_ref` já existe;
     no chat vira referência à mensagem).
   - Entrega via `submit_spec` continua sendo o canal; o conteúdo é o
     template atual, sem formato novo.
2. **Permissões**: as mesmas que o dev já deu ao CLI que ele usa.
   O PandaBot não cria um modelo de permissão novo nem mais restrito:
   espelha o que o harness já tem configurado, mantendo o popup como
   visibilidade/decisão quando o próprio harness pede.
3. **Distribuição**: tudo versionado **no repositório git** (skills,
   MCPs, harnesses/adaptador, PandaBot), com **atualização automática
   para o time** feita pelo próprio panda-cli — o git é a fonte da
   verdade e o canal de update, sem instalador paralelo.
4. **Comparação automática e recomendação**: conforme o dev usa, o
   PandaBot compara o que funcionou melhor — **harness e modelo, em
   todas as etapas** (geração de spec, desenvolvimento, revisão) — a
   partir dos sinais que a fábrica já captura (loop de aprendizado:
   rejeições do goldfish, gates quebrados, retrabalho, lead time,
   aprovação humana de primeira). Na fase de montar a spec, ele já
   **indica as melhores opções** (harness/modelo por etapa) e monta o
   YAML com essa recomendação — o dev confirma ou troca.
   - Local vs time: a comparação nasce local (dados do dev); virar
     recomendação do time passa pelo mesmo caminho do aprendizado —
     proposta revisada, commit no repo, atualização automática.
   - Cuidado: comparar com pouco volume engana; mostrar a base
     (n execuções) junto da recomendação e nunca trocar sozinho sem o
     dev ver.
