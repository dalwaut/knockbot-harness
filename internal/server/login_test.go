package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dalwaut/knockbot-harness/internal/people"
)

// The whole way in, over HTTP, because every part of this has been right on its
// own before now and the question is whether a real request gets the right answer.
func signInServer(t *testing.T) (*Server, *people.Book) {
	t.Helper()
	book, err := people.Open(filepath.Join(t.TempDir(), "people.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := book.Add(people.Person{Email: "avery@x.test", Name: "Avery",
		Businesses: []string{"vela"}}); err != nil {
		t.Fatal(err)
	}
	if err := book.SetPassword("avery@x.test", "a long enough phrase"); err != nil {
		t.Fatal(err)
	}
	// No logFH: Log writes to stdout, which a test run swallows anyway.
	s := &Server{
		People: book,
		State:  func() State { return sample() },
	}
	return s, book
}

func post(s *Server, path string, form url.Values, cookie string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(form.Encode()))
	r.Header.Set("content-type", "application/x-www-form-urlencoded")
	// Not from this machine, and not public: a member on the tailnet or behind the
	// bridge. The point of the exercise is somebody who is not at the desk.
	r.RemoteAddr = "100.64.0.9:44444"
	if cookie != "" {
		r.Header.Set("Cookie", sessionCookie+"="+cookie)
	}
	w := httptest.NewRecorder()
	s.login(w, r)
	return w
}

func TestSignInThenSeeOnlyYourOwnBusiness(t *testing.T) {
	s, _ := signInServer(t)

	// The wrong password gets the form back, not a session.
	w := post(s, "/login", url.Values{"email": {"avery@x.test"},
		"password": {"not the phrase"}}, "")
	if c := w.Result().Cookies(); len(c) != 0 {
		t.Fatalf("a failed sign-in set a cookie: %+v", c)
	}
	if body := w.Body.String(); !strings.Contains(body, "do not go together") {
		t.Errorf("the page does not say what was wrong: %.120s", body)
	}

	// The right one does.
	w = post(s, "/login", url.Values{"email": {"avery@x.test"},
		"password": {"a long enough phrase"}}, "")
	if w.Code != http.StatusSeeOther {
		t.Fatalf("code = %d, want a redirect", w.Code)
	}
	var token string
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			token = c.Value
			if !c.HttpOnly {
				t.Error("the session cookie is readable by scripts")
			}
			if c.SameSite != http.SameSiteLaxMode {
				t.Error("the session cookie has no SameSite")
			}
		}
	}
	if token == "" {
		t.Fatal("no session cookie")
	}

	// And that session, asking for state, gets one business.
	r := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	r.RemoteAddr = "100.64.0.9:44444"
	r.Header.Set("Cookie", sessionCookie+"="+token)
	who, ok := s.signedIn(r)
	if !ok {
		t.Fatal("the cookie did not resolve to anybody")
	}
	if !who.SignedIn || who.Admin || who.Email != "avery@x.test" {
		t.Fatalf("who = %+v", who)
	}
	w2 := httptest.NewRecorder()
	s.apiState(w2, r.WithContext(withPerson(r.Context(), who)))
	var got State
	if err := json.Unmarshal(w2.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Businesses) != 1 || got.Businesses[0].Name != "vela" {
		t.Fatalf("a member was sent %d business(es): %+v", len(got.Businesses), got.Businesses)
	}
	if strings.Contains(w2.Body.String(), "Boxwood") {
		t.Error("the word Boxwood reached somebody who cannot see it — a name is " +
			"enough to leak a business")
	}
}

// The desk is not filtered: this machine is Dale's, and being at it is the
// oldest credential in the app. A member's session must not change that.
func TestTheDeskStillSeesEverything(t *testing.T) {
	s, _ := signInServer(t)
	r := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	w := httptest.NewRecorder()
	s.apiState(w, r) // no person in the context at all
	var got State
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Businesses) != 2 {
		t.Errorf("the desk was sent %d business(es), want both", len(got.Businesses))
	}
}

// Somebody signed in is somebody, even with nothing granted — and that has to be
// distinguishable from nobody, or a new account would see everything.
func TestAnAccountWithNoBusinessesSeesNone(t *testing.T) {
	s, book := signInServer(t)
	_ = book.Add(people.Person{Email: "new@x.test", Name: "New"})
	_ = book.SetPassword("new@x.test", "another long phrase")
	token, _, err := book.SignIn("new@x.test", "another long phrase")
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	r.Header.Set("Cookie", sessionCookie+"="+token)
	who, ok := s.signedIn(r)
	if !ok {
		t.Fatal("no person")
	}
	w := httptest.NewRecorder()
	s.apiState(w, r.WithContext(withPerson(r.Context(), who)))
	var got State
	_ = json.Unmarshal(w.Body.Bytes(), &got)
	if len(got.Businesses) != 0 {
		t.Errorf("a brand new account saw %d business(es)", len(got.Businesses))
	}
}

// Signing out has to end it server-side, not just drop the cookie: a copied
// cookie is the thing somebody signs out to defeat.
func TestSignOutEndsTheSessionServerSide(t *testing.T) {
	s, _ := signInServer(t)
	w := post(s, "/login", url.Values{"email": {"avery@x.test"},
		"password": {"a long enough phrase"}}, "")
	var token string
	for _, c := range w.Result().Cookies() {
		if c.Name == sessionCookie {
			token = c.Value
		}
	}
	r := httptest.NewRequest(http.MethodPost, "/logout", nil)
	r.Header.Set("Cookie", sessionCookie+"="+token)
	s.logout(httptest.NewRecorder(), r)

	after := httptest.NewRequest(http.MethodGet, "/api/state", nil)
	after.Header.Set("Cookie", sessionCookie+"="+token)
	if _, ok := s.signedIn(after); ok {
		t.Error("the token still worked after signing out")
	}
}

// With nobody in the book, sign-in is off and nothing about the app changes.
func TestNoPeopleMeansNoSignIn(t *testing.T) {
	s := &Server{State: func() State { return sample() }}
	r := httptest.NewRequest(http.MethodGet, "/login", nil)
	w := httptest.NewRecorder()
	s.login(w, r)
	if w.Code != http.StatusNotFound {
		t.Errorf("code = %d, want 404 when sign-in is not set up", w.Code)
	}
	if _, ok := s.signedIn(httptest.NewRequest(http.MethodGet, "/", nil)); ok {
		t.Error("somebody was signed in with no people book")
	}
}
