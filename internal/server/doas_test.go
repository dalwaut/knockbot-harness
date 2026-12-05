package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func doBy(t *testing.T, s *Server, by string, viaProxy bool) {
	t.Helper()
	body, _ := json.Marshal(map[string]string{"action": "answer", "id": "t0141", "arg": "Approve and send", "by": by})
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8787/api/do", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:54321"
	req.Host = "127.0.0.1:8787"
	req.Header.Set("content-type", "application/json")
	if viaProxy {
		req.Header.Set("X-Forwarded-For", "100.64.0.9")
	}
	s.Routes().ServeHTTP(httptest.NewRecorder(), req)
}

// The Vela Desk answers for Dale or Devon over loopback. KnockBot used to
// file every viewer answer as "Dale", so Devon's approvals read as his.
func TestALoopbackClientCanNameWhoAnswered(t *testing.T) {
	var got string
	s := &Server{
		Do:   func(action, id, arg string) string { got = "Dale (default)"; return "" },
		DoAs: func(action, id, arg, by string) string { got = by; return "" },
	}
	doBy(t, s, "Devon", false)
	if got != "Devon" {
		t.Fatalf("answer filed under %q, want Devon", got)
	}
	doBy(t, s, "", false)
	if got != "Dale (default)" {
		t.Fatalf("no name should fall back to the plain Do, got %q", got)
	}
	doBy(t, s, "<script>Den1se</script>", false)
	if got != "scriptDensescript" {
		t.Fatalf("a claimed name keeps only name characters, got %q", got)
	}
}

// Anyone not on loopback is named by who they signed in as, never by a field.
func TestAProxiedRequestCannotClaimAName(t *testing.T) {
	var got string
	s := &Server{
		Do:   func(action, id, arg string) string { got = "plain"; return "" },
		DoAs: func(action, id, arg, by string) string { got = by; return "" },
	}
	doBy(t, s, "Devon", true)
	if got == "Devon" {
		t.Fatal("a proxied request named itself")
	}
}
