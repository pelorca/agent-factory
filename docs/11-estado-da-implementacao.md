# Estado da implementação — o que existe de verdade

> Atualizado em 22/12/2026. Este documento é a fonte da verdade sobre
> o que está implementado; os docs 01–07 descrevem a visão original e
> partes deles ainda não existem no código.

## Implementado (PRs #21–#56)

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
| PandaBot app de bandeja, janela nativa (WebView2 no Windows), layout em caixinhas, popup de aprovação, seletor de arquivos, janela única | ✅ (#39, #40) |
| Chat ACP embutido (Claude via adaptador, Copilot/Kiro nativos) | ✅ protótipo (#41; fs/terminal e sessões: issues #43/#45) |
| Fila local real ligada à UI, lote imutável por hash, checkpoint, dependências, retry de job falhado | ✅ (#51 + retry) |
| Gates/revisão/PR vinculados ao candidato testado (commit + árvore) | ✅ (#52) |
| Mapa de execução e tela de aprovação com evidências reais | ✅ (#54, #55) |
| Instalador Windows com atalho | ✅ (#53) |

## Ainda não existe

- Skill PRD → spec em si (é do time; o contrato e a análise do lote existem).
- Execução paralela de specs com limite (decisão atual: fila serial, uma spec por vez; `max_parallel_specs` ainda sem efeito).
- PR automático com feedback do CI voltando ao agente.
- Janela nativa no macOS (WKWebView; hoje fallback para navegador) e distribuição pelo panda-cli.
- Golden specs do loop de aprendizado.
