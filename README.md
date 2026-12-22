# AgentFactory + PandaBot

Fábrica de software agêntica **local, por dev**, para entregas de **backend**
dirigidas por specs. O dev recebe PRDs em `.md`, uma skill compila os PRDs
em specs YAML, o dev revisa o lote e a fábrica executa o resto em segundo
plano — com gates determinísticos, review sem contexto do dev (goldfish),
gate humano nas decisões e loop de aprendizado.

## Como funciona

```
PRDs (.md) ──skill──▶ specs YAML ──dev revisa o lote──▶ fila da fábrica
                                                            │
        worktree isolado por spec (branch spec/<id>)        ▼
        impl (harness) → gates determinísticos → goldfish review
              ▲                                        │
              └──── changes_requested + achados ◀──────┘
        gate humano (risco alto / antes do PR) → PR
```

- **Local por dev**: nada de servidor central; cada dev roda na sua máquina,
  no seu ritmo. O ativo compartilhado é conhecimento (base, skills, perfis).
- **Spec declara o quê, perfil declara o como** (`specs/template.yaml`,
  `profiles/backend-java.yaml`).
- **Multi-harness**: Kiro, Copilot e Claude, com harness/modelo por stage.
- **PandaBot**: interface de aprovação e visualização embutida no panda-cli
  (bandeja + UI web local). Fechar a UI não para o processo; pause é manual,
  por card.

## Uso rápido

```bash
go -C go-agentfactory build -o ../agentfactory ./cmd/agentfactory

./agentfactory doctor                       # CLIs instaladas?
./agentfactory validate specs/template.yaml # schema da spec
./agentfactory batch check specs/inbox       # revisa YAML, DAG e ID do lote
./agentfactory multi-run specs/inbox <id>    # libera o lote revisado e inicia o worker local
./agentfactory status minha-spec            # checkpoint e pedido de aprovação
./agentfactory approve minha-spec <request_id>
./agentfactory ui                           # PandaBot e worker no processo local
./agentfactory metrics
./agentfactory learn report minha-spec
```

Carregue a UI a partir da raiz local que contém `profiles/` e `specs/`. Use
`AGENTFACTORY_STATE_DIR` com um caminho absoluto se CLI e bandeja não herdarem a
mesma raiz. Enviar YAML cria rascunhos, não dispara execução. Ao liberar o lote,
a fábrica guarda uma cópia do YAML; o DAG respeita o estado de cada dependência.
O pause vale no limite de stages. Fechar a janela não para o worker; encerrá-lo
preserva o checkpoint. Aprovações são específicas do pedido, da árvore Git, do
plano e da evidência exibida. Os mocks ficam em `docs/design/`, fora da UI real.

## Documentação

Índice e estado de cada documento em [docs/README.md](docs/README.md).
Fonte da verdade do que está implementado:
[docs/11-estado-da-implementacao.md](docs/11-estado-da-implementacao.md).

## Estrutura

```
go-agentfactory/   motor em Go (runner, gates, estado, UI embutida)
specs/             template e specs
profiles/          perfis de execução (backend-java)
docs/              desenho, decisões e estado da implementação
harnesses/         templates de prompt por harness
```
