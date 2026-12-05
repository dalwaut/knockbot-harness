package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/people"
)

// Adding somebody, setting their password, granting a business, making an owner
// and removing them are the five that decide who this app belongs to. A member
// who could take any of them could grant themselves everything, so they are
// refused at the door - before any handler sees them, and whichever door it is.
var peopleActions = []string{
	"people-add", "people-password", "people-businesses", "people-admin", "people-remove",
}

// bookWithBoth is an owner and a member, both able to sign in.
func bookWithBoth(t *testing.T) *people.Book {
	t.Helper()
	book, err := people.Open(filepath.Join(t.TempDir(), "people.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []people.Person{
		{Email: "dale@x.test", Name: "Dale", Admin: true},
		{Email: "avery@x.test", Name: "Avery", Businesses: []string{"vela"}},
	} {
		if err := book.Add(p); err != nil {
			t.Fatal(err)
		}
		if err := book.SetPassword(p.Email, "a long enough phrase"); err != nil {
			t.Fatal(err)
		}
	}
	return book
}

func tokenFor(t *testing.T, book *people.Book, email string) string {
	t.Helper()
	token, _, err := book.SignIn(email, "a long enough phrase")
	if err != nil {
		t.Fatal(err)
	}
	return token
}

// doAs makes the request a browser makes: not from this machine, not public, and
// carrying a session cookie. It goes through the real door, so what it proves is
// what a member's browser would actually get.
func doAs(s *Server, token, action string) *httptest.ResponseRecorder {
	return doAsID(s, token, action, "someone@x.test")
}

// doAsID is the same, for an action whose id is the thing the gate reads:
// "control" carries its real verb there.
func doAsID(s *Server, token, action, id string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, "/api/do",
		strings.NewReader(`{"action":"`+action+`","id":"`+id+`","arg":"on"}`))
	r.Header.Set("content-type", "application/json")
	r.RemoteAddr = "100.64.0.9:44444"
	if token != "" {
		r.Header.Set("Cookie", sessionCookie+"="+token)
	}
	w := httptest.NewRecorder()
	s.localOnly(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ran as " + WhoIs(r).Email))
	})(w, r)
	return w
}

func TestOnlyAnOwnerMayManagePeople(t *testing.T) {
	book := bookWithBoth(t)
	s := &Server{People: book, State: func() State { return sample() }}

	member := tokenFor(t, book, "avery@x.test")
	for _, action := range peopleActions {
		w := doAs(s, member, action)
		if w.Code != http.StatusForbidden {
			t.Errorf("a member got %d for %s, want 403 — body %q",
				w.Code, action, strings.TrimSpace(w.Body.String()))
		}
	}

	owner := tokenFor(t, book, "dale@x.test")
	for _, action := range peopleActions {
		w := doAs(s, owner, action)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "dale@x.test") {
			t.Errorf("the owner got %d %q for %s", w.Code, w.Body.String(), action)
		}
	}
}

// The portal list was written when the desk was the only other way in, so
// everybody on it was let in as the owner. An account has to out-rank it: Avery
// on the tailnet is Avery, not an owner who can add people.
func TestAPortalLoginWithAMemberAccountIsStillAMember(t *testing.T) {
	book := bookWithBoth(t)
	s := &Server{
		People: book, State: func() State { return sample() },
		Portal: func() (bool, []string) {
			return true, []string{"avery@x.test", "dale@x.test", "someone@github"}
		},
	}

	portal := func(login, action string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(http.MethodPost, "/api/do",
			strings.NewReader(`{"action":"`+action+`","id":"x@x.test"}`))
		r.RemoteAddr = "127.0.0.1:54321"
		r.Header.Set("X-Forwarded-For", "100.64.0.23")
		r.Header.Set("Tailscale-User-Login", login)
		w := httptest.NewRecorder()
		s.localOnly(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("ran as " + WhoIs(r).Name))
		})(w, r)
		return w
	}

	for _, action := range peopleActions {
		if w := portal("avery@x.test", action); w.Code != http.StatusForbidden {
			t.Errorf("Avery over the portal got %d for %s, want 403", w.Code, action)
		}
	}
	// Dale is on the same list and must be unaffected, or the fix is a lockout.
	for _, action := range peopleActions {
		if w := portal("dale@x.test", action); w.Code != http.StatusOK {
			t.Errorf("Dale over the portal got %d for %s", w.Code, action)
		}
	}
	// A login with no account at all keeps the old meaning: the list is written at
	// the desk, one login at a time, and that is still a grant.
	if w := portal("someone@github", "people-add"); w.Code != http.StatusOK {
		t.Errorf("a portal login with no account got %d, want the old behaviour", w.Code)
	}
	// And a member over the portal sees only their own business, not everything.
	who, ok := s.throughPortal(func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/api/state", nil)
		r.RemoteAddr = "127.0.0.1:54321"
		r.Header.Set("Tailscale-User-Login", "avery@x.test")
		return r
	}())
	if !ok {
		t.Fatal("Avery was not let in over the portal at all")
	}
	if who.Admin || !who.SignedIn || who.Email != "avery@x.test" {
		t.Errorf("over the portal Avery arrived as %+v", who)
	}
	if who.Sees("boxwood") {
		t.Error("a member over the portal saw a business that is not theirs")
	}
}
