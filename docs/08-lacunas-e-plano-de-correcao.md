# AgentFactory — Lacunas encontradas e plano de correção

> Avaliação feita em 21/12/2026 sobre o repositório `pelorca/agent-factory`
> (commit `8041670`), lendo o código Go, as specs de exemplo e a documentação.
> Cada lacuna abaixo vira uma issue separada no GitHub, para facilitar
> priorização, execução e acompanhamento.

## 1. Objetivo da solução (contexto)

Habilitar uma **fábrica de software agêntica em loop multi-spec**, posicionada
no meio do fluxo de entrega:

```
doc de negócio ──▶ fábrica (specs ──▶ dev ──▶ review ──▶ PR) ──▶ esteira CI/CD
                        ▲
                        └── humano decide nos gates (aprova spec, aprova PR)
```

Premissas que devem ser preservadas em qualquer correção:

- **Spec como contrato**: quem aprova a spec aprova o trabalho, não o código.
- **Multi-harness com modelo por etapa**: rotear custo/capacidade por stage
  (refinamento com modelo forte, implementação intermediária, PR com modelo barato).
- **Goldfish review**: revisor sem o contexto do desenvolvedor.
- **Humano nos gates, não no meio**: aprovação de escopo e de PR; o resto é loop.
- **Multi-spec em paralelo**, sem uma spec interferir na outra.

## 2. Veredito

A ideia faz sentido e a direção arquitetural está certa. O repositório hoje é
um **protótipo bem desenhado**: a documentação descreve a fábrica completa,
mas o código implementa o esqueleto do runner. As lacunas abaixo são o que
separa o protótipo de uma fábrica utilizável numa esteira real (inclusive em
contexto bancário, com governança).

## 3. Mapa de lacunas

| # | Lacuna | Severidade | Issue |
|---|--------|-----------|-------|
| 1 | Porta de entrada: não transforma doc de negócio em specs; sem DAG de dependências entre specs | Alta | #1 |
| 2 | Sem isolamento entre specs (mesma árvore, sem worktree/branch por spec, sem repo-alvo definido) | Alta | #2 |
| 3 | Sem gates determinísticos (build, testes, lint, segurança) | Alta | #3 |
| 4 | Sem loop de correção: review/gate reprovado não volta para o dev; `max_retries` não é usado | Alta | #4 |
| 5 | Gate humano de pausa não funciona (`pause_before_next` não espera) e aprovações não são registradas | Alta | #5 |
| 6 | Falso verde: CLI ausente é "simulada" e o pipeline avança; sem timeout nem captura de saída/custo | Alta | #6 |
| 7 | Invocações de harness frágeis/não verificadas (Copilot, IDs de modelo, cwd, permissões) | Média | #7 |
| 8 | Parser YAML manual, sem validação de schema da spec | Média | #8 |
| 9 | Estado frágil: timestamps placeholder, escrita não atômica, localização inconsistente, sem recuperação | Média | #9 |
| 10 | Documentação à frente do código (watchers, hooks, skills, PR automático prometidos e ausentes) | Média | #10 |
| 11 | Sem testes automatizados nem CI do próprio AgentFactory | Média | #11 |
| 12 | Segurança e governança: prompt injection via doc, segredos, permissões do agente, trilha de auditoria | Alta | #12 |
| 13 | Sem métricas da fábrica (lead time, retrabalho, custo por spec) para provar ganho | Média | #13 |

---

## 4. Lacunas em detalhe

### 4.1 Porta de entrada: doc de negócio → specs + DAG

**Evidência.** O fluxo atual começa com uma spec YAML pronta em
`specs/pending/`. O `spec_writer` é invocação manual externa. O comando
`multi-run` executa as specs de `specs/pending/` em paralelo (máx. 5),
tratando-as como independentes — não há campo de dependência entre specs nem
ordenação.

**Impacto.** A parte mais difícil e valiosa da fábrica — transformar um
documento de negócio ambíguo em N specs executáveis, com critério de aceite e
dependências — fica fora do sistema, manual e sem registro. Sem DAG, specs
dependentes rodam fora de ordem e quebram a integração.

**Solução proposta.**

1. Novo stage de entrada `intake`: recebe o doc de negócio (arquivo/URL) e
   produz uma proposta de decomposição: lista de specs candidatas, cada uma
   com título, escopo, fora-de-escopo, critérios de aceite verificáveis,
   riscos/perguntas abertas e dependências (`depends_on: [spec_id]`).
