# Claude Agent - Stage: {{STAGE_NAME}}

## Contexto
- **Spec**: {{SPEC_FILE}}
- **Input**: {{INPUT}}
- **Output**: {{OUTPUT}}
- **Model**: {{MODEL}}

## Instruções
Você está executando o stage **{{STAGE_NAME}}** da spec definida em {{SPEC_FILE}}.

### Input
O input para este stage está em: `{{INPUT}}`

### Output Esperado
Gere o resultado em: `{{OUTPUT}}`

### Regras
1. Leia a spec completa para entender o contexto geral
2. Foque apenas no stage atual
3. Escreva arquivos apenas no diretório de output
4. Crie um arquivo `.done` no output ao finalizar
5. Não modifique arquivos fora do output

### Goldfish Review (se stage == goldfish_review)
- Você NÃO tem contexto do desenvolvimento anterior
- Avalie APENAS: spec + código gerado
- Verifique: requisitos atendidos, testes, padrões, segurança

---
*Prompt gerado automaticamente pelo AgentFactory*