# PandaBot — UI embutida no panda-cli, bandeja e processo em segundo plano

> Decisão registrada em 21/12/2026.
> Contexto: o time já instala o **panda-cli**, que hoje instala/atualiza as
> skills e MCPs do time. A fábrica roda **local, na máquina de cada dev**,
> somente backend. A interface é para **aprovação e visualização** de um
> processo que **sempre roda em segundo plano**.

## 1. Decisão

A fábrica e a interface rodam localmente. A mesma UI HTML é embutida
via `go:embed` e servida em `127.0.0.1`, com token. Há dois executáveis:

| Executável | Como abrir | O que acontece no Windows |
|---|---|---|
| `agentfactory.exe` | Sem argumentos ou com `ui` | Abre a UI no navegador padrão. O CLI continua disponível para os outros comandos. |
| `pandabot.exe` | Atalho **PandaBot** no menu Iniciar ou duplo clique no executável | Inicia o app de bandeja sem terminal. Tenta abrir a janela própria com WebView2; se ela não puder ser criada, abre o navegador padrão. |

A janela própria e o navegador mostram a mesma UI. O PandaBot de bandeja
não é um segundo motor. A janela nativa no Windows usa o [WebView2
Runtime](https://learn.microsoft.com/microsoft-edge/webview2/concepts/distribution).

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

## 4. Instalação e bandeja no Windows

1. Com Go no `PATH`, abra o PowerShell na raiz do repositório e rode
   `./install/install-windows.ps1`. O destino padrão é `%USERPROFILE%/AgentFactory`;
   use `-AgentFactoryRoot` para escolher outra pasta.
2. Abra **PandaBot** no menu Iniciar. O instalador compila `pandabot.exe`
   sem console e configura o atalho para usar a pasta instalada como
   diretório de trabalho. Ele também mantém `agentfactory.exe` nessa pasta.
3. Depois de fechar a janela, use **Abrir PandaBot** no ícone da bandeja
   para reabri-la. **Sair** encerra o processo da bandeja. O atalho do
   menu Iniciar não configura abertura automática ao iniciar o Windows.

Se `agentfactory.exe` abrir a UI no navegador, isso é esperado. Se o PandaBot
da bandeja cair no navegador, confira se o WebView2 Runtime está disponível.
Para compilar só o app de bandeja, sem instalar, rode na raiz do repositório:

```powershell
go -C go-agentfactory build -ldflags '-H windowsgui' -o ../pandabot.exe ./cmd/pandabot
./pandabot.exe
```

Badge de aprovações, notificações e ações adicionais na bandeja são parte
do desenho, não passos necessários para instalar ou abrir a janela.

## 5. Atualização de skills e MCPs

- O panda-cli continua sendo o instalador/atualizador do time.
- Atualização **nunca aplica no meio de uma spec**: vale para a próxima
  spec da fila ou quando a fábrica estiver ociosa. A versão usada é
  registrada em cada execução (rastreabilidade e loop de aprendizado).
- Atualização disponível aparece na bandeja/UI sem interromper; aplicar é
  ação do dev ou janela configurada.

## 6. API local mínima

Desenho da API servida pela UI local em `127.0.0.1`, com token na URL:

- `GET /api/specs` — fila, estados e andamento.
- `GET /api/specs/{id}` — detalhe, stages, log, evidências.
- `POST /api/specs/{id}/pause` e `/resume` — pause manual por spec.
- `POST /api/approvals/{id}` — aprovar/rejeitar com comentário.
- `POST /api/upload` — PRDs/specs para a pasta de entrada.
- `GET /api/events` (SSE) — tempo real para a UI (stage, aprovação, erro).

## 7. Fora de escopo

- Acesso remoto ou multiusuário (é local, por dev).
- Frontend da entrega (time de front tem solução própria).
- Voz e prompt bar genérica: a interface é aprovação e visualização.
