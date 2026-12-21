# Loop de aprendizado e template de spec — AgentFactory

> Proposta registrada em 21/12/2026 a partir da discussão de desenho.
> Contexto confirmado: execução **local, na máquina de cada dev** (não é
> produto client/server; cada dev tem seu ritmo e suas licenças), escopo
> **backend apenas** (o time de frontend tem solução própria), e o time já
> possui **base de conhecimento de desenvolvimento e skills** injetáveis via
> `config.yaml`.

## 1. Fluxo de entrada: PRD → skill → specs → fábrica

O dev recebe N PRDs em `.md`, usa uma skill para gerar as specs YAML,
revisa o lote de uma vez e entrega todas para a fábrica executar o resto.

```
N PRDs (.md) ──▶ skill PRD→spec ──▶ specs YAML + validação
                                        │
                                        ▼
                              dev revisa o lote (gate humano único)
                                        │
                                        ▼
                              fila da fábrica (dependências e ordem)
                                        │
                                        ▼
                              execução + gates + review + PRs
```

Separação de responsabilidades:

- **Skill = compilador.** Traduz intenção (PRD, texto livre) em contrato
  (spec, estruturado). É onde mora a interpretação, com o dev olhando.
- **Fábrica = executor.** Recebe contrato fechado e executa sem
  reinterpretar. Determinística, repetível, auditável.
- **Gate humano na revisão do lote**, não spec a spec durante a execução.

A fábrica **não** recebe PRD direto: interpretar intenção no meio da
execução transformaria cada spec numa conversa, que é o que se quer evitar.

## 2. Template de spec: o quê × como

A spec declara **o quê** será entregue; o **como** (stages, gates, harness,
modelo) mora num perfil referenciado (`profile: "backend-java"`), com
sobrescritas pontuais em `overrides:`. Arquivos de referência:

- `specs/template.yaml` — template comentado da spec.
- `profiles/backend-java.yaml` — perfil backend com stages, gates
  determinísticos, goldfish review, gates humanos e limites locais.

Campos que fazem diferença prática:

| Campo | Por quê |
|-------|---------|
| `source.prd` + `source.prd_hash` | PRD mudou depois da spec gerada ⇒ spec marcada desatualizada, em vez de executar contrato velho |
| `acceptance_criteria[]` com `id` e `prd_ref` | Rastreabilidade PRD → critério → teste; goldfish review verifica critério a critério |
| `open_questions[]` | A skill é proibida de chutar regra de negócio; o que o PRD não responde o dev resolve na revisão do lote |
| `target.modules[]` | Detecta conflito provável entre specs do mesmo lote |
| `depends_on[]` | A fila respeita a ordem entre specs |
| `risk` | Define gates extras e aprovação obrigatória antes do PR |
| `generated_by.skill_version` | Liga a qualidade da spec à versão da skill (loop de aprendizado) |

### Skill PRD → spec confiável

1. **Schema fechado com validação determinística** (campos, tipos,
   dependências existentes, critério de aceite sem texto vago). Spec
   inválida não entra na fila.
2. **Exemplos bons dentro da skill**: 2–3 specs reais de backend do time
   como referência de qualidade.
3. **Análise do lote**: ao gerar N specs, apontar dependências e conflitos
   prováveis (mesmo módulo) antes da revisão do dev.
4. **Versão registrada** em cada spec gerada.

## 3. Loop de aprendizado

Cada execução gera sinais; os sinais bons viram conhecimento reutilizável.
Sem isso a fábrica erra igual para sempre; com isso ela melhora a cada spec,
e o conhecimento fica mesmo trocando de modelo ou harness.

```
execução da spec ──▶ sinais ──▶ triagem humana ──▶ promoção
       ▲                                                │
       │                                                ▼
próxima spec ◀── validação (golden specs) ◀── skill / base / template
```

### 3.1 Sinais capturados automaticamente

- Reprovação do goldfish review (com achados estruturados).
- Gate determinístico que quebrou (build, teste, ArchUnit, contrato).
- Comentário de reviewer humano no PR.
- Retrabalho: quantas voltas até aprovar.
- Defeito que escapou para produção (ligado à spec/PR de origem).

Cada sinal nasce ligado à spec, ao stage e à **versão da skill/base**
usada na execução.

### 3.2 Triagem humana, rápida

O agente propõe: “isso parece regra geral, quer promover?”. O dev aceita,
edita ou descarta em segundos. **Nada entra na base sozinho** — aprendizado
automático sem curadoria vira lixo acumulado e regra errada replicada em
escala.

Separar **fato** de **opinião do modelo**: “ArchUnit reprovou 4 vezes por
controller chamando repository direto” é fato e pode virar regra; “o código
poderia estar mais elegante” é opinião e não vira nada. Só promove sinal
com evidência.

### 3.3 Promoção para o lugar certo

| Tipo de aprendizado | Destino |
|---------------------|---------|
| Erro recorrente de padrão de código | Base de conhecimento |
| Procedimento repetido | Skill |
| Estrutura recorrente de entrega | Template de spec / perfil |
| Critério que o review sempre cobra | Checklist do goldfish review |
| Critério de aceite mal escrito no PRD | Exemplos e lint da skill PRD→spec |

### 3.4 Validação antes de valer para o time

Conjunto pequeno de **golden specs** (5–10 entregas típicas de backend)
roda com a nova versão da base/skill e compara: aprovou de primeira mais
vezes? Quebrou algo que antes passava? Só promove o que melhora sem
regredir. É teste de regressão para conhecimento.

### 3.5 Local × time

- **Aprendizado pessoal** fica na máquina do dev (preferência, atalho,
  contexto do projeto dele).
- **Regra do time** sobe via PR no repositório da base/skills, revisada
  como código. Respeita o ritmo de cada um sem fragmentar o padrão.

### 3.6 Primeira versão (mínima)

Ao final de cada spec, gerar um **relatório de sinais** e uma lista de
**propostas de aprendizado** para o dev aprovar; as aprovadas viram commit
na base/skills. Golden specs e métricas agregadas vêm depois, com volume.

## 4. Relação com as issues existentes

- A issue #1 passa a ser o **contrato de entrada PRD → spec** (skill,
  schema, validação, revisão de lote), não um decompositor interno da
  fábrica — a solicitação já chega pronta da camada de cima (b.ia/PRD).
- O loop de aprendizado vira issue própria.
- Template e perfil de referência entram como arquivos do repo para a
  implementação partir deles.
