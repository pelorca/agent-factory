package pullrequest

import (
	"context"
	"fmt"
	"io"
	"strings"
	"testing"
)

func TestPublishReconcilesAfterCreateInterruptAndNeverDuplicates(t *testing.T) {
	r := Request{SpecID: "test", Title: "Teste", Base: "main", Head: "spec/test", Commit: strings.Repeat("a", 40), Tree: strings.Repeat("b", 40), Body: "evidence"}
	creates, pushes, lists := 0, 0, 0
	observed := func(ctx context.Context, name string, args []string, stdin io.Reader) (string, error) {
		a := strings.Join(args, " ")
		switch {
		case name == "git" && strings.HasPrefix(a, "remote"):
			return "https://github.com/example/sample.git", nil
		case name == "git" && a == "branch --show-current":
			return r.Head, nil
		case name == "git" && strings.HasPrefix(a, "push "):
			pushes++
			if !strings.Contains(a, r.Commit+":refs/heads/spec/test") {
				t.Fatalf("push sem candidato: %s", a)
			}
			return "", nil
		case name == "gh" && strings.HasPrefix(a, "auth status"):
			return "", nil
		case name == "gh" && strings.HasPrefix(a, "pr list"):
			lists++
			if lists == 2 {
				return "", fmt.Errorf("rede indisponível ao confirmar o PR após o push")
			}
			if creates == 0 {
				return "[]", nil
			}
			return fmt.Sprintf(`[{"url":"https://github.com/example/sample/pull/12","headRefOid":%q,"headRefName":"spec/test","baseRefName":"main","state":"OPEN"}]`, r.Commit), nil
		case name == "gh" && strings.HasPrefix(a, "pr create"):
			creates++
			return "", fmt.Errorf("interrupção após o envio")
		default:
			t.Fatalf("comando não esperado %s %s", name, a)
			return "", nil
		}
	}
	if res, err := Publish(context.Background(), r, observed); err == nil || res.URL != "" {
		t.Fatalf("publicação não confirmada: %+v %v", res, err)
	}
	for i := 0; i < 2; i++ {
		res, err := Publish(context.Background(), r, observed)
		if err != nil || res.Head != r.Commit {
			t.Fatalf("%+v %v", res, err)
		}
	}
	if creates != 1 || pushes != 1 {
		t.Fatalf("creates=%d pushes=%d", creates, pushes)
	}
}

func TestPublishDoesNotTouchDifferentPR(t *testing.T) {
	r := Request{SpecID: "test", Base: "main", Head: "spec/test", Commit: "candidate", Tree: "tree"}
	command := func(_ context.Context, name string, args []string, _ io.Reader) (string, error) {
		a := strings.Join(args, " ")
		switch {
		case strings.HasPrefix(a, "remote"):
			return "git@github.com:example/sample.git", nil
		case a == "branch --show-current":
			return r.Head, nil
		case strings.HasPrefix(a, "auth status"):
			return "", nil
		case strings.HasPrefix(a, "pr list"):
			return `[{"url":"https://github.com/example/sample/pull/12","headRefOid":"other","headRefName":"spec/test","baseRefName":"main","state":"OPEN"}]`, nil
		default:
			t.Fatalf("não deveria mutar: %s %s", name, a)
			return "", nil
		}
	}
	if _, err := Publish(context.Background(), r, command); err == nil {
		t.Fatal("esperava conflito de revisão")
	}
}