2. Gate humano sobre a decomposição (ver 4.5): aprovar, editar ou rejeitar
   specs antes de qualquer código.
3. Scheduler que respeita o DAG: spec só entra em execução quando suas
   dependências concluíram (PR mergeado ou, no mínimo, aprovado); specs
   independentes rodam em paralelo até o limite configurado.
4. Detecção de ciclo no DAG na validação da decomposição.
5. Perguntas abertas do doc viram itens explícitos para o humano responder no
   gate — o agente não deve "chutar" regra de negócio silenciosamente.

**Critérios de aceite.**

- Dado um doc de negócio de exemplo, o `intake` gera ≥1 spec em
  `specs/pending/` com critérios de aceite e `depends_on` preenchidos.
- Spec com dependência não inicia antes da dependência concluir (teste automatizado).
- Ciclo de dependências é rejeitado com erro claro.

### 4.2 Isolamento entre specs e repo-alvo

**Evidência.** `multi-run` dispara goroutines sobre a mesma árvore de
trabalho; outputs vão para `specs/done/<spec>/...` dentro do próprio repo da
fábrica. Não há conceito de repositório-alvo, branch ou worktree por spec, nem
código de git (commit/push/PR é apenas instrução no prompt).

**Impacto.** Duas specs tocando o mesmo código se sobrescrevem; não há como
abrir PRs limpos e revisáveis por spec; a fábrica não entrega no repo onde o
produto vive.

**Solução proposta.**

1. Spec (ou config) declara o **repo-alvo** e a branch base.
2. Para cada spec em execução: `git worktree add` isolado + branch própria
   (`agentfactory/<spec_id>`), removidos ao final (sucesso ou falha, com opção
   de preservar para debug).
3. O harness roda com `cwd` no worktree da spec; escrita fora do worktree é
   proibida pela política de permissões (ver 4.12).
4. Stage de PR usa git/`gh` de verdade (commit com mensagem padronizada
   referenciando a spec, push da branch, `gh pr create` com corpo gerado a
   partir da spec + relatório de gates/review), não apenas prompt.
5. Conflito com a branch base na hora do PR é detectado e devolvido ao loop
   de correção (4.4), não empurrado para o humano sem contexto.

**Critérios de aceite.**

- Duas specs simultâneas no mesmo repo-alvo não interferem (teste com
  arquivos sobrepostos).
- PR criado contém apenas as mudanças daquela spec, com link para a spec.
- Worktree é limpo após conclusão; falha preserva artefatos de debug.

### 4.3 Gates determinísticos de qualidade

**Evidência.** Nenhum stage executa build, testes, lint ou scan. A qualidade
depende só do `goldfish_review` (outro LLM). O prompt manda criar `.done`, mas
nada verifica o resultado.

**Impacto.** Código que não compila ou quebra testes avança para review/PR;
o revisor LLM vira único filtro, caro e falível. Numa esteira bancária isso
não passa em governança.

**Solução proposta.**

1. Stage `gates` configurável por repo-alvo: comandos de build, testes
   unitários, lint/format e scan de segurança/dependências, executados pelo
   runner (não pelo agente), com timeout e captura de saída.
2. Resultado estruturado (JSON): cada gate com status, duração e trecho do erro.
3. Gate reprovado ⇒ volta para o dev com o erro (4.4); gate aprovado é
   pré-requisito para o goldfish review.
4. Relatório de gates anexado ao PR.

**Critérios de aceite.**

- Spec cujo código quebra um teste não chega ao review; o erro volta ao dev.
- PR exibe o relatório de gates.
- Comandos de gate são configuráveis sem alterar código do runner.

### 4.4 Loop de correção (review/gate → dev) e retries

**Evidência.** O pipeline é linear (`next` encadeia stages). Não há caminho
de volta quando o review reprova. `max_retries` existe na spec e é parseado,
mas nunca é lido pelo runner.

**Impacto.** Sem loop, toda reprovação vira trabalho manual — exatamente o
que a fábrica deveria eliminar. O "loop" do conceito não existe no código.

**Solução proposta.**

1. Stage de review/gates retorna veredito estruturado:
   `approved | changes_requested` + lista de achados (arquivo, linha, descrição).
2. `changes_requested` reexecuta o stage de dev com os achados como entrada
   adicional, até `max_retries`; estourou o limite ⇒ pausa e chama o humano
   com o histórico das tentativas.
