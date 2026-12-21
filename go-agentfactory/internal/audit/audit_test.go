package audit

import (
	"strings"
	"testing"
)

func TestRedact(t *testing.T) {
	in := "token=abc123 api_key: xyz sk-1234567890abcdefghij CPF 123.456.789-09 fim"
	out := Redact(in)
	for _, leak := range []string{"abc123", "xyz", "sk-1234", "123.456"} {
		if strings.Contains(out, leak) {
			t.Fatalf("vazou %q em %q", leak, out)
		}
	}
}
