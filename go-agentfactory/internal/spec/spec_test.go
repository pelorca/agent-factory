package spec

import (
	"strings"
	"testing"
)

const legacySpec = `
spec_id: "example-feature"
title: "Exemplo"
entry_point: "kiro"
default_model: "kiro/sonnet-4"
stages:
  - name: "backend_impl"
    harness: "kiro"
    model: "kiro/sonnet-4"
    max_retries: 3
    input: "specs/approved/example-feature.yaml"
    output: "specs/done/example-feature/backend/"
    trigger_file: "specs/done/example-feature/backend/.done"
    next: "goldfish_review"
  - name: "goldfish_review"
    harness: "claude"
    input:
      - "specs/approved/example-feature.yaml"
      - "specs/done/example-feature/"
    output: "specs/review/example-feature.md"
    next: null
`

func TestParseLegacySpecSemAspasResiduais(t *testing.T) {
	s, err := ParseBytes([]byte(legacySpec))
	if err != nil {
		t.Fatal(err)
	}
	if s.Stages[0].Name != "backend_impl" {
		t.Fatalf("nome do stage com resíduo: %q", s.Stages[0].Name)
	}
	if len(s.Stages[1].Input) != 2 {
		t.Fatalf("input em lista não parseado: %v", s.Stages[1].Input)
	}
}

func TestParseTemplateNovo(t *testing.T) {
	s, err := Parse("../../../specs/template.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if s.Profile != "backend-java" || len(s.Criteria) != 2 {
		t.Fatalf("template inesperado: %+v", s)
	}
}

func TestValidateRejeitaNextInexistente(t *testing.T) {
	bad := strings.Replace(legacySpec, `next: "goldfish_review"`, `next: "nao_existe"`, 1)
	if _, err := ParseBytes([]byte(bad)); err == nil || !strings.Contains(err.Error(), "nao_existe") {
		t.Fatalf("esperava erro de next inexistente, veio: %v", err)
	}
}

func TestValidateRejeitaCampoDesconhecidoEHarnessInvalido(t *testing.T) {
	if _, err := ParseBytes([]byte(legacySpec + "\ncampo_inventado: 1\n")); err == nil {
		t.Fatal("campo desconhecido deveria ser erro")
	}
	bad := strings.Replace(legacySpec, `harness: "kiro"`, `harness: "desconhecido"`, 1)
	if _, err := ParseBytes([]byte(bad)); err == nil {
		t.Fatal("harness desconhecido deveria ser erro")
	}
}

func TestValidateRejeitaCiclo(t *testing.T) {
	bad := strings.Replace(legacySpec, "next: null", `next: "backend_impl"`, 1)
	if _, err := ParseBytes([]byte(bad)); err == nil || !strings.Contains(err.Error(), "ciclo") {
		t.Fatalf("esperava erro de ciclo, veio: %v", err)
	}
}
