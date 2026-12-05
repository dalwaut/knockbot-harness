package server

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

// /api/do has to hand a question to Query and everything else to Do, and which
// is which used to be a hardcoded list here - separate from the handlers, and
// kept in step by remembering. It was not kept in step. `job-steps` was
// registered, correct, and reachable by nothing: the app asked for it and got
// "unknown action" from a handler that existed and worked.
//
// So the list comes from whoever registered the handlers, and this is the proof
// that an action they registered actually reaches them.
func TestARegisteredQuestionReachesItsHandler(t *testing.T) {
	var asked string
	s := &Server{
		Questions: map[string]bool{"job-steps": true},
		Query: func(action, id, arg string) (string, string) {
			asked = action + " " + id
			return `{"steps":"read the findings"}`, ""
		},
		Do: func(action, id, arg string) string { return "Do should never have seen this" },
	}
	rec := do(t, s, "job-steps", "t0060")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d, body %q", rec.Code, rec.Body.String())
	}
	if asked != "job-steps t0060" {
		t.Errorf("the handler was not reached: asked = %q", asked)
	}
	if got := rec.Body.String(); got != `{"steps":"read the findings"}` {
		t.Errorf("body = %q", got)
	}
}

// And an action nobody registered as a question still goes to Do, or every
// button in the app stops working.
func TestAnActionThatIsNotAQuestionStillGoesToDo(t *testing.T) {
	var did string
	s := &Server{
		Questions: map[string]bool{"job-steps": true},
		Query:     func(action, id, arg string) (string, string) { return "", "Query should not see this" },
		Do:        func(action, id, arg string) string { did = action; return "" },
	}
	if rec := do(t, s, "answer", "t0060"); rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, body %q", rec.Code, rec.Body.String())
	}
	if did != "answer" {
		t.Errorf("Do was not reached: did = %q", did)
	}
}

func do(t *testing.T, s *Server, action, id string) *httptest.ResponseRecorder {
	t.Helper()
	body, err := json.Marshal(map[string]string{"action": action, "id": id, "arg": ""})
	if err != nil {
		t.Fatal(err)
	}
	// The viewer's API is for the person at this machine, so the request has to
	// look like one made there: loopback, and addressed to it by name.
	req := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8787/api/do", bytes.NewReader(body))
	req.RemoteAddr = "127.0.0.1:54321"
	req.Host = "127.0.0.1:8787"
	req.Header.Set("content-type", "application/json")
	rec := httptest.NewRecorder()
	s.Routes().ServeHTTP(rec, req)
	return rec
}
