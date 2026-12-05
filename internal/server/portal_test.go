package server

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A request as tailscaled's proxy makes it: from loopback, with the login of
// whoever is signed in on the device at the other end.
func overTailscale(login string) *http.Request {
	r := httptest.NewRequest("GET", "http://desktop.example.ts.net/api/state", nil)
	r.RemoteAddr = "127.0.0.1:54321"
	r.Header.Set("X-Forwarded-For", "100.64.0.23")
	if login != "" {
		r.Header.Set("Tailscale-User-Login", login)
	}
	return r
}

func viewer(s *Server) http.HandlerFunc {
	return s.localOnly(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("the viewer for " + WhoIs(r).Name))
	})
}

func TestThePortalAnswersOnlyTheLoginsOnItsList(t *testing.T) {
	on := true
	s := &Server{Portal: func() (bool, []string) { return on, []string{"me@github"} }}
	h := viewer(s)

	w := httptest.NewRecorder()
	h(w, overTailscale("me@github"))
	if w.Code != http.StatusOK || w.Body.String() != "the viewer for me@github" {
		t.Errorf("the owner's phone got %d %q", w.Code, w.Body.String())
	}

	// Another account on the same tailnet - the case that made the viewer
	// loopback-only in the first place.
	w = httptest.NewRecorder()
	h(w, overTailscale("someone-else@github"))
	if w.Code != http.StatusNotFound {
		t.Errorf("another tailnet account got %d, not a 404", w.Code)
	}

	// No login header at all: a device that reached the port some other way.
	w = httptest.NewRecorder()
	h(w, overTailscale(""))
	if w.Code != http.StatusNotFound {
		t.Errorf("an unidentified request got %d, not a 404", w.Code)
	}

	// Turning it off is immediate - the answer is read per request, not held.
	on = false
	w = httptest.NewRecorder()
	h(w, overTailscale("me@github"))
	if w.Code != http.StatusNotFound {
		t.Errorf("the portal stayed open after being turned off: %d", w.Code)
	}
}

// The portal is the tailnet, never the internet. A funnelled request carrying a
// login header is a forgery, because the funnel is where strangers are.
func TestThePortalIsNotThePublicDoor(t *testing.T) {
	s := &Server{Portal: func() (bool, []string) { return true, []string{"me@github"} }}
	r := overTailscale("me@github")
	r.Header.Set("Tailscale-Funnel-Request", "?1")
	w := httptest.NewRecorder()
	viewer(s)(w, r)
	if w.Code != http.StatusNotFound {
		t.Errorf("a public request with a login header got %d", w.Code)
	}
}

// The login header is only worth anything because the listener is on loopback:
// the local proxy is the one thing that can set it. A connection from somewhere
// else claiming a login is refused whatever it says.
func TestALoginHeaderFromOffTheMachineIsNothing(t *testing.T) {
	s := &Server{Portal: func() (bool, []string) { return true, []string{"me@github"} }}
	r := overTailscale("me@github")
	r.RemoteAddr = "100.64.0.23:40000"
	w := httptest.NewRecorder()
	viewer(s)(w, r)
	if w.Code != http.StatusNotFound {
		t.Errorf("a forged login from another machine got %d", w.Code)
	}
}

// On the road you are the owner: a key can be typed, the door can be worked.
func TestThePortalIsTheOwnerNotAGuest(t *testing.T) {
	s := &Server{Portal: func() (bool, []string) { return true, []string{"me@github"} }}
	reached := false
	h := s.localOnly(func(w http.ResponseWriter, r *http.Request) { reached = true })
	r := httptest.NewRequest("POST", "http://desktop.example.ts.net/api/do",
		io.NopCloser(readerOf(`{"action":"cap-secret","id":"mailer","arg":"sk-live-xxxx"}`)))
	r.RemoteAddr = "127.0.0.1:54321"
	r.Header.Set("X-Forwarded-For", "100.64.0.23")
	r.Header.Set("Tailscale-User-Login", "me@github")
	w := httptest.NewRecorder()
	h(w, r)
	if w.Code != http.StatusOK || !reached {
		t.Errorf("the owner could not save a key from the road: %d", w.Code)
	}
}

func readerOf(s string) io.Reader { return strings.NewReader(s) }

// Opening a folder in the file manager puts a window on this machine's screen.
// From a phone on the portal that is a window nobody sees on a desk nobody is
// at, so it is refused for anything but a request made here - even the owner's.
func TestTheFileManagerOnlyOpensForTheMachineItself(t *testing.T) {
	ran := false
	s := &Server{
		Portal: func() (bool, []string) { return true, []string{"me@github"} },
		Do:     func(action, id, arg string) string { ran = true; return "" },
	}
	h := s.localOnly(s.apiDo)
	r := httptest.NewRequest("POST", "http://desktop.example.ts.net/api/do",
		io.NopCloser(readerOf(`{"action":"folder-reveal","id":"biz:bb"}`)))
	r.RemoteAddr = "127.0.0.1:54321"
	r.Header.Set("X-Forwarded-For", "100.64.0.23")
	r.Header.Set("Tailscale-User-Login", "me@github")
	w := httptest.NewRecorder()
	h(w, r)
	if w.Code != http.StatusForbidden || ran {
		t.Errorf("the portal opened a file manager on the desk: %d ran=%v", w.Code, ran)
	}

	at := httptest.NewRequest("POST", "http://127.0.0.1:8787/api/do",
		io.NopCloser(readerOf(`{"action":"folder-reveal","id":"biz:bb"}`)))
	at.RemoteAddr = "127.0.0.1:54322"
	w = httptest.NewRecorder()
	h(w, at)
	if !ran {
		t.Errorf("the machine itself could not open a folder: %d", w.Code)
	}
}
