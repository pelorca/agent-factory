# Estratégia de CI sem mexer em `.github/workflows`

> Contexto: no ambiente de implantação, o time não tem acesso para
> criar/alterar workflows no repositório. A fábrica não depende disso.

## Desenho

1. **Gates locais obrigatórios** — a fábrica roda os gates determinísticos
   (build, testes, ArchUnit, contrato) na máquina do dev, no worktree da
   spec, antes do review e do PR. Gate vermelho bloqueia o pipeline.
2. **Relatório de evidência** — cada rodada gera
   `specs/state/<spec_id>/gates-report.json` com comandos, resultado,
   duração, commit e hash. O relatório vai anexado/resumido no PR: quem
   revisa vê exatamente o que rodou, em qual commit.
3. **Hook pre-push local** — `agentfactory gates hook <repo> <spec_id>`
   instala hook só na máquina do dev (`.git/hooks`, nada compartilhado)
   que bloqueia push sem relatório verde, recente e do commit atual.
4. **Pipeline corporativo continua juiz final** — o que já existe na
   empresa (Jenkins/Azure/GitHub gerenciado) roda no PR como sempre.
   A fábrica não substitui esse pipeline; ela chega nele com o código
   já filtrado, reduzindo ida-e-volta.

## O que isso não resolve

- Gate local depende da máquina do dev estar íntegra; por isso o
  relatório carrega hash + commit e o pipeline corporativo segue soberano.
- Sem workflow próprio, não há CI da fábrica em si no repo-alvo — os
  testes do AgentFactory rodam no repositório dele.
