package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A stand-in Bridge: it knows one cookie per person and lists the tools each
// of them has been given.
func fakeBridge(t *testing.T, people map[string]bridgeReply) (*httptest.Server, *Bridge) {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply, ok := people[r.Header.Get("Cookie")]
		if !ok {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(reply)
	}))
	t.Cleanup(ts.Close)
	return ts, &Bridge{API: ts.URL, URL: "https://homeserver.example.ts.net:8462",
		People: []string{"dale", "devon"}, Client: ts.Client()}
}

func tile() bridgeTool {
	return bridgeTool{ID: "knockbot", Name: "KnockBot", URL: "https://homeserver.example.ts.net:8462"}
}

func forwarded(cookie string) *http.Request {
	r := httptest.NewRequest("GET", "http://127.0.0.1:8160/api/state", nil)
	r.RemoteAddr = "127.0.0.1:54321"
	r.Header.Set("X-Forwarded-For", "100.64.0.23")
	if cookie != "" {
		r.Header.Set("Cookie", cookie)
	}
	return r
}

func TestTheBridgeLetsInOnlyThePeopleItNames(t *testing.T) {
	_, b := fakeBridge(t, map[string]bridgeReply{
		"bridge_device=dale": {Person: Person{Name: "Dale", Role: "owner", Admin: true}, Tools: []bridgeTool{tile()}},
		"bridge_device=devon": {Person: Person{Name: "Devon", Role: "member"}, Tools: []bridgeTool{tile()}},
		"bridge_device=john":   {Person: Person{Name: "John", Role: "member"}, Tools: []bridgeTool{tile()}},
		"bridge_device=cheyenne": {Person: Person{Name: "Cheyenne", Role: "member"},
			Tools: []bridgeTool{{ID: "vela", Name: "Vela Writer", URL: "https://homeserver.example.ts.net:8456"}}},
	})

	for _, ok := range []string{"bridge_device=dale", "bridge_device=devon"} {
		if who, why := b.Who(forwarded(ok)); why != "" {
			t.Errorf("%s was refused: %s", ok, why)
		} else if who.Name == "" {
			t.Errorf("%s was let in as nobody", ok)
		}
	}

	// On the tailnet but not on our list.
	if _, why := b.Who(forwarded("bridge_device=john")); why == "" {
		t.Error("somebody not on the list was let in")
	}
	// On our list of nothing: granted other apps, never this one.
	if _, why := b.Who(forwarded("bridge_device=cheyenne")); why == "" {
		t.Error("somebody who was never given this app was let in")
	}
	// No cookie at all, and a cookie Bridge does not know.
	if _, why := b.Who(forwarded("")); why == "" {
		t.Error("a request with no sign-in was let in")
	}
	if _, why := b.Who(forwarded("bridge_device=forged")); why == "" {
		t.Error("a cookie Bridge does not know was let in")
	}
}

// The gate has to fail closed: a gateway that cannot answer has not said yes.
func TestTheBridgeBeingDownIsARefusal(t *testing.T) {
	ts, b := fakeBridge(t, map[string]bridgeReply{
		"c": {Person: Person{Name: "Dale", Admin: true}, Tools: []bridgeTool{tile()}},
	})
	if _, why := b.Who(forwarded("c")); why != "" {
		t.Fatalf("set-up failed: %s", why)
	}
	ts.Close()
	b.seen = nil // the answer above was remembered; ask again for real
	if _, why := b.Who(forwarded("c")); why == "" {
		t.Error("the viewer opened while Bridge was down")
	}
}

// The whole point of the second door is that it is the only other one. A public
// request carrying a perfectly good cookie is still nothing.
func TestThePublicDoorStaysShutEvenWithACookie(t *testing.T) {
	_, b := fakeBridge(t, map[string]bridgeReply{
		"c": {Person: Person{Name: "Dale", Admin: true}, Tools: []bridgeTool{tile()}},
	})
	s := &Server{Bridge: b}
	h := s.localOnly(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("the viewer")) })

	r := forwarded("c")
	r.Header.Set("Tailscale-Funnel-Request", "?1")
	w := httptest.NewRecorder()
	h(w, r)
	if w.Code != http.StatusNotFound {
		t.Errorf("the public internet got %d, not a 404", w.Code)
	}

	w = httptest.NewRecorder()
	h(w, forwarded("c"))
	if w.Code != http.StatusOK || w.Body.String() != "the viewer" {
		t.Errorf("Dale through Bridge got %d %q", w.Code, w.Body.String())
	}
}

