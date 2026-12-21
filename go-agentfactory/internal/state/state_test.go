package state

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func setup(t *testing.T) {
	t.Helper()
	t.Setenv("AGENTFACTORY_STATE_DIR", t.TempDir())
}

func TestWriteReadRoundTripAtomico(t *testing.T) {
	setup(t)
	want := New("feature-x", "backend_impl")
	want.RetryCount = 2
	if err := Write("feature-x", want); err != nil {
		t.Fatal(err)
	}
	got := Read("feature-x")
	if got.CurrentStage != "backend_impl" || got.RetryCount != 2 || got.Status != StatusRunning {
		t.Fatalf("round trip divergiu: %+v", got)
	}
	if got.StartedAt == "placeholder" || !strings.Contains(got.StartedAt, "T") {
		t.Fatalf("timestamp inválido: %q", got.StartedAt)
	}
	entries, _ := os.ReadDir(Dir("feature-x"))
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Fatalf("temporário vazou: %s", e.Name())
		}
	}
	if filepath.Base(Path("feature-x")) != "state.json" {
		t.Fatal(Path("feature-x"))
	}
}

func TestReadInexistenteRetornaVazio(t *testing.T) {
	setup(t)
	if got := Read("nada"); got.CurrentSpec != "" {
		t.Fatalf("esperava vazio, veio %+v", got)
	}
}

func TestRecoverMarcaRunningOrfao(t *testing.T) {
	setup(t)
	Write("feature-y", New("feature-y", "gates"))
	got, recovered := Recover("feature-y")
	if !recovered || got.Status != StatusRecovered || got.RecoveredAt == "" {
		t.Fatalf("recuperação falhou: %+v %v", got, recovered)
	}
	if len(got.History) < 2 {
		t.Fatalf("histórico deveria registrar a recuperação: %+v", got.History)
	}
	if _, again := Recover("feature-y"); again {
		t.Fatal("segunda recuperação não deveria disparar")
	}
}
