#!/usr/bin/env python3
"""Throwaway request logger — proves the Funnel path reaches this machine.

Logging is the point. The failure we hunt later is silent: a client connects,
says hello, and then never asks for the tool list. Only a request log shows it.

    python3 spike/funnel-check.py [port]     # default 8787
"""
import json, sys, datetime
from http.server import BaseHTTPRequestHandler, HTTPServer

PORT = int(sys.argv[1]) if len(sys.argv) > 1 else 8787
LOG = "spike/requests.log"


def log(line):
    stamp = datetime.datetime.now().isoformat(timespec="seconds")
    print(f"{stamp}  {line}", flush=True)
    with open(LOG, "a") as fh:
        fh.write(f"{stamp}  {line}\n")


class Handler(BaseHTTPRequestHandler):
    def _handle(self):
        length = int(self.headers.get("content-length") or 0)
        body = self.rfile.read(length).decode("utf-8", "replace") if length else ""
        log(f"{self.command} {self.path} from={self.client_address[0]} "
            f"ua={self.headers.get('user-agent','-')!r} body={body[:400]!r}")
        for k, v in self.headers.items():
            log(f"    header {k}: {v}")
        payload = json.dumps({"knockbot": "funnel ok", "path": self.path}).encode()
        self.send_response(200)
        self.send_header("content-type", "application/json")
        self.send_header("content-length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)

    do_GET = do_POST = do_PUT = do_DELETE = do_PATCH = _handle

    def log_message(self, *a):  # silence the default stderr line; we log our own
        pass


if __name__ == "__main__":
    log(f"--- listening on 127.0.0.1:{PORT} ---")
    HTTPServer(("127.0.0.1", PORT), Handler).serve_forever()