// With no bridge configured - the desktop - nothing forwarded gets in at all.
func TestTheDesktopIsUnchanged(t *testing.T) {
	s := &Server{}
	h := s.localOnly(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("the viewer")) })

	w := httptest.NewRecorder()
	h(w, forwarded("bridge_device=dale"))
	if w.Code != http.StatusNotFound {
		t.Errorf("a forwarded request reached the desktop viewer: %d", w.Code)
	}

	at := httptest.NewRequest("GET", "http://127.0.0.1:8787/api/state", nil)
	at.RemoteAddr = "127.0.0.1:54321"
	w = httptest.NewRecorder()
	h(w, at)
	if w.Code != http.StatusOK {
		t.Errorf("the app window was refused: %d", w.Code)
	}
}

// Keys are typed at the desk, by the owner. A member with the viewer open must
// not be able to save one, or stop the service, however they ask.
func TestAMemberCannotTypeAKeyOrWorkTheControls(t *testing.T) {
	_, b := fakeBridge(t, map[string]bridgeReply{
		"owner":  {Person: Person{Name: "Dale", Role: "owner", Admin: true}, Tools: []bridgeTool{tile()}},
		"member": {Person: Person{Name: "Devon", Role: "member"}, Tools: []bridgeTool{tile()}},
	})
	s := &Server{Bridge: b}
	reached := ""
	h := s.localOnly(func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Action string }
		_ = json.NewDecoder(r.Body).Decode(&req)
		reached = req.Action
		w.Write([]byte("done"))
	})

	do := func(cookie, body string) *httptest.ResponseRecorder {
		reached = ""
		r := httptest.NewRequest("POST", "http://127.0.0.1:8160/api/do", strings.NewReader(body))
		r.RemoteAddr = "127.0.0.1:54321"
		r.Header.Set("X-Forwarded-For", "100.64.0.23")
		r.Header.Set("Cookie", cookie)
		w := httptest.NewRecorder()
		h(w, r)
		return w
	}

	for _, body := range []string{
		`{"action":"cap-secret","id":"mailer","arg":"sk-live-xxxx"}`,
		`{"action":"business-telegram","id":"Boxwood","arg":"12345:token"}`,
		`{"action":"control","id":"shutdown"}`,
		`{"action":"control","id":"portal-on"}`,
	} {
		if w := do("member", body); w.Code != http.StatusForbidden {
			t.Errorf("a member got %d for %s", w.Code, body)
		}
		if reached != "" {
			t.Errorf("a member's %q reached the handler", reached)
		}
	}

	// Ordinary work is still theirs to do, and the body arrives intact after
	// being read once to see what it was.
	if w := do("member", `{"action":"say","id":"poster","arg":"how's it going?"}`); w.Code != http.StatusOK {
		t.Errorf("a member could not talk to an agent: %d", w.Code)
	} else if reached != "say" {
		t.Errorf("the body did not survive the check: %q", reached)
	}

	if w := do("owner", `{"action":"cap-secret","id":"mailer","arg":"sk-live-xxxx"}`); w.Code != http.StatusOK {
		t.Errorf("the owner could not save a key: %d", w.Code)
	}
}

// The fake above speaks KnockBot's own structs, so it can never catch a
// difference between what Bridge actually sends and what we expect. This
// one serves the real bytes, copied from `curl http://127.0.0.1:8447/api/tools`
// on homeserver: `id` is the sqlite row number, a JSON *number*, and there are
// fields we do not model. Decoding that into a string `id` failed, and every
// signed-in person was refused with "answered in a way that could not be read"
// while an unauthenticated probe passed, because Guest's `tools` is empty.
func TestTheBridgesRealAnswerIsUnderstood(t *testing.T) {
	const body = `{"admin":true,"user":"Dale","role":"owner","tools":[` +
		`{"id":1,"name":"Farmhand","url":"https://homeserver.example.ts.net:8446","icon":null,"glyph":"sprout","shared":true},` +
		`{"id":12,"name":"KnockBot","url":"https://homeserver.example.ts.net:8462","icon":null,"glyph":"aperture","shared":false}]}`

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	b := &Bridge{API: ts.URL, URL: "https://homeserver.example.ts.net:8462",
		People: []string{"dale", "devon"}, Client: ts.Client()}

	who, why := b.Who(forwarded("bridge_device=dale"))
	if why != "" {
		t.Fatalf("Bridge's own answer was refused: %s", why)
	}
	if who.Name != "Dale" || !who.Admin {
		t.Fatalf("read the wrong person: %+v", who)
	}
}
