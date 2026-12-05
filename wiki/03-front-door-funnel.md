# Setting up the front door (Tailscale Funnel)

The "front door" is a public HTTPS address that reaches a program on your own
machine — **without opening a port on your router**.

> **Status: proven, then closed.** Set up on `desktop` and confirmed
> from an off-tailnet browser on 2026-09-09 — then switched off the same day,
> because nothing needs it until the ChatGPT connector is built. The steps below
> re-open it in one command.

## Why Funnel

| | |
|---|---|
| No router changes | Nothing to forward, no DDNS |
| No certificates to manage | Tailscale issues and renews them |
| Your home IP stays out of public DNS | The address is a `ts.net` name |
| Free | On every Tailscale plan |

Funnel is the **starter** door. The permanent one is a Cloudflare Tunnel on our
own domain — see [What comes after](#what-comes-after).

## Steps

**1. Run something to expose.** Anything that answers HTTP. This repo ships a
request logger for exactly this:

```bash
python3 spike/funnel-check.py 8787        # listens on 127.0.0.1:8787
curl http://127.0.0.1:8787/hello          # {"knockbot": "funnel ok", ...}
```

**2. Open the door.**

```bash
tailscale funnel --bg 8787
```

Output tells you the address:

```
Available on the internet:
https://<machine>.<tailnet>.ts.net/
|-- proxy http://127.0.0.1:8787
```

**3. Check it's on.**

```bash
tailscale funnel status
```

**4. Close it when you're done.**

```bash
tailscale funnel --https=443 off      # just this port
tailscale serve reset                 # everything
```

## Proving it

> **The obvious check is not a check.**
> `curl https://<machine>.<tailnet>.ts.net/` **from a machine on your own
> tailnet** does not test the front door. MagicDNS resolves that name to the
> private `100.x` address, so the request goes over Tailscale and never touches
> the public path. It returns `200` either way.

**Look at the request headers — they say which door it came through:**

| Header in the log | Means |
|---|---|
| `Tailscale-Funnel-Request: ?1` | **Public internet.** This is the one that counts |
| `X-Forwarded-For:` a public IP | Public internet |
| `Tailscale-User-Login` / `Tailscale-User-Name` | Came over the **tailnet** — not a public test |
| `X-Forwarded-For: 100.x.x.x` | Tailnet |

**The cheap real test:** open the URL from any device with **Tailscale turned
off** — another computer is fine, it does not need to be on different internet.
Then check the log for `Tailscale-Funnel-Request`.

*Confirmed this way on 2026-09-09: a Windows browser with Tailscale off got
`{"knockbot": "funnel ok", "path": "/"}`, and the request logged
`Tailscale-Funnel-Request: ?1` with a public `X-Forwarded-For`.*

## The rules Funnel imposes

| Rule | Consequence |
|---|---|
| Ports **443, 8443 or 10000 only** | No arbitrary public port |
| HTTPS only | No plain HTTP |
| A port is `serve` **or** `funnel`, never both | The most recent command wins — running one silently replaces the other |
| Bandwidth is limited, amount undocumented | Fine for small JSON. Don't move files through it |
| Must be enabled in tailnet settings | If it isn't, the command says so and links you |
| Don't flip it on and off repeatedly | Re-issuing the certificate too often hits Let's Encrypt rate limits |

> **Your `ts.net` hostname is not a secret.** Funnel gets a real certificate, and
> every certificate is published in public transparency logs. Assume strangers
> can find the address — so **authenticate**, don't rely on nobody knowing it.

## What comes after

| Phase | Door | Why |
|---|---|---|
| **1 — now** | Tailscale Funnel, `https://<machine>.<tailnet>.ts.net` | Zero setup, proves the path |
| **2 — later** | Cloudflare Tunnel on `mcp.boxwood.example` | Our own name, survives changing machines or leaving Tailscale |

Moving between them is a config change, not a rewrite.

**Not chosen:** opening port 443 with DDNS and a reverse proxy. It works, but it
puts your home IP in public DNS, depends on your ISP, and hands you certificate
renewal for nothing you don't already get from a tunnel.

Next: [Connecting ChatGPT](04-connecting-chatgpt.md).
