> ⚠️ Documento histórico da visão original. O desenho vigente está nos docs 09–11 e o estado real do código em `docs/11-estado-da-implementacao.md`.

# Melhorias - Hooks e Fluxo

## Resumo das alterações

Esta documentação descreve as melhorias implementadas em hooks e fluxo de execução do AgentFactory.

## Novos componentes

### 1. State Lock (`engine/state-lock.sh` / `.ps1`)

Previne race condition entre os 3 watchers (kiro, copilot, claude) que escutam a mesma pasta `specs/`.

- Usa `mkdir` como lock atômico (bash) ou `New-Item -Directory` (pwsh)
- Timeout configurável (default 30s)
- Watchers adquirem lock antes de verificar se é a vez deles e executar o stage

### 2. Hook de erro (`hooks/on-stage-error.sh` / `.ps1`)

Executado quando um stage falha (CLI retorna código != 0 ou exceção).

- Copia a spec para `specs/error/` com timestamp
- Atualiza `engine/state.json` com `error`, `error_file`, `failed_at`
- Para o pipeline (não cria trigger_file do próximo stage)

### 3. Watcher de specs aprovadas (`hooks/on-spec-approved-watcher.sh` / `.ps1`)

Watcher dedicado que escuta `specs/approved/` e dispara `on-spec-approved.sh` automaticamente.

- Processa specs já aprovadas no startup
- Monitora novas specs em tempo real via fswatch / FileSystemWatcher
- Garante que o hook `on-spec-approved` seja sempre chamado

### 4. Validador de spec (`engine/validate-spec.sh` / `.ps1`)

Valida a estrutura YAML antes de iniciar o pipeline:

- Campos obrigatórios: spec_id, title, entry_point, default_model, stages
- entry_point deve ser kiro|copilot|claude
- Cada stage deve ter: name, harness, input, output, trigger_file, next
- harness de cada stage deve ser válido

### 5. Pausa entre stages

Campo `pause_before_next: true` na spec. Quando verdadeiro:

- O invoke cria arquivo `specs/pause/<stage>.resume`
- O pipeline aguarda remoção manual do arquivo para continuar
- Útil para aprovação manual entre stages

## Fluxo atualizado

```
1. Usuário cria spec em specs/pending/
2. Usuário move spec para specs/approved/
3. on-spec-approved-watcher detecta e executa on-spec-approved.sh
4. on-spec-approved.sh valida spec + cria trigger_file do stage 1
5. Watcher do harness do stage 1 adquire state-lock
6. Verifica se é sua vez (harness do stage atual)
7. Executa invoke.sh com --pause-before-next se configurado
8. Se sucesso: cria trigger_file + chama on-stage-complete.sh
9. Se falha: chama on-stage-error.sh, move spec para specs/error/
10. Libera state-lock
11. Próximo watcher detecta trigger_file e repete
```

## Espec YAML com pause

```yaml
stages:
  - name: "backend_impl"
    harness: "kiro"
    model: "kiro/sonnet-4"
    input: "specs/approved/feature.yaml"
    output: "specs/done/feature/backend/"
    trigger_file: "specs/done/feature/backend/.done"
    pause_before_next: true    # <-- pausa antes do próximo stage
    next: "frontend_impl"
```

## Installers atualizados

- `install-mac.sh`: copia state-lock.sh, on-stage-error.sh, on-spec-approved-watcher.sh, validate-spec.sh
- `install-windows.ps1`: copia state-lock.ps1, on-stage-error.ps1, on-spec-approved-watcher.ps1, validate-spec.ps1
- Ambos criam diretório `specs/pause/`
- LaunchAgents/NSSM incluem o watcher de approved/

## Como usar

```bash
# 1. Validar spec antes de mover para approved
./engine/validate-spec.sh specs/pending/minha-feature.yaml

# 2. Mover para approved (dispara watcher automaticamente)
mv specs/pending/minha-feature.yaml specs/approved/

# 3. Se houver erro, spec vai para specs/error/
ls specs/error/

# 4. Para remover pausa entre stages
rm specs/pause/backend_impl.resume
```
