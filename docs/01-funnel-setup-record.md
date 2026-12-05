# Record: Funnel front door, 2026-09-09

Machine: `desktop` · Tailscale 1.102.3 · tailnet `example.ts.net`

## What was done

```bash
python3 spike/funnel-check.py 8787     # request logger on 127.0.0.1:8787
tailscale funnel --bg 8787             # -> https://desktop.example.ts.net/
```

Funnel was **already enabled** on the tailnet — no admin-console step was needed,
the command succeeded first try. Config is persistent (`tailscale funnel status`
survives restarts); the logger is **not** a service and dies on reboot.

## Verified

| Check | Result |
|---|---|
| `curl http://127.0.0.1:8787/hello` | 200, logged |
| `curl https://desktop.example.ts.net/...` | 200, logged |
| Off-tailnet, public path | **Confirmed 2026-09-09 17:57** — Windows/Chrome with Tailscale off returned `{"knockbot": "funnel ok", "path": "/"}` |

## The trap that made the second check worthless

From a tailnet member, MagicDNS resolves `desktop.example.ts.net`
to **100.64.0.40** — the private address. The request goes over Tailscale, not
through the Funnel ingress, and returns 200 regardless of whether the public path
works.

The tell is in the request headers. A tailnet-routed request arrives with:

```
Tailscale-User-Login: me@github
Tailscale-User-Name: Boxwood
X-Forwarded-For: 100.64.0.40
```

A genuine public request carries **no** `Tailscale-User-*` headers.

A fetch attempted through Claude Code's WebFetch also arrived with those headers,
so it, too, proves nothing about public reachability.

**Resolved.** The public request logged instead:

```
Tailscale-Funnel-Request: ?1
X-Forwarded-For: <public WAN IP>
```

`Tailscale-Funnel-Request` is the reliable tell — present only on requests that
came through the Funnel ingress. Prefer it over "no `Tailscale-User-*` header",
which is an absence and easier to misread.

The check does **not** need different internet. Turning Tailscale off is enough:
without it, the `ts.net` name resolves to Tailscale's public ingress instead of
`100.x`, and the traffic leaves the network and comes back.

## Exposure

The endpoint is public and unauthenticated. It returns a fixed JSON blob and
appends to `spike/requests.log` — nothing sensitive, but anyone who finds it can
grow that log. Funnel hostnames appear in public certificate transparency logs,
so the address should be assumed discoverable.

## Closed again, same day

Dale ran `tailscale funnel --https=443 off` on 2026-09-09 once the public path
was proven. Nothing needs the door open until there is an MCP server to put
behind it. Re-open with `tailscale funnel --bg <port>`.
