#!/usr/bin/env python3
"""KnockBot spike — a minimal MCP server ChatGPT can use to assign tasks to bots.

It answers one question: on a ChatGPT Plus account, will a self-hosted custom
connector actually call a WRITE tool?

Two tools, deliberately:

    list_agents   (read)   - which bots exist and what they do
    assign_task   (write)  - put a task on one bot's list

Everything is stdlib. Everything is logged. The failure being hunted is silent:
sign-in succeeds, initialize succeeds, and tools/list simply never arrives.

    python3 knockbot_spike.py                 # OAuth on, port 8787
    python3 knockbot_spike.py --port 9000
    python3 knockbot_spike.py --no-auth       # LOCAL TESTING ONLY

Not production. No queue schema here is final.
"""

import argparse
import base64
import datetime
import hashlib
import json
import os
import secrets
import sys
import threading
import urllib.parse
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

import registry
import workspace
from paths import DATA, LOG_PATH, STATE_PATH, OAUTH_PATH  # noqa: F401


# Answer with the version the client asked for whenever we know it. We implement
# a version-agnostic subset (initialize, tools/list, tools/call), so echoing the
# client's version is honest and echoing a *different* one is fatal: the spec
# says a client that does not support the server's answer disconnects, which
# looks exactly like a silent failure. ChatGPT asked for 2025-11-25 on
# 2026-09-09 and we answered 2026-07-28; it went quiet straight after.
PROTOCOL_VERSIONS = ["2026-07-28", "2025-11-25", "2025-06-18", "2025-03-26"]
DEFAULT_PROTOCOL = "2026-07-28"
SERVER_NAME = "KnockBot Spike"
SERVER_VERSION = "0.1.0"
TOKEN_TTL = 3600
SCOPES = ["knockbot", "offline_access"]

_lock = threading.Lock()

# --------------------------------------------------------------------------
# logging - the deliverable
# --------------------------------------------------------------------------


def log(line, indent=False):
    stamp = datetime.datetime.now().isoformat(timespec="seconds")
    text = f"{stamp}  {'    ' if indent else ''}{line}"
    print(text, flush=True)
    with open(LOG_PATH, "a") as fh:
        fh.write(text + "\n")


# --------------------------------------------------------------------------
# state
# --------------------------------------------------------------------------

SEED_STATE = {
    "agents": [
        {
            "id": "ledger",
            "name": "Ledger",
            "job": "Bookkeeping and invoice chasing",
            "operates": "Reconcile against the bank export. Flag anything unmatched. Never send an email without approval.",
            "project": "Boxwood",
            "grants": ["bank-export", "reconcile-invoices", "draft-email", "gmail"],
        },
        {
            "id": "inbox",
            "name": "Inbox",
            "job": "Email triage and drafting",
            "operates": "Sort incoming mail, draft replies, hold every draft for approval. Never send.",
            "project": "Boxwood",
            "grants": ["gmail", "draft-email", "telegram"],
        },
        {
            "id": "analytics",
            "name": "Analytics",
            "job": "Traffic and performance reporting",
            "operates": "Read-only. Summarise weekly numbers with links to the source. Separate facts from guesses.",
            "project": "vela",
            "grants": ["ga4", "weekly-traffic-summary", "publish-post"],
        },
    ],
    "tasks": [],
}


def load(path, default):
    try:
        with open(path) as fh:
            return json.load(fh)
    except (OSError, ValueError):
        return json.loads(json.dumps(default))


def save(path, obj):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    tmp = path + ".tmp"
    with open(tmp, "w") as fh:
        json.dump(obj, fh, indent=2)
    os.replace(tmp, path)


STATE = load(STATE_PATH, SEED_STATE)
OAUTH = load(OAUTH_PATH, {"clients": {}, "codes": {}, "tokens": {}, "refresh": {}})


def persist_state():
    save(STATE_PATH, STATE)


def persist_oauth():
    save(OAUTH_PATH, OAUTH)


# --------------------------------------------------------------------------
# the two tools
# --------------------------------------------------------------------------

