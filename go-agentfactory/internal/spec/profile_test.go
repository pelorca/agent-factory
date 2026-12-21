package spec

import "testing"

func TestLoadProfileBackendJava(t *testing.T) {
	p, err := LoadProfile("../../../profiles", "backend-java")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Stages) != 4 || p.Stages[1].Type != "deterministic" {
		t.Fatalf("perfil inesperado: %+v", p.Stages)
	}
	if p.Stages[0].Next != "gates" || p.Stages[3].Next != "" {
		t.Fatalf("encadeamento errado: %+v", p.Stages)
	}
}

func TestResolveStagesDoTemplate(t *testing.T) {
	s, err := Parse("../../../specs/template.yaml")
	if err != nil {
		t.Fatal(err)
	}
	stages, _, err := ResolveStages(s, "../../../profiles")
	if err != nil || len(stages) != 4 {
		t.Fatalf("resolve falhou: %v %d", err, len(stages))
	}
}
