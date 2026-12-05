package tunnel

import (
	"strings"
	"testing"
)

// What `tailscale serve status` looks like on homeserver: many services, one
// tailnet name, a different port each.
const serverStatus = `# Funnel on:
#     - https://homeserver.example.ts.net:10000

https://homeserver.example.ts.net (tailnet only)
|-- / proxy http://127.0.0.1:8787

https://homeserver.example.ts.net:8456 (tailnet only)
|-- / proxy http://127.0.0.1:8136

https://homeserver.example.ts.net:10000 (Funnel on)
|-- /mcp proxy http://127.0.0.1:8160
`

func TestHandlersAreReadPerFrontPort(t *testing.T) {
	hs := Handlers(serverStatus)
	if len(hs) != 3 {
		t.Fatalf("read %d handlers, want 3: %+v", len(hs), hs)
	}
	if h := On(hs, 443); h == nil || h.Target != 8787 || h.Funnel {
		t.Errorf(":443 read as %+v", h)
	}
	if h := On(hs, 8456); h == nil || h.Target != 8136 {
		t.Errorf(":8456 read as %+v", h)
	}
	if h := On(hs, 10000); h == nil || h.Target != 8160 || !h.Funnel {
		t.Errorf(":10000 read as %+v", h)
	}
	if On(hs, 8443) != nil {
		t.Error("a port with no handler was read as having one")
	}
}

// The failure this guard exists for: on homeserver, :443 is mcp-front's front
// door. `tailscale funnel 8160` would take it silently - cutting mcp-front off
// the tailnet and publishing KnockBot in its place.
func TestTakingSomebodyElsesFrontDoorIsRefused(t *testing.T) {
	hs := Handlers(serverStatus)
	err := MayTake(hs, 443, 8160)
	if err == nil {
		t.Fatal("KnockBot was allowed to take mcp-front's front door")
	}
	if !strings.Contains(err.Error(), "8787") || !strings.Contains(err.Error(), "KNOCKBOT_FUNNEL_PORT") {
		t.Errorf("the refusal does not say what is there or what to do: %v", err)
	}
	// Its own handler, and a free port, are both fine.
	if err := MayTake(hs, 10000, 8160); err != nil {
		t.Errorf("KnockBot was refused its own handler: %v", err)
	}
	if err := MayTake(hs, 8463, 8160); err != nil {
		t.Errorf("a free port was refused: %v", err)
	}
}

// A desktop: one handler, ours, on 443.
func TestADesktopWithOneHandlerIsUnaffected(t *testing.T) {
	desktop := `# Funnel on:
#     - https://desktop.example.ts.net

https://desktop.example.ts.net (Funnel on)
|-- / proxy http://127.0.0.1:8787
`
	hs := Handlers(desktop)
	if h := On(hs, 443); h == nil || h.Target != 8787 || !h.Funnel {
		t.Fatalf("read as %+v", h)
	}
	if err := MayTake(hs, 443, 8787); err != nil {
		t.Errorf("the desktop was refused its own door: %v", err)
	}
}

// Nothing configured at all reads as nothing, not as a handler on 443.
func TestNoServeConfigIsNoHandlers(t *testing.T) {
	if hs := Handlers("No serve config\n"); len(hs) != 0 {
		t.Errorf("read %+v", hs)
	}
	if err := MayTake(nil, 443, 8787); err != nil {
		t.Errorf("an empty machine refused: %v", err)
	}
}
