> ⚠️ Documento histórico da visão original. O desenho vigente está nos docs 09–11 e o estado real do código em `docs/11-estado-da-implementacao.md`.

# Melhorias: Recuperação, Status, Limpeza e Commit Real

## Resumo das alterações

Esta documentação descreve as melhorias implementadas em recuperação de falha, status centralizado, limpeza automática e commit/PR real.

---

## 1. Recuperação de falha (retry + resume)

### Como funciona

Cada stage pode definir `max_retries` (default: 3). Se um stage falhar:

1. O invoke incrementa `retry_count` no `engine/state.json`
2. Chama `on-stage-error.sh/.ps1` que move a spec para `specs/error/`
3. Notifica desktop com som de alerta

### Recuperar uma spec com erro

```bash
# Mac/Linux
./engine/recovery.sh specs/error/minha-feature-123.error.yaml backend_impl

# Windows
.\engine\recovery.ps1 -SpecFile specs\error\minha-feature-123.error.yaml -StageName backend_impl
```

Sem argumentos, o recovery usa o último estado salvo em `engine/state.json` e tenta recuperar o stage que falhou.

### Exemplo de spec com max_retries

```yaml
stages:
  - name: "backend_impl"
    harness: "kiro"
    model: "kiro/sonnet-4"
    max_retries: 5
    input: "specs/approved/feature.yaml"
    output: "specs/done/feature/backend/"
    trigger_file: "specs/done/feature/backend/.done"
    next: "frontend_impl"
```

---

## 2. Status centralizado

Comando para visualizar todas as specs em um olhar:

```bash
# Mac/Linux
./engine/status.sh

# Windows
.\engine\status.ps1
```

Exibe:
- Pending (aguardando aprovação)
- Approved (aprovadas, aguardando execução)
- Em andamento (em done/, com stage atual do state.json)
- Review (em goldfish_review)
- Erro (em specs/error/)
- Arquivadas (concluídas, em specs/archive/)

---

## 3. Limpeza automática

Rotação de logs e arquivamento de specs antigas:

```bash
# Mac/Linux - logs > 30 dias, specs > 90 dias
./engine/cleanup.sh 30 90

# Windows
.\engine\cleanup.ps1 -DaysToKeepLogs 30 -DaysToKeepSpecs 90
```

O que faz:
- Remove logs antigos (> 30 dias por padrão)
- Move specs antigas de `done/` para `archive/` (> 90 dias)
- Remove specs de erro antigas (> 90 dias)
- Remove arquivos de pausa órfãos (> 7 dias)

---

## 4. Commit e PR real

O hook `on-pr-created.sh/.ps1` agora faz de verdade:

1. `git add -A` no repositório
2. `git commit` com mensagem descritiva
3. `git push` para o branch atual
4. `gh pr create` para abrir o PR (se o `gh` CLI estiver disponível)

### Exemplo de saída

```
[14:32:15] [hook:pr-created] Iniciando commit e PR para spec: specs/done/feature/backend/
[14:32:16] [hook:pr-created] Commit realizado: a1b2c3d
[14:32:17] [hook:pr-created] Push realizado para branch: feature-xyz
[14:32:18] [hook:pr-created] PR criado: https://github.com/user/repo/pull/42
[14:32:18] [hook:pr-created] Spec arquivada em: specs/archive/feature.yaml
```

Notificação desktop: "PR Criado" com o título do PR.

---

## 5. Testes de integridade (self-check)

Comando para verificar se tudo está instalado corretamente:

```bash
# Mac/Linux
./engine/test.sh

# Windows
.\engine\test.ps1
```

Verifica:
- Estrutura de diretórios
- Arquivos essenciais (engine, harnesses, hooks, installers)
- Validação da spec de exemplo
- Dependências externas (fswatch, yq, jq, git, kiro, gh, claude)

---

## Fluxo completo atualizado

```
1. Usuário cria spec em specs/pending/
2. Usuário move spec para specs/approved/
3. approved-watcher detecta → on-spec-approved.sh (valida + notifica + cria trigger_file)
4. Watcher do harness do stage 1 adquire state-lock
5. Verifica se é sua vez → executa invoke.sh
6. Se sucesso: trigger_file + on-stage-complete.sh (notifica)
7. Se falha: on-stage-error.sh (incrementa retry, move para specs/error/, notifica com alerta)
8. Recuperar: engine/recovery.sh (tenta novamente até max_retries)
9. Libera state-lock
10. Próximo watcher detecta e repete até next == null
11. pr_creation: git add, commit, push, gh pr create (notifica)
12. Spec movida para specs/archive/
```

---

## Comandos rápidos

| Comando | Propósito |
|---------|-----------|
| `./engine/status.sh` | Ver todas as specs |
| `./engine/test.sh` | Self-check de integridade |
| `./engine/recovery.sh <spec> <stage>` | Recuperar stage com erro |
| `./engine/cleanup.sh [dias_logs] [dias_specs]` | Limpeza de logs e specs antigas |
| `./engine/validate-spec.sh <spec>` | Validar spec antes de aprovar |