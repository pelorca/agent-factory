# PandaBot — UI embutida no panda-cli, bandeja e processo em segundo plano

> Decisão registrada em 21/12/2026.
> Contexto: o time já instala o **panda-cli**, que hoje instala/atualiza as
> skills e MCPs do time. A fábrica roda **local, na máquina de cada dev**,
> somente backend. A interface é para **aprovação e visualização** de um
> processo que **sempre roda em segundo plano**.

## 1. Decisão

**Um binário só (panda-cli), três modos:**

| Modo | Comando | Papel |
|------|---------|-------|
| CLI | `panda ...` | Instala/atualiza skills e MCPs; comandos da fábrica para quem vive no terminal |
| Bandeja | `panda tray` | Ícone na bandeja com badge de aprovações pendentes; autostart registrado pelo instalador |
| UI web embutida | `panda ui` ou clique na bandeja | HTML embutido via `go:embed`, servido em `127.0.0.1` com token, abre no navegador |

Não haverá aplicativo desktop nativo separado: seria um segundo artefato
para distribuir, assinar/notarizar e atualizar, sem ganho funcional. Os
mocks HTML existentes viram a UI de verdade. CLI e UI chamam o **mesmo
núcleo** (fila, estado, aprovações); a UI é uma janela sobre o motor, não
um segundo motor.

## 2. Processo em segundo plano é a regra

- A fábrica executa **em segundo plano**, independente da UI.
- **Fechar a UI não para nada.** Fechar a bandeja também não mata stage em
  execução silenciosamente: ou o processo continua, ou pausa de forma
  explícita e registrada no estado.
- **Pause é manual e por card/spec**: cada card de spec em execução tem
  botão de pausar/retomar. Pausar uma spec não pausa as outras; pausar a
  fábrica inteira é ação separada e explícita (menu da bandeja).
- Spec pausada mostra onde parou (stage, tentativa) e retoma do mesmo
  ponto, sem reexecutar stages concluídos.

## 3. Telas (somente o necessário)

1. **Specs em execução** — fila e andamento: stage atual, tempo, custo,
   log ao vivo, botão de pause/resume por card.
2. **Aprovações pendentes** — caixa de entrada de decisões: cada card com
   evidência (resumo do diff, gates/testes, critérios de aceite
   verificados, risco) e aprovar/rejeitar com comentário. Aprovação em
   lote para itens de baixo risco.
3. **Entrada** — upload de PRDs/specs (arrastar e soltar) e revisão do
   lote de specs gerado pela skill PRD → spec, incluindo
   `open_questions` e conflitos de módulo, antes de liberar a fila.

## 4. Bandeja

- Ícone do panda com **badge de aprovações pendentes**.
- Menu enxuto: Abrir PandaBot · Aprovações pendentes (N) ·
  Pausar/retomar fábrica · Atualizar skills e MCPs · Sair.
- **Notificação só para decisão**: aprovação pendente ou spec travada.
  Stage concluído e PR criado vão para resumo, sem interromper o dev.
- Autostart registrado pelo instalador do panda-cli (LaunchAgent no Mac,
  inicialização no Windows), removível pelo próprio CLI.

## 5. Atualização de skills e MCPs

- O panda-cli continua sendo o instalador/atualizador do time.
- Atualização **nunca aplica no meio de uma spec**: vale para a próxima
  spec da fila ou quando a fábrica estiver ociosa. A versão usada é
  registrada em cada execução (rastreabilidade e loop de aprendizado).
- Atualização disponível aparece na bandeja/UI sem interromper; aplicar é
  ação do dev ou janela configurada.

## 6. API local mínima

Servida pelo próprio panda-cli, somente `127.0.0.1`, com token na URL:

- `GET /api/specs` — fila, estados e andamento.
- `GET /api/specs/{id}` — detalhe, stages, log, evidências.
- `POST /api/specs/{id}/pause` e `/resume` — pause manual por spec.
- `POST /api/approvals/{id}` — aprovar/rejeitar com comentário.
- `POST /api/upload` — PRDs/specs para a pasta de entrada.
- `GET /api/events` (SSE) — tempo real para a UI (stage, aprovação, erro).

## 7. Fora de escopo

- App desktop nativo / janela própria.
- Acesso remoto ou multiusuário (é local, por dev).
- Frontend da entrega (time de front tem solução própria).
- Voz e prompt bar genérica: a interface é aprovação e visualização.
