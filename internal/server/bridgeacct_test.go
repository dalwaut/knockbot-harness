package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/people"
)

// Bridge hands the owner's role to whoever holds the PIN, so arriving through
// the launcher used to make anybody an owner here - people included. An account
// has to out-rank it, and Dale's own account must still be an owner or the fix
// is a lockout.
func TestAnAccountOutRanksBridge(t *testing.T) {
	book := bookWithBoth(t)
	// Avery's display name in Bridge is how the bridge knows him; the account
	// is keyed by email, so this is the lookup that has to work by name.
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		who := map[string]Person{
			"bridge_device=dale": {Name: "Dale", Role: "owner", Admin: true},
			"bridge_device=avery": {Name: "Avery", Role: "owner", Admin: true},
			"bridge_device=nick":   {Name: "Nick", Role: "owner", Admin: true},
		}[r.Header.Get("Cookie")]
		if who.Name == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(bridgeReply{Person: who, Tools: []bridgeTool{tile()}})
	}))
	t.Cleanup(ts.Close)

	s := &Server{
		People: book, State: func() State { return sample() },
		Bridge: &Bridge{API: ts.URL, URL: tile().URL, Client: ts.Client(),
			People: []string{"dale", "avery", "nick"}},
	}
	overBridge := func(cookie, action string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "http://127.0.0.1:8160/api/do",
			strings.NewReader(`{"action":"`+action+`","id":"x@x.test"}`))
		r.RemoteAddr = "127.0.0.1:54321"
		r.Header.Set("X-Forwarded-For", "100.64.0.23")
		r.Header.Set("Cookie", cookie)
		w := httptest.NewRecorder()
		s.localOnly(func(w http.ResponseWriter, r *http.Request) {
			who := WhoIs(r)
			_, _ = w.Write([]byte("ran as " + who.Name + "/" + who.Email))
		})(w, r)
		return w
	}

	for _, action := range peopleActions {
		if w := overBridge("bridge_device=avery", action); w.Code != http.StatusForbidden {
			t.Errorf("Avery through Bridge got %d for %s, want 403 — %q",
				w.Code, action, strings.TrimSpace(w.Body.String()))
		}
		if w := overBridge("bridge_device=dale", action); w.Code != http.StatusOK {
			t.Errorf("Dale through Bridge got %d for %s", w.Code, action)
		}
	}

	// He arrives as his account, so what he may see is the account's answer.
	w := overBridge("bridge_device=avery", "agent-new")
	if got := strings.TrimSpace(w.Body.String()); !strings.Contains(got, "avery@x.test") {
		t.Errorf("Avery arrived as %q, not as his account", got)
	}

	// Somebody Bridge names who has no account at all keeps the old meaning:
	// the bridge's list is a grant, and nothing here has replaced it.
	if w := overBridge("bridge_device=nick", "people-add"); w.Code != http.StatusOK {
		t.Errorf("a bridge person with no account got %d, want the old behaviour", w.Code)
	}
}

// Two accounts with one name is ambiguous, and a permission decided by insertion
// order is not a permission. Nobody resolves, so the door decides as before.
func TestAnAmbiguousNameResolvesToNobody(t *testing.T) {
	book := bookWithBoth(t)
	if err := book.Add(people.Person{Email: "other-avery@x.test", Name: "Avery"}); err != nil {
		t.Fatal(err)
	}
	s := &Server{People: book}
	if who, ok := s.asAccount("", "Avery"); ok {
		t.Errorf("two people called Avery resolved to %q", who.Email)
	}
	// An email is never ambiguous, so it still resolves.
	if who, ok := s.asAccount("avery@x.test", "Avery"); !ok || who.Email != "avery@x.test" {
		t.Errorf("an email did not resolve: %+v %v", who, ok)
	}
}
