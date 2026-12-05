#!/usr/bin/env python3
"""Walk the whole OAuth + MCP flow against a running spike, the way ChatGPT would.

    python3 selftest.py                       # against http://127.0.0.1:8787
    python3 selftest.py https://host.ts.net   # against the Funnel URL

Every step prints PASS or FAIL. A FAIL here means the server is wrong, so fix it
before blaming any client.
"""
import base64, hashlib, json, secrets, sys, urllib.parse, urllib.request, urllib.error

BASE = (sys.argv[1] if len(sys.argv) > 1 else "http://127.0.0.1:8787").rstrip("/")
fails = 0


def check(label, cond, detail=""):
    global fails
    print(f"{'PASS' if cond else 'FAIL'}  {label}{'  ' + detail if detail else ''}")
    if not cond:
        fails += 1


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *a, **k):
        return None


def http(method, url, data=None, headers=None, redirect=True):
    body = None
    headers = dict(headers or {})
    if isinstance(data, dict) and headers.get("form"):
        headers.pop("form")
        body = urllib.parse.urlencode(data).encode()
        headers.setdefault("content-type", "application/x-www-form-urlencoded")
    elif data is not None:
        body = json.dumps(data).encode()
        headers.setdefault("content-type", "application/json")
    req = urllib.request.Request(url, data=body, headers=headers, method=method)
    opener = urllib.request.build_opener() if redirect else urllib.request.build_opener(NoRedirect)
    try:
        with opener.open(req, timeout=20) as r:
            return r.status, {k.lower(): v for k, v in r.headers.items()}, r.read()
    except urllib.error.HTTPError as e:
        return e.code, {k.lower(): v for k, v in e.headers.items()}, e.read()


def form(url, data, redirect=True):
    return http("POST", url, data, {"form": "1"}, redirect)


def rpc(method, params=None, token=None, mid=1):
    headers = {"accept": "application/json, text/event-stream"}
    if token:
        headers["authorization"] = f"Bearer {token}"
    msg = {"jsonrpc": "2.0", "id": mid, "method": method}
    if params is not None:
        msg["params"] = params
    status, hdrs, body = http("POST", f"{BASE}/mcp", msg, headers)
    text = body.decode("utf-8", "replace")
    if text.startswith("event:"):
        text = text.split("data: ", 1)[1].strip()
    return status, hdrs, (json.loads(text) if text.strip() else {})


print(f"--- KnockBot spike selftest against {BASE} ---\n")

status, hdrs, _ = http("POST", f"{BASE}/mcp", {"jsonrpc": "2.0", "id": 1, "method": "ping"})
auth_on = status == 401
check("unauthenticated /mcp refused", auth_on or status == 200,
      "(server is in --no-auth mode)" if not auth_on else "")
if auth_on:
    check("401 names the resource metadata",
          "resource_metadata" in hdrs.get("www-authenticate", ""),
          hdrs.get("www-authenticate", ""))

status, _, body = http("GET", f"{BASE}/.well-known/oauth-protected-resource")
prm = json.loads(body)
check("protected-resource metadata", status == 200 and bool(prm.get("authorization_servers")))

status, _, body = http("GET", f"{BASE}/.well-known/oauth-authorization-server")
asm = json.loads(body)
check("authorization-server metadata", status == 200)
check("offline_access offered (refresh tokens)",
      "offline_access" in asm.get("scopes_supported", []), str(asm.get("scopes_supported")))
check("S256 PKCE offered", "S256" in asm.get("code_challenge_methods_supported", []))
check("public clients allowed (token_endpoint_auth_method none)",
      "none" in asm.get("token_endpoint_auth_methods_supported", []))

