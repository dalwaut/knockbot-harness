package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// The viewer hides the Settings screen from a member, and it can only do that if
// the state says which it is talking to. A member's state and a fresh install's
// state are otherwise identical.
func TestStateSaysWhetherYouOwnThisInstall(t *testing.T) {
	book := bookWithBoth(t)
	s := &Server{People: book, State: func() State { return sample() }}

	you := func(token string) You {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, "/api/state", nil)
		r.RemoteAddr = "100.64.0.9:44444"
		if token != "" {
			r.Header.Set("Cookie", sessionCookie+"="+token)
		}
		w := httptest.NewRecorder()
		s.localOnly(s.apiState)(w, r)
		var got State
		if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
			t.Fatalf("%d %q: %v", w.Code, w.Body.String(), err)
		}
		return got.You
	}

	if got := you(tokenFor(t, book, "avery@x.test")); got.Admin || got.Email != "avery@x.test" {
		t.Errorf("a member was told %+v", got)
	}
	if got := you(tokenFor(t, book, "dale@x.test")); !got.Admin {
		t.Errorf("the owner was told %+v", got)
	}

	// The desk has no account and no name, and is the owner: a request made on the
	// machine KnockBot runs on skips the gate entirely. That is what this request
	// is - loopback, unproxied, to 127.0.0.1 - and it is the shape direct() reads.
	r := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8160/api/state", nil)
	r.RemoteAddr = "127.0.0.1:41000"
	w := httptest.NewRecorder()
	s.localOnly(s.apiState)(w, r)
	var desk State
	if err := json.Unmarshal(w.Body.Bytes(), &desk); err != nil {
		t.Fatal(err)
	}
	if !desk.You.Admin {
		t.Errorf("the desk was told it does not own this: %+v", desk.You)
	}
}

// The Settings screen is the owner's, so the actions behind it are too. The
// viewer not offering them is the first half; this is the half that holds when
// somebody sends one anyway.
func TestAMemberCannotChangeTheSettings(t *testing.T) {
	book := bookWithBoth(t)
	s := &Server{People: book, State: func() State { return sample() }}
	member := tokenFor(t, book, "avery@x.test")
	owner := tokenFor(t, book, "dale@x.test")
	// "control" carries the real verb in its id, and that is what the gate reads -
	// so each one is named here rather than trusting the word "control".
	for _, c := range [][2]string{
		{"setting", "max-steps"}, {"budget", "day"}, {"warn-at", ""},
		{"control", "door-open"}, {"control", "door-close"}, {"control", "shutdown"},
		{"control", "pause-all"}, {"control", "resume-all"}, {"control", "revoke-all"},
		{"control", "portal-on"}, {"control", "portal-off"}, {"control", "portal-who:me"},
	} {
		action, id := c[0], c[1]
		if w := doAsID(s, member, action, id); w.Code != http.StatusForbidden {
			t.Errorf("a member got %d for %s %q, want 403 — %q", w.Code, action, id,
				strings.TrimSpace(w.Body.String()))
		}
		if w := doAsID(s, owner, action, id); w.Code != http.StatusOK {
			t.Errorf("the owner got %d for %s %q", w.Code, action, id)
		}
	}
}