3. Cada tentativa é registrada no estado (4.9) com diff/resumo, para o humano
   entender onde o agente travou.
4. Proteção contra loop infinito também por orçamento (tempo/tokens/custo, 4.13).

**Critérios de aceite.**

- Review reprovando 1x e aprovando na 2ª tentativa conclui sem intervenção humana.
- Ao atingir `max_retries`, a spec pausa em estado visível com os achados.
- Histórico de tentativas consultável no estado/logs.

### 4.5 Gates humanos reais e registro de aprovação

**Evidência.** A aprovação inicial é mover o arquivo de `pending/` para
`approved/`. `pause_before_next: true` cria um arquivo `.resume` e imprime
"aguardando remoção", mas o runner **não espera** — segue para o próximo stage.
Não há registro de quem aprovou, quando e o quê.

**Impacto.** O humano não consegue de fato segurar o fluxo nos pontos de
decisão; sem trilha de aprovação, não há governança nem auditoria.

**Solução proposta.**

1. `pause_before_next` (renomear para `human_gate: true`) bloqueia de verdade:
   o runner persiste o estado "aguardando aprovação" e encerra; a retomada é
   por comando explícito (`agentfactory approve <spec> [--comment]`) ou pela
   interface (PandaBot), nunca por remoção manual de arquivo.
2. Toda aprovação/rejeição grava: quem, quando, stage, comentário e hash do
   artefato aprovado (spec/PR).
3. Gates padrão recomendados: após decomposição (4.1), após spec refinada e
   antes do PR. Configurável por spec.
4. Notificação ao humano quando um gate é atingido (reaproveitar o desenho de
   notificações desktop já documentado).

**Critérios de aceite.**

- Com `human_gate: true`, nenhum stage posterior executa antes da aprovação.
- Aprovação e rejeição ficam registradas e consultáveis.
- Rejeição com comentário devolve o trabalho ao stage anterior com o comentário.

### 4.6 Falso verde, timeout e observabilidade da execução

**Evidência.** Em `runner.go`, se o CLI do harness não é encontrado, o runner
"simula": escreve `<harness>-prompt.md` no output e retorna sucesso; o
trigger file é criado e o pipeline avança. Não há timeout por stage, captura
estruturada de stdout/stderr, código de saída detalhado nem custo/tokens.

**Impacto.** Stage que não rodou parece concluído — o pior tipo de falha numa
esteira. Sem timeout, um agente travado trava a fábrica. Sem logs/custo, não
há como operar nem melhorar.

**Solução proposta.**

1. CLI ausente ou erro de execução ⇒ stage **falha** com erro claro; simulação
   só atrás de flag explícita `--dry-run`, que não cria trigger nem avança estado.
2. Timeout por stage configurável, com kill do processo e registro.
3. Log por stage/spec em `logs/<spec_id>/<stage>-<tentativa>.log` com prompt,
   saída, duração, exit code e, quando o harness expõe, tokens/custo.
4. Estado reflete falha com motivo (ver 4.9); spec em erro vai para
   `specs/error/` com o relatório.

**Critérios de aceite.**

- Remover um CLI do PATH faz o stage falhar visivelmente, sem avançar o pipeline.
- Stage que excede o timeout é encerrado e marcado como erro.
- Cada execução deixa log completo e consultável.

### 4.7 Invocações de harness corretas e verificadas

**Evidência.** As invocações atuais são suposições: `kiro --model <m>
--prompt-stdin`, `gh copilot suggest --prompt-stdin` (sugestão interativa de
comando, não agente de código), `claude -p --model claude/opus-4` (formato de
ID de modelo a confirmar). Não há `cwd` definido, modo de permissão, nem
passagem do conteúdo da spec — só caminhos no prompt.

**Impacto.** Mesmo com os CLIs instalados, os stages podem não executar como
agentes de código, rodar na pasta errada ou parar pedindo permissão interativa.

**Solução proposta.**

1. Verificar a CLI real de cada harness (Kiro CLI, Copilot CLI agêntico,
   Claude Code) e documentar o comando exato, incluindo modo não-interativo e
   política de permissões adequada ao worktree.
2. Mapear IDs de modelo da spec (`claude/opus-4`) para o ID aceito por cada CLI,
   com validação prévia (`agentfactory doctor` checa CLIs, versões e modelos).
3. Executar sempre com `cwd` no worktree da spec (4.2) e prompt contendo a spec
   e os critérios de aceite (não só caminhos).
4. Teste de fumaça por harness: stage trivial que cria um arquivo esperado.