TOOLS = [
    {
        "name": "list_agents",
        "title": "List KnockBot agents",
        "description": (
            "List the KnockBot agents (bots) that exist, what each one's job is, "
            "and how many tasks are waiting on its list. Call this before assigning "
            "a task so the task goes to the right agent."
        ),
        "inputSchema": {
            "type": "object",
            "properties": {
                "project": {
                    "type": "string",
                    "description": "Optional: only agents belonging to this project/business.",
                }
            },
            "required": [],
            "additionalProperties": False,
        },
        "annotations": {
            "title": "List KnockBot agents",
            "readOnlyHint": True,
            "openWorldHint": False,
        },
    },
    {
        "name": "assign_task",
        "title": "Assign a task to a KnockBot agent",
        "description": (
            "Put a task on a KnockBot agent's list. The agent picks it up when it is "
            "next free. Use list_agents first to get a valid agent id. Set recurrence "
            "for a repeating task, otherwise leave it out."
        ),
        "inputSchema": {
            "type": "object",
            "properties": {
                "agent": {
                    "type": "string",
                    "description": "Agent id from list_agents, e.g. 'ledger'.",
                },
                "project": {
                    "type": "string",
                    "description": "Which project/business this task belongs to. Always pass it explicitly.",
                },
                "title": {
                    "type": "string",
                    "description": "One line saying what to do.",
                },
                "details": {
                    "type": "string",
                    "description": "The full brief: context, what done looks like, what not to do.",
                },
                "recurrence": {
                    "type": "string",
                    "description": "Optional. Plain English, e.g. 'every Monday 08:00'. Omit for a one-off.",
                },
            },
            "required": ["agent", "project", "title"],
            "additionalProperties": False,
        },
        "annotations": {
            "title": "Assign a task to a KnockBot agent",
            "readOnlyHint": False,
            "destructiveHint": False,
            "idempotentHint": False,
            "openWorldHint": False,
        },
    },
]


def tool_list_agents(args):
    project = (args or {}).get("project")
    reg = registry.load_registry()
    rows = []
    for agent in STATE["agents"]:
        if project and agent.get("project") != project:
            continue
        waiting = sum(
            1 for t in STATE["tasks"] if t["agent"] == agent["id"] and t["status"] == "waiting"
        )
        caps = registry.summarise_for_agent(agent, reg)
        line = (
            f"- {agent['id']} ({agent['name']}) - {agent['job']} "
            f"[project: {agent.get('project', '-')}, waiting: {waiting}]\n"
            f"    operates: {agent['operates']}\n"
            f"    skills: {', '.join(caps['skill']) or 'none'}\n"
            f"    connections: {', '.join(caps['connection']) or 'none'}"
        )
        if caps["needs_approval"]:
            line += f"\n    needs approval: {', '.join(caps['needs_approval'])}"
        rows.append(line)
    if not rows:
        return "No agents match." if project else "No agents exist yet."
    return f"{len(rows)} agent(s):\n" + "\n".join(rows)


def tool_assign_task(args):
    args = args or {}
    agent_id = args.get("agent")
    known = {a["id"] for a in STATE["agents"]}
    if agent_id not in known:
        return (
            f"No agent with id {agent_id!r}. Known agents: {', '.join(sorted(known))}. "
            "Call list_agents first."
        ), True
    task = {
        "id": f"t{len(STATE['tasks']) + 1:04d}",
        "agent": agent_id,
        "project": args.get("project", ""),
        "title": args.get("title", ""),
        "details": args.get("details", ""),
        "recurrence": args.get("recurrence") or None,
        "status": "waiting",
        "created": datetime.datetime.now().isoformat(timespec="seconds"),
        "source": "chatgpt-mcp",
    }
    agent = next(a for a in STATE["agents"] if a["id"] == agent_id)
    project = task["project"] or agent.get("project") or "default"
    task["project"] = project

    brief = (
        f"# {task['title']}\n\n"
        f"- task: {task['id']}\n- agent: {agent_id}\n- project: {project}\n"
        f"- recurrence: {task['recurrence'] or 'one-off'}\n"
        f"- source: {task['source']}\n\n## Brief\n\n{task['details'] or '(none given)'}\n"
    )
    try:
        job = workspace.job_workspace(project, task["id"], brief)
        task["workspace"] = job
    except OSError as exc:  # a broken workspace must not swallow the task
        job = None
        task["workspace"] = None
        log(f"!!! workspace not created for {task['id']}: {exc}", indent=True)

    with _lock:
        STATE["tasks"].append(task)
        persist_state()
    log(f"*** WRITE ACCEPTED: task {task['id']} -> agent {agent_id} "
        f"({task['title'][:60]!r}) recurrence={task['recurrence']!r}")
    if job:
        log(f"    working copy: {job}", indent=True)
    when = f"repeating: {task['recurrence']}" if task["recurrence"] else "one-off"
    return (
        f"Task {task['id']} added to {agent_id}'s list ({when}).\n"
        f"  title: {task['title']}\n"
        f"  project: {project}\n"
        f"  status: waiting\n"
        f"  working copy: {job or 'not created'}"
    ), False