token = None
if auth_on:
    redirect_uri = "https://chatgpt.com/connector_platform_oauth_redirect"
    status, _, body = http("POST", f"{BASE}/register", {
        "client_name": "selftest (pretending to be ChatGPT)",
        "redirect_uris": [redirect_uri],
        "grant_types": ["authorization_code", "refresh_token"],
        "token_endpoint_auth_method": "none",
    })
    client = json.loads(body)
    check("dynamic client registration", status in (200, 201) and bool(client.get("client_id")))

    verifier = secrets.token_urlsafe(48)
    challenge = base64.urlsafe_b64encode(
        hashlib.sha256(verifier.encode()).digest()).rstrip(b"=").decode()
    params = {
        "response_type": "code", "client_id": client["client_id"],
        "redirect_uri": redirect_uri, "code_challenge": challenge,
        "code_challenge_method": "S256", "state": "xyz",
        "scope": "knockbot offline_access",
    }
    status, _, _ = http("GET", f"{BASE}/authorize?" + urllib.parse.urlencode(params))
    check("authorize page renders", status == 200)

    import os as _os
    passphrase = _os.environ.get("KNOCKBOT_APPROVE_SECRET")
    if passphrase:
        status, _, _ = form(f"{BASE}/authorize",
                            dict(params, approve="yes", passphrase="definitely-wrong"),
                            redirect=False)
        check("approval refused without the passphrase", status == 403, f"HTTP {status}")
        params_ok = dict(params, passphrase=passphrase)
    else:
        print("note  no KNOCKBOT_APPROVE_SECRET set - the Allow page grants anyone "
              "who reaches it. Fine on loopback, not behind a tunnel.")
        params_ok = dict(params)

    status, hdrs, _ = form(f"{BASE}/authorize", dict(params_ok, approve="yes"), redirect=False)
    loc = hdrs.get("location", "")
    code = dict(urllib.parse.parse_qsl(urllib.parse.urlparse(loc).query)).get("code")
    check("approval redirects with a code", status == 302 and bool(code))
    check("state is echoed back", "state=xyz" in loc)

    status, _, body = form(f"{BASE}/token", {
        "grant_type": "authorization_code", "code": code,
        "redirect_uri": redirect_uri, "client_id": client["client_id"],
        "code_verifier": verifier,
    })
    tok = json.loads(body)
    token = tok.get("access_token")
    check("token exchange", status == 200 and bool(token))
    check("refresh token issued", bool(tok.get("refresh_token")),
          "without one, access dies silently later")

    status, hdrs, _ = form(f"{BASE}/authorize", dict(params_ok, approve="yes"), redirect=False)
    bad_code = dict(urllib.parse.parse_qsl(
        urllib.parse.urlparse(hdrs.get("location", "")).query)).get("code")
    status, _, _ = form(f"{BASE}/token", {
        "grant_type": "authorization_code", "code": bad_code,
        "redirect_uri": redirect_uri, "client_id": client["client_id"],
        "code_verifier": "wrong-verifier",
    })
    check("bad PKCE verifier rejected", status == 400, f"HTTP {status}")

    status, _, body = form(f"{BASE}/token", {
        "grant_type": "refresh_token", "refresh_token": tok["refresh_token"],
        "client_id": client["client_id"],
    })
    check("refresh grant works", status == 200 and "access_token" in json.loads(body))

status, hdrs, res = rpc("initialize", {
    "protocolVersion": "2026-07-28", "capabilities": {},
    "clientInfo": {"name": "selftest", "version": "1"},
}, token, 1)
check("initialize", status == 200 and "result" in res,
      res.get("result", {}).get("protocolVersion", ""))
check("session id returned", bool(hdrs.get("mcp-session-id")))

# The one that cost us a connection attempt on 2026-09-09: ChatGPT asks for
# 2025-11-25. Answering a version the client did not ask for makes it hang up
# without an error, which is indistinguishable from a plan restriction.
for asked in ("2025-11-25", "2025-06-18", "2025-03-26"):
    _, _, r = rpc("initialize", {
        "protocolVersion": asked, "capabilities": {},
        "clientInfo": {"name": "selftest", "version": "1"},
    }, token, 1)
    got = r.get("result", {}).get("protocolVersion")
    check(f"initialize echoes the client's version {asked}", got == asked, str(got))

hdrs_n = {"authorization": f"Bearer {token}"} if token else {}
status, _, _ = http("POST", f"{BASE}/mcp",
                    {"jsonrpc": "2.0", "method": "notifications/initialized"}, hdrs_n)
check("notifications/initialized accepted", status == 202, f"HTTP {status}")

status, _, res = rpc("tools/list", None, token, 2)
tools = res.get("result", {}).get("tools", [])
names = [t["name"] for t in tools]

# This used to be `names == ["list_agents", "assign_task"]` — the exact list, as
# it stood the day it was written. Every tool added since broke it, so verify.sh
# ended in a red line for weeks and stopped being read, which is worse than not
# checking at all: the next real failure had somewhere to hide.
#
# What it was worth asserting is not the inventory but the invariants. The two
# tools the checks below use are present; nothing is served twice; and every tool
# says whether it reads or writes, because a client that cannot tell them apart
# will treat a write as safe.
check("tools/list has the tools these checks use",
      {"list_agents", "assign_task"} <= set(names), str(names))
check("no tool is served twice", len(names) == len(set(names)), str(names))

ann = {t["name"]: t.get("annotations", {}) for t in tools}
unhinted = [n for n in names if not isinstance(ann.get(n, {}).get("readOnlyHint"), bool)]
check("every tool says whether it reads or writes", not unhinted,
      "no readOnlyHint on: " + ", ".join(unhinted) if unhinted else "")
print(f"      {len(names)} tool(s): {', '.join(names)}")

check("read tool marked readOnlyHint true", ann.get("list_agents", {}).get("readOnlyHint") is True)
check("write tool marked readOnlyHint false", ann.get("assign_task", {}).get("readOnlyHint") is False)

status, _, res = rpc("tools/call", {"name": "list_agents", "arguments": {}}, token, 3)
check("read tool call", "result" in res and not res["result"].get("isError"))

status, _, res = rpc("tools/call", {"name": "assign_task", "arguments": {
    "agent": "inbox", "project": "selftest",
    "title": "Selftest write", "details": "Written by selftest.py",
}}, token, 4)
ok = "result" in res and not res["result"].get("isError")
check("WRITE tool call", ok,
      res["result"]["content"][0]["text"].splitlines()[0] if ok else str(res)[:200])

status, _, res = rpc("tools/call", {"name": "assign_task", "arguments": {
    "agent": "does-not-exist", "project": "x", "title": "y"}}, token, 5)
check("unknown agent returns a tool error, not a crash",
      res.get("result", {}).get("isError") is True)

print(f"\n{'ALL PASS' if not fails else str(fails) + ' FAILURE(S)'}")
sys.exit(1 if fails else 0)
