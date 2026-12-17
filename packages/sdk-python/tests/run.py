#!/usr/bin/env python3
"""Self-contained Python SDK test suite (stdlib only): boots an in-process
stub server, runs behavioral assertions, then a gated live test.
Run: python3 tests/run.py   (live: PAYLOADFOX_E2E_BASE/KEY/SOURCE set)
"""
import json
import os
import sys
import threading
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

sys.path.insert(0, os.path.join(os.path.dirname(__file__), "..", "src"))
from payloadfox import ApiError, PayloadFox  # noqa: E402

PASS = 0
FAIL = 0


def check(name, cond, detail=""):
    global PASS, FAIL
    if cond:
        PASS += 1
        print("ok - %s" % name)
    else:
        FAIL += 1
        print("FAIL - %s %s" % (name, detail))


HITS = {}
SEEN = {}


def _accepted(event_id, status="accepted"):
    return 202, {"success": True, "event_id": event_id, "status": status,
                 "received_at": "2026-01-01T00:00:00Z"}


class Stub(BaseHTTPRequestHandler):
    def _json(self, code, obj, extra=None):
        raw = json.dumps(obj).encode()
        self.send_response(code)
        self.send_header("Content-Type", "application/json")
        for k, v in (extra or {}).items():
            self.send_header(k, v)
        self.send_header("Content-Length", str(len(raw)))
        self.end_headers()
        self.wfile.write(raw)

    def do_POST(self):  # /v1/sources/{key}/events
        parts = self.path.split("/")
        key = parts[3] if len(parts) > 3 else ""
        HITS[key] = HITS.get(key, 0) + 1
        length = int(self.headers.get("Content-Length") or 0)
        SEEN[key] = {"headers": {k.lower(): v for k, v in self.headers.items()},
                     "body": self.rfile.read(length).decode()}
        if key == "ok":
            code, obj = _accepted("evt_1")
            self._json(code, obj)
        elif key == "dup":
            code, obj = _accepted("evt_1", "duplicate")
            self._json(code, obj)
        elif key == "unauth":
            self._json(401, {"error": "invalid signature"})
        elif key == "flaky":
            if HITS[key] < 3:
                self._json(500, {"error": "boom"})
            else:
                code, obj = _accepted("evt_9")
                self._json(code, obj)
        elif key == "down":
            self._json(503, {"error": "down"})
        else:
            self._json(404, {"error": "unknown stub"})

    def do_GET(self):  # /v1/events/{id}
        if self.path == "/v1/events/evt_1":
            if self.headers.get("Authorization") == "Bearer k-secret":
                self._json(200, {"id": "evt_1", "type": "order.created"})
            else:
                self._json(401, {"error": "missing bearer token"})
        elif self.path.startswith("/v1/events/"):
            self._json(404, {"error": "not found"})
        else:
            self._json(404, {"error": "unknown stub"})

    def log_message(self, *a):
        pass


server = ThreadingHTTPServer(("127.0.0.1", 0), Stub)
threading.Thread(target=server.serve_forever, daemon=True).start()
BASE = "http://127.0.0.1:%d" % server.server_port


def mk(**extra):
    args = {"base_url": BASE, "timeout": 5.0, "max_retries": 3}
    args.update(extra)
    return PayloadFox(**args)


try:
    acc = mk().publish_event("ok", {"type": "order.created",
                                    "data": {"order_id": "O-1"},
                                    "idempotency_key": "k-1"})
    check("publish returns event id", acc.get("event_id") == "evt_1" and acc.get("success"))
    hdr = SEEN["ok"]["headers"]
    check("publish sends idempotency + type headers",
          hdr.get("idempotency-key") == "k-1"
          and hdr.get("x-payloadfox-event-type") == "order.created", json.dumps(hdr))
    check("publish posts raw data body",
          SEEN["ok"]["body"] == '{"order_id": "O-1"}', SEEN["ok"]["body"])

    acc = mk().publish_event("dup", {"data": {}})
    check("duplicate returns stored status", acc.get("status") == "duplicate")

    try:
        mk().publish_event("unauth", {"data": {}})
        check("401 throws", False)
    except ApiError as e:
        check("401 non-retryable", e.status == 401 and not e.retryable)

    acc = mk().publish_event("flaky", {"data": {}})
    check("retry-then-success", acc.get("event_id") == "evt_9")

    try:
        mk(max_retries=2).publish_event("down", {"data": {}})
        check("503 exhausts", False)
    except ApiError as e:
        check("503 retryable + 3 attempts", e.retryable and HITS.get("down") == 3,
              "hits=%s" % HITS.get("down"))

    ev = mk(api_key="k-secret").get_event("evt_1")
    check("getEvent round trip", ev.get("id") == "evt_1")
    try:
        mk().get_event("evt_1")
        check("missing key fails", False)
    except ApiError as e:
        check("missing key 401", e.status == 401)
    try:
        mk(api_key="k-secret").get_event("missing")
        check("missing event fails", False)
    except ApiError as e:
        check("missing event 404", e.status == 404 and not e.retryable)

    try:
        PayloadFox("")
        check("empty base_url fails", False)
    except ValueError:
        check("empty base_url fails", True)

    lbase, lkey, lsrc = (os.environ.get("PAYLOADFOX_E2E_BASE"),
                         os.environ.get("PAYLOADFOX_E2E_KEY"),
                         os.environ.get("PAYLOADFOX_E2E_SOURCE"))
    if lbase and lkey and lsrc:
        c = PayloadFox(lbase, api_key=lkey)
        acc = c.publish_event(lsrc, {"type": "sdk.e2e", "data": {"hello": "python-sdk"},
                                     "idempotency_key": "python-sdk-live-1"})
        ev = c.get_event(acc["event_id"])
        check("live publish round-trip",
              acc.get("success") and ev.get("id") == acc.get("event_id"),
              acc.get("event_id"))
    else:
        print("skip - live (env not set)")
finally:
    server.shutdown()

print("---\npass=%d fail=%d" % (PASS, FAIL))
sys.exit(1 if FAIL else 0)
