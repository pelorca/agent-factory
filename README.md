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
cd go-agentfactory && go build -o agentfactory ./cmd/agentfactory

./agentfactory doctor                          # CLIs instaladas?
./agentfactory validate ../specs/template.yaml # spec válida?
./agentfactory batch check ../specs/pending    # lote pronto? (DAG, conflitos)
./agentfactory run ../specs/pending/minha-spec.yaml
./agentfactory status minha-spec               # onde parou?
./agentfactory approve minha-spec              # gate humano
./agentfactory ui                              # PandaBot no navegador
./agentfactory metrics                         # como a fábrica está indo
./agentfactory learn report minha-spec         # propostas de aprendizado
```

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