def call_tool(name, args):
    if name == "list_agents":
        return tool_list_agents(args), False
    if name == "assign_task":
        return tool_assign_task(args)
    return f"Unknown tool: {name}", True


# --------------------------------------------------------------------------
# OAuth - ChatGPT registers itself, so this has to be real
# --------------------------------------------------------------------------


def now():
    return int(datetime.datetime.now().timestamp())


def new_token(prefix):
    return f"{prefix}_{secrets.token_urlsafe(32)}"


def pkce_ok(verifier, challenge, method):
    if not challenge:
        return True
    if method == "S256":
        digest = hashlib.sha256(verifier.encode()).digest()
        return base64.urlsafe_b64encode(digest).rstrip(b"=").decode() == challenge
    return verifier == challenge


def valid_bearer(header):
    if not header or not header.lower().startswith("bearer "):
        return None
    token = header.split(None, 1)[1].strip()
    rec = OAUTH["tokens"].get(token)
    if not rec:
        return None
    if rec["expires"] < now():
        return None
    return rec


def mint_client(name, redirect_uris, auth_method="none"):
    """Register a client. Used by DCR and by --mint-client for a form that
    insists on a client id before it will talk to us."""
    client_id = new_token("kb-client")
    record = {
        "client_id": client_id,
        "client_name": name,
        "redirect_uris": redirect_uris,
        "grant_types": ["authorization_code", "refresh_token"],
        "token_endpoint_auth_method": auth_method,
        "client_id_issued_at": now(),
    }
    if auth_method != "none":
        record["client_secret"] = new_token("kb-cs")
    with _lock:
        OAUTH["clients"][client_id] = record
        persist_oauth()
    return record


APPROVE_SECRET = os.environ.get("KNOCKBOT_APPROVE_SECRET") or None

APPROVE_PAGE = """<!doctype html><meta charset=utf-8>
<title>KnockBot - allow access?</title>
<style>
 body{font:16px/1.5 system-ui,sans-serif;max-width:34rem;margin:12vh auto;padding:0 1.5rem;
      background:#14110f;color:#efe7dd}
 .k{font-size:2.6rem}
 code{background:#241f1b;padding:.15rem .4rem;border-radius:.3rem;font-size:.85em}
 button{font:inherit;padding:.7rem 1.6rem;border:0;border-radius:.4rem;
        background:#c98a3a;color:#14110f;font-weight:600;cursor:pointer}
 .muted{color:#a0938a;font-size:.9rem}
</style>
<p class=k>&#9994;</p>
<h1>Knock knock</h1>
<p><strong>%(client)s</strong> wants to see your KnockBot agents and add tasks to their lists.</p>
<p class=muted>Scope: <code>%(scope)s</code><br>Redirecting to <code>%(redirect)s</code></p>
<form method=post>
%(fields)s
%(passphrase)s
<button type=submit name=approve value=yes>Allow</button>
</form>
%(warning)s
<p class=muted>This is the KnockBot spike. Nothing here is production.</p>
"""


