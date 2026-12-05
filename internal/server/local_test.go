package server

import (
	"net/http/httptest"
	"testing"
)

// The viewer and its API are for the person at this machine. Not the public
// internet, and not the rest of the tailnet either: Tailscale forwards the same
// port to both, from 127.0.0.1, so only its headers give it away.
func TestOnlyDirectRequestsReachTheViewer(t *testing.T) {
	ok := httptest.NewRequest("GET", "http://127.0.0.1:8787/api/state", nil)
	ok.RemoteAddr = "127.0.0.1:54321"
	if !direct(ok) {
		t.Error("the app window talking to 127.0.0.1 was refused")
	}

	tailnet := httptest.NewRequest("GET", "http://127.0.0.1:8787/api/state", nil)
	tailnet.RemoteAddr = "127.0.0.1:54322"
	tailnet.Header.Set("X-Forwarded-For", "100.64.0.40")
	tailnet.Header.Set("Tailscale-User-Login", "someone@github")
	if direct(tailnet) {
		t.Error("a request forwarded from the tailnet was let in")
	}

	public := httptest.NewRequest("GET", "http://127.0.0.1:8787/api/state", nil)
	public.RemoteAddr = "127.0.0.1:54323"
	public.Header.Set("Tailscale-Funnel-Request", "?1")
	if direct(public) {
		t.Error("a request from the public internet was let in")
	}

	elsewhere := httptest.NewRequest("GET", "http://desktop.ts.net:8787/api/state", nil)
	elsewhere.RemoteAddr = "100.64.0.23:40000"
	if direct(elsewhere) {
		t.Error("a request from another machine's address was let in")
	}

	sneaky := httptest.NewRequest("GET", "http://desktop.ts.net/api/state", nil)
	sneaky.RemoteAddr = "127.0.0.1:54324"
	if direct(sneaky) {
		t.Error("a loopback connection asking for another host name was let in")
	}
}
