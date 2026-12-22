package runner

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentfactory/internal/spec"
	"agentfactory/internal/state"
)

func chdir(t *testing.T, dir string) {
	t.Helper()
	old, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chdir(old) })
}

func testSpec(dir string) *spec.Spec {
	return &spec.Spec{
		SpecID: "feature-x", Title: "X",
		Stages: []spec.Stage{{
			Name: "impl", Harness: "claude", Model: "claude/sonnet-4",
			Output:      spec.StringList{filepath.Join(dir, "out") + string(os.PathSeparator)},
			TriggerFile: filepath.Join(dir, "out", ".done"),
		}},
	}
}

func TestCLIAusenteFalhaSemTrigger(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	r := New(dir, "", testSpec(dir))
	r.Options.NoIsolation = true
	r.Options.LogDir = filepath.Join(dir, "logs")
	r.Options.LookPath = func(string) (string, error) { return "", errors.New("not found") }
	if err := r.Run(); err == nil || !strings.Contains(err.Error(), "não encontrado") {
		t.Fatalf("esperava falha de CLI ausente, veio: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "out", ".done")); !os.IsNotExist(err) {
		t.Fatal("trigger não deveria existir após falha")
	}
	log, err := os.ReadFile(filepath.Join(dir, "logs", "feature-x", "impl.log"))
	if err != nil || !strings.Contains(string(log), "status: erro") {
		t.Fatalf("log de erro ausente: %v %s", err, log)
	}
}

func TestDryRunNaoCriaTrigger(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	r := New(dir, "", testSpec(dir))
	r.Options.DryRun = true
	r.Options.NoIsolation = true
	r.Options.LogDir = filepath.Join(dir, "logs")
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "out", ".done")); !os.IsNotExist(err) {
		t.Fatal("dry-run não deveria criar trigger")
	}
	if _, err := os.Stat(filepath.Join(dir, "out", "claude-prompt.md")); err != nil {
		t.Fatal("dry-run deveria escrever o prompt")
	}
}

func TestTimeoutDoStage(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	s := testSpec(dir)
	r := New(dir, "", s)
	r.Options.NoIsolation = true
	r.Options.LogDir = filepath.Join(dir, "logs")
	r.Options.LookPath = func(string) (string, error) { return "/bin/true", nil }
	r.Options.StageTimeout = 50 * time.Millisecond
	r.Options.RunCommand = func(ctx context.Context, name string, args []string, stdin string) (string, error) {
		<-ctx.Done()
		return "", ctx.Err()
	}
	if err := r.Run(); err == nil || !strings.Contains(err.Error(), "timeout") {
		t.Fatalf("esperava erro de timeout, veio: %v", err)
	}
}

func TestGateVermelhoBloqueia(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	s := testSpec(dir)
	s.Stages = []spec.Stage{{Name: "gates", Type: "deterministic",
		Commands: []string{"echo ok", "exit 3"}}}
	r := New(dir, "", s)
	r.Options.NoIsolation = true
	r.Options.LogDir = filepath.Join(dir, "logs")
	if err := r.Run(); err == nil || !strings.Contains(err.Error(), "gate falhou") {
		t.Fatalf("esperava gate vermelho, veio: %v", err)
	}
}

func TestGateVerdePassa(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	s := testSpec(dir)
	s.Stages = []spec.Stage{{Name: "gates", Type: "deterministic",
		Commands: []string{"echo ok"}}}
	r := New(dir, "", s)
	r.Options.NoIsolation = true
	r.Options.LogDir = filepath.Join(dir, "logs")
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
}

func TestRetryComFeedbackAtePassar(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	s := testSpec(dir)
	s.Stages[0].MaxRetries = 3
	r := New(dir, "", s)
	r.Options.NoIsolation = true
	r.Options.LogDir = filepath.Join(dir, "logs")
	r.Options.LookPath = func(string) (string, error) { return "/bin/true", nil }
	calls := 0
	var lastPrompt string
	r.Options.RunCommand = func(ctx context.Context, name string, args []string, stdin string) (string, error) {
		calls++
		lastPrompt = stdin
		if calls < 3 {
			return "erro", errors.New("build quebrado")
		}
		return "ok", nil
	}
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	if calls != 3 || !strings.Contains(lastPrompt, "Correção solicitada") {
		t.Fatalf("retry/feedback falhou: calls=%d prompt=%q", calls, lastPrompt)
	}
}

func TestReviewChangesRequestedVoltaParaImpl(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	out := filepath.Join(dir, "out") + string(os.PathSeparator)
	s := &spec.Spec{SpecID: "feature-y", Title: "Y", Stages: []spec.Stage{
		{Name: "impl", Harness: "claude", Model: "m", Output: spec.StringList{out}, Next: "review"},
		{Name: "review", Harness: "claude", Model: "m", Output: spec.StringList{out}, Verdict: "structured"},
	}}
	r := New(dir, "", s)
	r.Options.NoIsolation = true
	r.Options.LogDir = filepath.Join(dir, "logs")
	r.Options.LookPath = func(string) (string, error) { return "/bin/true", nil }
	reviews := 0
	r.Options.RunCommand = func(ctx context.Context, name string, args []string, stdin string) (string, error) {
		if strings.Contains(stdin, "Stage: review") {
			reviews++
			verdict := "approved"
			if reviews == 1 {
				verdict = "changes_requested"
			}
			os.MkdirAll(out, 0o755)
			os.WriteFile(filepath.Join(out, "verdict.json"),
				[]byte(`{"verdict":"`+verdict+`","findings":["AC2 sem teste"]}`), 0o644)
		}
		return "ok", nil
	}
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	if reviews != 2 {
		t.Fatalf("esperava 2 reviews (volta ao impl), veio %d", reviews)
	}
}

func TestRestartDoesNotRepeatCompletedStage(t *testing.T) {
	dir := t.TempDir()
	chdir(t, dir)
	s := testSpec(dir)
	s.Stages[0].Next = "two"
	s.Stages = append(s.Stages, spec.Stage{Name: "two", Harness: "claude", Model: "m"})
	r := New(dir, "", s)
	r.Options.NoIsolation = true
	r.Options.LookPath = func(string) (string, error) { return "fake", nil }
	calls := 0
	r.Options.RunCommand = func(context.Context, string, []string, string) (string, error) {
		calls++
		if calls == 1 {
			if err := state.Pause(s.SpecID); err != nil {
				t.Fatal(err)
			}
		}
		return "ok", nil
	}
	r.Options.QueueMode = true
	if err := r.Run(); !errors.Is(err, ErrHeld) {
		t.Fatalf("wanted checkpoint pause: %v", err)
	}
	st := state.Read(s.SpecID)
	if st.Status != state.StatusPaused || st.LastCompleted != "impl" || st.CurrentStage != "two" {
		t.Fatalf("%+v", st)
	}
	if err := state.Resume(s.SpecID); err != nil {
		t.Fatal(err)
	}
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || state.Read(s.SpecID).Status != state.StatusCompleted {
		t.Fatalf("calls=%d", calls)
	}
}
