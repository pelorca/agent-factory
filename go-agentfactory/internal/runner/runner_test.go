package runner

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"agentfactory/internal/approval"
	"agentfactory/internal/pullrequest"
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
	if st.Status != state.StatusPaused || st.LastCompleted != "impl" || st.CurrentStage != "two" || strings.Join(st.StageOrder, ",") != "impl,two" {
		t.Fatalf("%+v", st)
	}
	// Simulate a checkpoint written before StageOrder existed.
	st.StageOrder = nil
	if err := state.Write(s.SpecID, st); err != nil {
		t.Fatal(err)
	}
	if err := state.Resume(s.SpecID); err != nil {
		t.Fatal(err)
	}
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	if final := state.Read(s.SpecID); calls != 2 || final.Status != state.StatusCompleted || strings.Join(final.StageOrder, ",") != "impl,two" {
		t.Fatalf("calls=%d", calls)
	}
}

func pilotRepo(t *testing.T) (dir, repo, base string) {
	t.Helper()
	dir = t.TempDir()
	chdir(t, dir)
	repo = filepath.Join(dir, "target")
	if err := os.Mkdir(repo, 0700); err != nil {
		t.Fatal(err)
	}
	git := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = repo
		b, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %s %v", args, b, err)
		}
		return strings.TrimSpace(string(b))
	}
	git("init", "-b", "main")
	git("config", "user.name", "Fixture")
	git("config", "user.email", "fixture@example.invalid")
	if err := os.WriteFile(filepath.Join(repo, "App.java"), []byte("base\n"), 0600); err != nil {
		t.Fatal(err)
	}
	git("add", ".")
	git("commit", "-m", "base")
	base = git("rev-parse", "HEAD")
	return dir, repo, base
}

func pilotSpec(repo string) *spec.Spec {
	return &spec.Spec{SpecID: "pilot", Title: "Piloto", Target: spec.Target{Repo: repo, BaseBranch: "main"}, Stages: []spec.Stage{
		{Name: "backend_impl", Harness: "claude", Model: "fixture", Next: "gates"},
		{Name: "gates", Type: "deterministic", Commands: []string{"maven-fixture"}, Next: "goldfish_review"},
		{Name: "goldfish_review", Harness: "claude", Model: "fixture", Verdict: "structured", Next: "pr_creation"},
		{Name: "pr_creation"},
	}}
}

func TestGatesReviewApprovalAndPRShareOneRevision(t *testing.T) {
	dir, repo, base := pilotRepo(t)
	s := pilotSpec(repo)
	r := New(dir, "", s)
	r.Options.QueueMode = true
	r.Options.LookPath = func(string) (string, error) { return "fixture", nil }
	impl, gate, review, published := 0, 0, 0, 0
	r.Options.RunCommand = func(ctx context.Context, name string, args []string, stdin string) (string, error) {
		switch {
		case strings.Contains(stdin, "Stage: backend_impl"):
			impl++
			if impl == 2 && !strings.Contains(stdin, "regra do Maven") {
				t.Fatal("sem diagnóstico no retorno ao desenvolvimento")
			}
			return "", os.WriteFile(filepath.Join(r.Options.WorkDir, "App.java"), []byte(fmt.Sprintf("candidato-%d\n", impl)), 0600)
		case strings.Contains(strings.Join(args, " "), "maven-fixture"):
			if !strings.Contains(r.Options.WorkDir, "agentfactory-gates-") {
				t.Fatal("gates sem checkout limpo dedicado")
			}
			if b, err := os.ReadFile(filepath.Join(r.Options.WorkDir, "App.java")); err != nil || !strings.Contains(string(b), "candidato-") {
				t.Fatalf("candidato ausente no checkout dos gates: %q %v", b, err)
			}
			gate++
			if gate == 1 {
				return "regra do Maven", errors.New("falha esperada")
			}
			return "verde", nil
		case strings.Contains(stdin, "Stage: goldfish_review"):
			review++
			return `{"verdict":"approved","findings":[]}`, nil
		default:
			t.Fatalf("comando inesperado: %s %v", name, args)
			return "", nil
		}
	}
	r.Options.PublishPR = func(ctx context.Context, req pullrequest.Request, _ pullrequest.Command) (pullrequest.Result, error) {
		published++
		if req.Commit == base || req.Tree == "" {
			t.Fatalf("arg: %+v", req)
		}
		if published == 1 {
			return pullrequest.Result{}, fmt.Errorf("falha transitória antes de confirmar PR")
		}
		return pullrequest.Result{URL: "https://github.com/example/test/pull/12", Head: req.Commit}, nil
	}
	if err := r.Run(); !errors.Is(err, ErrHeld) {
		t.Fatalf("esperava gate humano: %v", err)
	}
	if impl != 2 || gate != 2 || review != 1 {
		t.Fatalf("impl=%d gate=%d review=%d", impl, gate, review)
	}
	a, err := approval.Read(s.SpecID)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(a.Evidence.Revision.Diff, "candidato-2") || a.Evidence.Revision.Head == base || a.Evidence.Review == "" {
		t.Fatalf("evidência: %+v", a)
	}
	if err := approval.Decide(s.SpecID, a.ID, true, "fixture", ""); err != nil {
		t.Fatal(err)
	}
	if err := r.Run(); err == nil {
		t.Fatal("marcou concluída apesar do PR não confirmado")
	}
	if st := state.Read(s.SpecID); st.Status == state.StatusCompleted || st.PRUrl != "" {
		t.Fatalf("%+v", st)
	}
	// Explicit retry resumes from PR, not from implementation or review.
	r.Options.QueueMode = false
	if err := r.Run(); err != nil {
		t.Fatal(err)
	}
	st := state.Read(s.SpecID)
	if st.Status != state.StatusCompleted || st.PRHead != a.Evidence.Revision.Head || impl != 2 || gate != 2 || review != 1 || published != 2 {
		t.Fatalf("estado=%+v; impl=%d gate=%d review=%d PR=%d", st, impl, gate, review, published)
	}
	if b, err := os.ReadFile(filepath.Join(repo, "App.java")); err != nil || string(b) != "base\n" {
		t.Fatalf("checkout principal mudou: %q %v", b, err)
	}
}
