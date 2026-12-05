package tunnel

import (
	"os"
	"strings"
	"testing"
)

// The real thing: homeserver's own `tailscale serve status`, captured
// 2026-09-16. Forty-odd services behind one tailnet name, and :443 belongs to
// mcp-front - the handler `tailscale funnel 8160` would have replaced.
func TestTheRealServerConfigIsReadCorrectly(t *testing.T) {
	b, err := os.ReadFile("real_server_status.txt")
	if err != nil {
		t.Skip("no capture of the server's serve config here")
	}
	hs := Handlers(string(b))
	if len(hs) < 10 {
		t.Fatalf("read only %d handlers from the real config", len(hs))
	}
	if h := On(hs, 443); h == nil || h.Target != 8787 {
		t.Fatalf(":443 read as %+v, want mcp-front on 8787", h)
	}
	if err := MayTake(hs, 443, 8160); err == nil {
		t.Error("KnockBot would have taken mcp-front's front door on the real server")
	} else if !strings.Contains(err.Error(), "8787") {
		t.Errorf("the refusal does not name what is there: %v", err)
	}
	// The two ports reserved for KnockBot are genuinely free there.
	for _, port := range []int{8462, 10000} {
		if err := MayTake(hs, port, 8160); err != nil {
			t.Errorf(":%d is not free after all: %v", port, err)
		}
	}
}
