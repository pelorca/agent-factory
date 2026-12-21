# Estado da implementação — o que existe de verdade

> Atualizado em 21/12/2026. Este documento é a fonte da verdade sobre
> o que está implementado; os docs 01–07 descrevem a visão original e
> partes deles ainda não existem no código.

## Implementado (PRs empilhados #21–#33)

| Área | Estado |
|------|--------|
| Parser YAML + validação + `validate` | ✅ |
| Testes + CI Linux/macOS/Windows | ✅ (workflow aguarda ativação manual, ver PR #22) |
| Falso verde, timeout, logs, `--dry-run` | ✅ |
| Estado por spec, atômico, recuperação, histórico | ✅ |
| Worktree isolado por spec | ✅ |
| Perfil backend-java + gates determinísticos | ✅ |
| Loop de correção (retries + veredito do goldfish) | ✅ |
| Gate humano real (CLI + arquivo de aprovação) | ✅ |
| Lote PRD→spec: DAG, conflitos, open_questions | ✅ |
| Harnesses headless + `doctor` | ✅ |
| Auditoria + mascaramento de segredos | ✅ |
| Loop de aprendizado com triagem humana | ✅ (golden specs: evolução) |
| Métricas locais | ✅ |
| PandaBot UI embutida, pause por card, upload | ✅ |
| Autostart + notificação de decisão | ✅ (ícone systray nativo: panda-cli) |
| Atualização segura de skills/MCPs | ✅ (download: panda-cli) |

## Ainda não existe

- Skill PRD → spec em si (é do time; o contrato e a análise do lote existem).
- Execução paralela de specs com limite (hoje: uma por processo).
- PR automático com feedback do CI voltando ao agente.
- Ícone de bandeja nativo e instalador (panda-cli).
- Golden specs do loop de aprendizado.
