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

## Candidato, evidência e retomada

O runner grava um commit candidato na branch local da spec antes dos gates.
Os comandos rodam em um checkout destacado e novo daquele commit, no mesmo
computador do dev. O relatório registra commit, árvore, plano, horário,
resultado e diagnóstico de falha. Se a revisão muda, o relatório antigo não
libera o review ou a publicação. O goldfish revisa a candidata e seu veredito
é registrado com a mesma identidade de revisão. Se um teste quebrar, a saída
volta ao estágio de implementação, sujeita ao limite do perfil.

A aprovação de publicação apresenta o diff, relatório e veredito vinculados
à revisão. O runner usa a configuração Git e `gh` do dev para publicar a
branch da spec no `origin` e abrir um PR para a base definida. O runner só
marca "concluída" depois de confirmar o URL e o SHA de cabeça do PR. Em caso
de falha de publicação, `agentfactory run <mesma-spec>` retoma o mesmo stage
e consulta o PR existente antes de tentar criar outro. Uma branch já usada
com outro head, base ou PR fechado exige revisão manual. Use um repositório
piloto que permita `git push` e `gh pr create`, sem alterar o CI do destino.

`gates-report.json` é evidência local, não uma assinatura ou prova de CI. O
hook, se instalado, verifica somente pushes da branch da spec e se recusa a
sobrescrever um hook local. Resultados do pipeline corporativo continuam
sendo avaliados no repositório de destino.