**Critérios de aceite.**

- `agentfactory doctor` reporta CLIs presentes/ausentes e versões.
- Stage trivial executa de verdade nos três harnesses e produz o artefato esperado.
- Modelo inválido na spec é rejeitado antes de executar.

### 4.8 Parser YAML e validação de schema

**Evidência.** `spec.go` faz parsing manual por prefixo de linha. Efeitos já
visíveis: o nome do stage guarda as aspas (`"current_stage":
"\"spec_refinement\""` nos `.state.json` commitados); `input` como lista (usado
no stage de review do exemplo) não é suportado; comentários e valores com `:`
são frágeis. A validação só checa 4 campos de topo.

**Impacto.** Specs válidas podem ser lidas errado silenciosamente; erros de
digitação (harness inexistente, `next` apontando para stage que não existe)
só aparecem no meio da execução — ou nunca.

**Solução proposta.**

1. Usar biblioteca YAML de verdade (`gopkg.in/yaml.v3`) com structs tipadas.
2. Validação completa na carga: stages únicos, `next`/`depends_on` existentes,
   harness/modelo conhecidos, campos obrigatórios por stage, sem ciclos no
   encadeamento (exceto o loop de correção controlado, 4.4).
3. Comando `agentfactory validate <spec>` e validação automática antes de
   qualquer execução; erro aponta arquivo, campo e valor.

**Critérios de aceite.**

- Spec de exemplo parseia sem aspas residuais e com `input` em lista.
- Spec com `next` inválido é rejeitada na validação, antes de rodar.
- Testes de parser cobrem os exemplos do repo.

### 4.9 Estado persistente e recuperação

**Evidência.** `state.go`: timestamps são a string `"placeholder"`; o estado é
gravado em `<spec_id>.state.json` no diretório corrente (não junto da spec);
cada escrita sobrescreve o estado inteiro perdendo campos anteriores; escrita
não é atômica; o mutex é só intra-processo. Os `.state.json` de exemplo estão
commitados na raiz do repo.

**Impacto.** Não dá para saber quando algo rodou, retomar após queda, nem
confiar no estado com múltiplos processos (watcher + CLI + GUI). Estado
corrompido vira comportamento imprevisível.

**Solução proposta.**

1. Timestamps reais (RFC 3339), histórico de transições por spec
   (stage, tentativa, início/fim, resultado, ator — agente ou humano).
2. Um diretório de estado por spec (`specs/state/<spec_id>/state.json` + logs),
   escrita atômica (arquivo temporário + rename) e lock de arquivo.
3. Recuperação: ao iniciar, o runner reconcilia estados "running" órfãos
   (processo morreu) marcando para retomada ou erro, conforme o stage.
4. `.state.json` fora do git (`.gitignore`), exemplos movidos para `docs/`.

**Critérios de aceite.**

- Matar o runner no meio de um stage e reiniciar retoma ou marca erro de forma
  explícita, sem duplicar execução.
- Estado mostra linha do tempo completa da spec.
- Nenhum arquivo de estado é commitado.

### 4.10 Documentação alinhada ao código

**Evidência.** O README descreve watchers como serviço (LaunchAgents/NSSM),
skills em `skills/<nome>/main.sh`, hooks, `engine/runner.sh`, arquivamento
automático e PR criado — nada disso existe no código Go atual. O comando
`test` espera diretórios `engine`, `hooks`, `skills`, `logs` ausentes do repo.
`specs/approved/example-feature.yaml` está vazio (0 bytes). Há duas
arquiteturas concorrentes descritas (watchers por trigger_file × runner
síncrono) sem decisão registrada.

**Impacto.** Quem chega (inclusive o próprio autor em 3 meses) não sabe o que
funciona; a decisão watcher × runner afeta todo o resto e está em aberto.

**Solução proposta.**

1. Decidir e registrar (ADR curto em `docs/adr/`): orquestração por runner
   síncrono com estado persistente (recomendado) e trigger_files apenas como
   artefato, ou watchers de verdade. Remover a arquitetura perdedora dos docs.
2. README reescrito para refletir o que existe, com seção "roadmap" separando
   o que é futuro (linkando as issues).
3. `agentfactory test`/`doctor` checando apenas o que a arquitetura escolhida exige.
4. Corrigir/remover o exemplo vazio em `specs/approved/`.

**Critérios de aceite.**

