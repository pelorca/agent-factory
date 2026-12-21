package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWriteReadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	specFile := filepath.Join(dir, "feature.yaml")
	want := State{CurrentSpec: "feature", CurrentStage: "backend_impl", RetryCount: 2}
	if err := Write(specFile, want); err != nil {
		t.Fatal(err)
	}
	got := Read(specFile)
	if got.CurrentSpec != want.CurrentSpec || got.CurrentStage != want.CurrentStage || got.RetryCount != 2 {
		t.Fatalf("round trip divergiu: %+v", got)
	}
	if _, err := os.Stat(Path(specFile)); err != nil {
		t.Fatal(err)
	}
}

func TestReadInexistenteRetornaVazio(t *testing.T) {
	got := Read(filepath.Join(t.TempDir(), "nada.yaml"))
	if got.CurrentSpec != "" {
		t.Fatalf("esperava estado vazio, veio %+v", got)
	}
}