# --------------------------------------------------------------------------
# HTTP
# --------------------------------------------------------------------------


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"
    server_version = "KnockBotSpike/0.1"

    # -- plumbing ---------------------------------------------------------

    def base_url(self):
        proto = self.headers.get("x-forwarded-proto", "http")
        host = self.headers.get("x-forwarded-host") or self.headers.get("host", "localhost")
        return f"{proto}://{host}"

    def read_body(self):
        length = int(self.headers.get("content-length") or 0)
        return self.rfile.read(length) if length else b""

    def send_json(self, obj, status=200, extra=None):
        payload = json.dumps(obj).encode()
        self.send_response(status)
        self.send_header("content-type", "application/json")
        self.send_header("content-length", str(len(payload)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(payload)
        log(f"<- {status} json", indent=True)

    def send_sse(self, obj, extra=None):
        body = f"event: message\ndata: {json.dumps(obj)}\n\n".encode()
        self.send_response(200)
        self.send_header("content-type", "text/event-stream")
        self.send_header("cache-control", "no-cache")
        self.send_header("content-length", str(len(body)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(body)
        log("<- 200 sse", indent=True)

    def send_html(self, html, status=200, extra=None):
        payload = html.encode()
        self.send_response(status)
        self.send_header("content-type", "text/html; charset=utf-8")
        self.send_header("content-length", str(len(payload)))
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        self.wfile.write(payload)
        log(f"<- {status} html", indent=True)

    def send_empty(self, status, extra=None):
        self.send_response(status)
        self.send_header("content-length", "0")
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.end_headers()
        log(f"<- {status}", indent=True)

    def log_message(self, *a):
        pass  # we do our own

    def log_request_in(self, body=b""):
        route = "public" if self.headers.get("tailscale-funnel-request") else "direct/tailnet"
        log(f"{self.command} {self.path}  [{route}] ua={self.headers.get('user-agent', '-')!r}")
        for k, v in self.headers.items():
            if k.lower() == "authorization":
                v = v.split(None, 1)[0] + " <redacted>"
            log(f"header {k}: {v}", indent=True)
        if body:
            log(f"body {body[:1200].decode('utf-8', 'replace')!r}", indent=True)

    # -- routing ----------------------------------------------------------

    def do_GET(self):
        self.log_request_in()
        path = urllib.parse.urlparse(self.path).path

        if path.startswith("/.well-known/oauth-protected-resource"):
            return self.send_json({
                "resource": f"{self.base_url()}/mcp",
                "authorization_servers": [self.base_url()],
                "scopes_supported": SCOPES,
                "bearer_methods_supported": ["header"],
            })

        if path.startswith("/.well-known/oauth-authorization-server") or \
           path.startswith("/.well-known/openid-configuration"):
            base = self.base_url()
            return self.send_json({
                "issuer": base,
                "authorization_endpoint": f"{base}/authorize",
                "token_endpoint": f"{base}/token",
                "registration_endpoint": f"{base}/register",
                "scopes_supported": SCOPES,
                "response_types_supported": ["code"],
                "grant_types_supported": ["authorization_code", "refresh_token"],
                "code_challenge_methods_supported": ["S256", "plain"],
                "token_endpoint_auth_methods_supported":
                    ["none", "client_secret_post", "client_secret_basic"],
            })

        if path == "/authorize":
            return self.authorize_page()

        if path == "/mcp":
            # We never push. Saying so plainly beats a hanging stream.
            return self.send_empty(405, {"allow": "POST, DELETE"})

        if path in ("/", "/status"):
            waiting = sum(1 for t in STATE["tasks"] if t["status"] == "waiting")
            return self.send_json({
                "knockbot": "spike",
                "auth": "off" if NO_AUTH else "oauth",
                "agents": len(STATE["agents"]),
                "tasks": len(STATE["tasks"]),
                "waiting": waiting,
                "mcp": f"{self.base_url()}/mcp",
            })

        return self.send_json({"error": "not found", "path": path}, 404)

    def do_POST(self):
        body = self.read_body()
        self.log_request_in(body)
        path = urllib.parse.urlparse(self.path).path

        if path == "/register":
            return self.register(body)
        if path == "/authorize":
            return self.authorize_submit(body)
        if path == "/token":
            return self.token(body)
        if path == "/mcp":
            return self.mcp(body)
        return self.send_json({"error": "not found", "path": path}, 404)

    def do_DELETE(self):
        self.log_request_in()
        if urllib.parse.urlparse(self.path).path == "/mcp":
            log("session ended by client", indent=True)
            return self.send_empty(200)
        return self.send_json({"error": "not found"}, 404)

    # -- oauth endpoints --------------------------------------------------

    def register(self, body):
        try:
            req = json.loads(body or b"{}")
        except ValueError:
            return self.send_json({"error": "invalid_client_metadata"}, 400)
        method = req.get("token_endpoint_auth_method", "none")
        record = mint_client(req.get("client_name", "unknown client"),
                             req.get("redirect_uris", []), method)
        log(f"*** DCR: {record['client_name']!r} registered as {record['client_id']} "
            f"redirects={record['redirect_uris']}")
        return self.send_json(record, 201)

    def authorize_page(self):
        q = dict(urllib.parse.parse_qsl(urllib.parse.urlparse(self.path).query))
        client = OAUTH["clients"].get(q.get("client_id", ""), {})
        if not client and not NO_AUTH:
            log(f"!!! authorize for unknown client_id={q.get('client_id')!r}", indent=True)
        fields = "\n".join(
            f'<input type=hidden name="{urllib.parse.quote(k)}" value="{urllib.parse.quote(v)}">'
            for k, v in q.items()
        )
        return self.send_html(APPROVE_PAGE % {
            "client": client.get("client_name", q.get("client_id", "A client")),
            "scope": q.get("scope", " ".join(SCOPES)),
            "redirect": q.get("redirect_uri", "?"),
            "fields": fields,
            "passphrase": (
                '<p><input type=password name=passphrase placeholder="Passphrase" '
                'style="font:inherit;padding:.6rem;border-radius:.4rem;border:1px solid #3a322c;'
                'background:#1c1815;color:#efe7dd;width:100%%"></p>'
                if APPROVE_SECRET else ""),
            "warning": (
                "" if APPROVE_SECRET else
                '<p class=muted style="color:#e0705a">No passphrase is set. Anyone who '
                'reaches this page can grant themselves access. Set '
                '<code>KNOCKBOT_APPROVE_SECRET</code>.</p>'),
        })

    def authorize_submit(self, body):
        form = {k: urllib.parse.unquote(v) for k, v in
                urllib.parse.parse_qsl(body.decode("utf-8", "replace"))}
        if APPROVE_SECRET and not secrets.compare_digest(
                form.get("passphrase", ""), APPROVE_SECRET):
            log("!!! APPROVAL REFUSED: wrong or missing passphrase", indent=True)
            return self.send_html(
                "<!doctype html><meta charset=utf-8><title>No</title>"
                "<p style='font:16px system-ui;margin:12vh auto;max-width:24rem'>"
                "Wrong passphrase. Nothing was granted.</p>", 403)
        redirect_uri = form.get("redirect_uri", "")
        code = new_token("kb-code")
        with _lock:
            OAUTH["codes"][code] = {
                "client_id": form.get("client_id"),
                "redirect_uri": redirect_uri,
                "code_challenge": form.get("code_challenge"),
                "code_challenge_method": form.get("code_challenge_method", "plain"),
                "scope": form.get("scope", " ".join(SCOPES)),
                "expires": now() + 600,
            }
            persist_oauth()
        sep = "&" if "?" in redirect_uri else "?"
        target = f"{redirect_uri}{sep}code={urllib.parse.quote(code)}"
        if form.get("state"):
            target += f"&state={urllib.parse.quote(form['state'])}"
        log(f"*** AUTHORIZED: code issued to {form.get('client_id')} -> {redirect_uri}")
        return self.send_empty(302, {"location": target})

    def token(self, body):
        form = dict(urllib.parse.parse_qsl(body.decode("utf-8", "replace")))
        grant = form.get("grant_type")

        if grant == "authorization_code":
            rec = OAUTH["codes"].get(form.get("code", ""))
            if not rec or rec["expires"] < now():
                log("!!! token: bad or expired code", indent=True)
                return self.send_json({"error": "invalid_grant"}, 400)
            if not pkce_ok(form.get("code_verifier", ""), rec.get("code_challenge"),
                           rec.get("code_challenge_method", "plain")):
                log("!!! token: PKCE mismatch", indent=True)
                return self.send_json({"error": "invalid_grant"}, 400)
            scope = rec["scope"]
            client_id = rec["client_id"]
            with _lock:
                OAUTH["codes"].pop(form["code"], None)
        elif grant == "refresh_token":
            rec = OAUTH["refresh"].get(form.get("refresh_token", ""))
            if not rec:
                log("!!! token: bad refresh token", indent=True)
                return self.send_json({"error": "invalid_grant"}, 400)
            scope, client_id = rec["scope"], rec["client_id"]
            log("*** REFRESH: access token renewed", indent=True)
        else:
            return self.send_json({"error": "unsupported_grant_type"}, 400)

        access = new_token("kb-at")
        refresh = new_token("kb-rt")
        with _lock:
            OAUTH["tokens"][access] = {"client_id": client_id, "scope": scope,
                                       "expires": now() + TOKEN_TTL}
            OAUTH["refresh"][refresh] = {"client_id": client_id, "scope": scope}
            persist_oauth()
        if grant == "authorization_code":
            log(f"*** TOKEN ISSUED to {client_id} scope={scope!r}")
        return self.send_json({
            "access_token": access,
            "token_type": "Bearer",
            "expires_in": TOKEN_TTL,
            "refresh_token": refresh,
            "scope": scope,
        })

    # -- MCP --------------------------------------------------------------

    def mcp(self, body):
        if not NO_AUTH:
            if not valid_bearer(self.headers.get("authorization")):
                log("!!! 401 - no valid bearer token", indent=True)
                return self.send_empty(401, {
                    "www-authenticate":
                        f'Bearer resource_metadata="{self.base_url()}'
                        f'/.well-known/oauth-protected-resource"'
                })

        try:
            msg = json.loads(body or b"{}")
        except ValueError:
            return self.send_json(
                {"jsonrpc": "2.0", "id": None,
                 "error": {"code": -32700, "message": "Parse error"}}, 400)

        batch = isinstance(msg, list)
        messages = msg if batch else [msg]
        replies = []
        headers = {}

        for m in messages:
            method = m.get("method", "<response>")
            log(f">>> JSONRPC {method}  id={m.get('id')}", indent=True)
            if method == "notifications/initialized":
                log("*** INITIALIZED - the client is live", indent=True)
                continue
            if "id" not in m:
                continue  # any other notification
            reply, hdrs = self.dispatch(method, m.get("params") or {}, m["id"])
            headers.update(hdrs)
            replies.append(reply)

        if not replies:
            return self.send_empty(202, headers)

        payload = replies if batch else replies[0]
        accept = self.headers.get("accept", "")
        if "text/event-stream" in accept and not JSON_ONLY:
            return self.send_sse(payload, headers)
        return self.send_json(payload, 200, headers)

    def dispatch(self, method, params, msg_id):
        def ok(result):
            return {"jsonrpc": "2.0", "id": msg_id, "result": result}

        def err(code, message):
            return {"jsonrpc": "2.0", "id": msg_id,
                    "error": {"code": code, "message": message}}

        if method == "initialize":
            asked = params.get("protocolVersion", DEFAULT_PROTOCOL)
            version = asked if asked in PROTOCOL_VERSIONS else DEFAULT_PROTOCOL
            client = params.get("clientInfo", {})
            if asked != version:
                log(f"!!! PROTOCOL MISMATCH: client asked {asked!r}, we can only "
                    f"answer {version!r}. Expect it to disconnect silently.", indent=True)
            log(f"*** INITIALIZE from {client.get('name', '?')} {client.get('version', '')} "
                f"asked={asked} answering={version}", indent=True)
            session = new_token("kb-sess")
            return ok({
                "protocolVersion": version,
                "capabilities": {"tools": {"listChanged": False}},
                "serverInfo": {"name": SERVER_NAME, "version": SERVER_VERSION},
                "instructions": (
                    "KnockBot holds agents (bots) that do business work. "
                    "Call list_agents to see them, then assign_task to put work on one's list."
                ),
            }), {"mcp-session-id": session, "mcp-protocol-version": version}

        if method == "tools/list":
            log("*** TOOLS/LIST - the client asked what we can do", indent=True)
            return ok({"tools": TOOLS}), {}

        if method == "tools/call":
            name = params.get("name")
            args = params.get("arguments") or {}
            log(f"*** TOOLS/CALL {name} args={json.dumps(args)[:500]}", indent=True)
            text, is_error = call_tool(name, args)
            return ok({"content": [{"type": "text", "text": text}],
                       "isError": bool(is_error)}), {}

        if method == "ping":
            return ok({}), {}

        log(f"!!! unknown method {method!r}", indent=True)
        return err(-32601, f"Method not found: {method}"), {}


# --------------------------------------------------------------------------

NO_AUTH = False
JSON_ONLY = False


def main():
    global NO_AUTH, JSON_ONLY
    ap = argparse.ArgumentParser(description="KnockBot MCP spike")
    ap.add_argument("--port", type=int, default=8787)
    ap.add_argument("--host", default="127.0.0.1")
    ap.add_argument("--mint-client", metavar="NAME",
                    help="pre-register a client and print the values a connector "
                         "form asks for, then exit")
    ap.add_argument("--public-url", default=None,
                    help="with --mint-client: the URL the client will reach us on")
    ap.add_argument("--json-only", action="store_true",
                    help="always answer with plain JSON, never SSE. The second "
                         "lever to pull if a client goes quiet after initialize.")
    ap.add_argument("--no-auth", action="store_true",
                    help="skip OAuth entirely. Local testing only - a ChatGPT "
                         "failure with this on tells you nothing.")
    args = ap.parse_args()
    NO_AUTH = args.no_auth
    JSON_ONLY = args.json_only

    if args.mint_client:
        base = (args.public_url or f"http://{args.host}:{args.port}").rstrip("/")
        rec = mint_client(args.mint_client,
                          ["https://chatgpt.com/connector_platform_oauth_redirect",
                           "https://chatgpt.com/aip/callback"],
                          "client_secret_post")
        print(f"""Connector details for {args.mint_client!r}

  MCP / server URL     {base}/mcp
  Authentication       OAuth

Advanced OAuth settings, only if the form insists:

  Client ID            {rec['client_id']}
  Client Secret        {rec['client_secret']}
  Authorization URL    {base}/authorize
  Token URL            {base}/token
  Scope                knockbot offline_access
  PKCE                 S256

Try WITHOUT the advanced settings first - the server publishes discovery and
accepts self-registration, so most clients need only the URL.""")
        return

    persist_state()
    log(f"--- {SERVER_NAME} {SERVER_VERSION} on {args.host}:{args.port} "
        f"auth={'OFF' if NO_AUTH else 'oauth'} "
        f"responses={'json-only' if JSON_ONLY else 'sse-when-accepted'} "
        f"agents={len(STATE['agents'])} tasks={len(STATE['tasks'])} ---")
    if NO_AUTH:
        log("!!! auth is OFF. If ChatGPT fails now you cannot tell a plan limit "
            "from a missing sign-in.")
    if not NO_AUTH and not APPROVE_SECRET:
        log("!!! NO APPROVE PASSPHRASE. The Allow page grants a token to anyone "
            "who reaches it. Fine on loopback; NOT fine behind an open tunnel. "
            "Set KNOCKBOT_APPROVE_SECRET.")
    try:
        ThreadingHTTPServer((args.host, args.port), Handler).serve_forever()
    except KeyboardInterrupt:
        log("--- stopped ---")


if __name__ == "__main__":
    main()