- Seguir o README do zero executa o exemplo sem passos inexistentes.
- ADR registra a decisão de orquestração e suas consequências.

### 4.11 Testes automatizados e CI do AgentFactory

**Evidência.** Não há nenhum arquivo de teste Go nem CI no repositório.

**Impacto.** A fábrica que promete qualidade não tem rede de segurança própria;
refatorações do runner/parser quebram silenciosamente.

**Solução proposta.**

1. Testes unitários: parser/validação de spec, máquina de estados, scheduler
   DAG, loop de correção com harness fake.
2. Harness fake para testes (script que simula sucesso, falha, reprovação de
   review e timeout) — é o que viabiliza testar o loop sem gastar tokens.
3. CI (GitHub Actions): `go vet`, `go test ./...`, build para macOS/Windows.

**Critérios de aceite.**

- CI verde em PRs; cobertura dos caminhos críticos (parser, scheduler, loop).
- Teste ponta a ponta com harness fake: spec → dev → gate → review → PR (mock).

### 4.12 Segurança e governança

**Evidência.** O desenho atual não trata: conteúdo do doc de negócio como
entrada não confiável (prompt injection), acesso do agente a segredos/rede,
permissões de escrita fora do worktree, nem trilha de auditoria das decisões
(só aprovações, ver 4.5). O contexto de uso inclui ambiente bancário.

**Impacto.** Um doc malicioso ou comprometido pode instruir o agente a vazar
código/segredos ou alterar arquivos fora do escopo; sem auditoria, a fábrica
não é aprovável por governança.

**Solução proposta.**

1. Doc de negócio é **dado**, nunca instrução: o prompt do intake separa
   instruções do sistema do conteúdo do doc e o stage de decomposição não tem
   acesso a ferramentas de escrita fora de `specs/pending/`.
2. Agente de dev confinado ao worktree da spec (permissões do harness +
   verificação pós-stage de que só arquivos do worktree mudaram).
3. Segredos fora do alcance: variáveis de ambiente mínimas por stage, nada de
   credenciais de produção; tokens de git com escopo mínimo (branch/PR).
4. Trilha de auditoria append-only por spec: prompts, aprovações, gates,
   vereditos e PR, exportável para revisão.
5. Política de dados: quais harnesses/modelos podem ver qual tipo de código
   (ex.: código do banco só em harness aprovado), configurável e checada no
   `doctor`/validação.

**Critérios de aceite.**

- Doc com instrução maliciosa embutida não altera o comportamento fora da
  decomposição (teste com doc-armadilha).
- Stage que tenta escrever fora do worktree é detectado e falha.
- Auditoria completa de uma spec pode ser exportada.

### 4.13 Métricas da fábrica

**Evidência.** Não há coleta de lead time, tentativas, custo ou retrabalho.

**Impacto.** Sem número, não dá para provar que a fábrica agiliza entregas —
que é o argumento central para adoção pela gestão/time.

**Solução proposta.**

1. Registrar por spec: tempos por stage, nº de tentativas, vereditos de
   review, gates reprovados, tokens/custo quando disponível, tempo esperando
   humano × tempo de máquina.
2. Comando `agentfactory report` com agregados (mediana de lead time, taxa de
   aprovação de primeira, custo médio por spec) e exportação CSV/JSON.
3. Comparativo com o fluxo manual atual em pelo menos uma entrega real piloto.

**Critérios de aceite.**

- Relatório gerado a partir dos estados/logs sem coleta manual.
- Piloto com métricas antes/depois documentado em `docs/`.

---

## 5. Ordem sugerida de execução (MVP vertical)

Não fazer tudo de uma vez. O corte mínimo que prova a fábrica:

1. **Fundação confiável**: parser/validação (#8), falso verde/timeout/logs (#6),
   estado e recuperação (#9), testes com harness fake + CI (#11).
2. **Loop fechado numa spec real**: worktree + repo-alvo (#2), gates (#3),
   loop de correção (#4), gate humano real (#5), invocações verificadas (#7).
3. **Entrada e escala**: decomposição doc → specs + DAG (#1),
   segurança/governança (#12), métricas do piloto (#13).
4. **Higiene contínua**: docs alinhados e ADR de orquestração (#10) junto do passo 1.

Critério de sucesso do MVP: **uma entrega real** atravessando
spec aprovada → dev → gates → goldfish review → PR aprovado pelo humano →
esteira, com lead time e retrabalho medidos. Só depois disso a GUI (PandaBot)
e novos harnesses viram prioridade.
