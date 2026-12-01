#!/usr/bin/env python3
"""ClipCatch opt-in push hub. Run behind HTTPS reverse proxy on a managed server.
No remote shell and no arbitrary download URL: only version-pinned updates.
The hub is OFF until configured and deployed. Stable channel is OFF by default.
"""
import hmac
import json
import os
import queue
import re
import tempfile
import threading
from datetime import datetime, timedelta, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.parse import parse_qs, urlparse

ADMIN_TOKEN = os.getenv("CLIPCATCH_FLEET_ADMIN_TOKEN", "")
AGENT_TOKEN = os.getenv("CLIPCATCH_FLEET_AGENT_TOKEN", "")
STATE_FILE = Path(os.getenv("CLIPCATCH_FLEET_STATE_FILE", ""))
ALLOW_STABLE = os.getenv("CLIPCATCH_FLEET_STABLE_ENABLED") == "1"
BIND = ("127.0.0.1", int(os.getenv("CLIPCATCH_FLEET_PORT", "18991")))
LOCK = threading.RLock()
SUBSCRIBERS = {"preview": set(), "stable": set()}
LATEST = {}
VERSION = {
    "preview": re.compile(r"^\d+\.\d+\.\d+-test\.\d+$"),
    "stable": re.compile(r"^\d+\.\d+\.\d+$"),
}
ID = re.compile(r"^[A-Za-z0-9_-]{10,96}$")


def save_state(value):
    STATE_FILE.parent.mkdir(mode=0o700, parents=True, exist_ok=True)
    fd, name = tempfile.mkstemp(prefix=".fleet-", dir=STATE_FILE.parent)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as stream:
            os.fchmod(stream.fileno(), 0o600)
            json.dump(value, stream, ensure_ascii=False)
        os.replace(name, STATE_FILE)
    finally:
        if os.path.exists(name):
            os.unlink(name)


def allowed(channel, version):
    return (channel in VERSION and (channel != "stable" or ALLOW_STABLE)
            and isinstance(version, str) and VERSION[channel].fullmatch(version))


class Handler(BaseHTTPRequestHandler):
    protocol_version = "HTTP/1.1"

    def log_message(self, fmt, *args):
        # Do not log bearer tokens, paths with sensitive query strings or body.
        pass

    def send_json(self, status, obj):
        data = json.dumps(obj, ensure_ascii=False).encode("utf-8")
        self.send_response(status)
        self.send_header("Content-Type", "application/json; charset=utf-8")
        self.send_header("Cache-Control", "no-store")
        self.send_header("Content-Length", str(len(data)))
        self.end_headers()
        self.wfile.write(data)

    def authorized(self, expected):
        value = self.headers.get("Authorization", "")
        return bool(expected and hmac.compare_digest(value, "Bearer " + expected))

    def do_POST(self):
        if urlparse(self.path).path != "/v1/commands":
            return self.send_json(404, {"error": "not found"})
        if not self.authorized(ADMIN_TOKEN):
            return self.send_json(401, {"error": "unauthorized"})
        try:
            length = int(self.headers.get("Content-Length", "0"))
            if not 0 < length <= 2048:
                return self.send_json(413, {"error": "command too large"})
            obj = json.loads(self.rfile.read(length))
            if set(obj) != {"request_id", "channel", "target_version", "execute"}:
                return self.send_json(400, {"error": "invalid fields"})
            cid, channel, version = obj["request_id"], obj["channel"], obj["target_version"]
            if (obj["execute"] is not True or not isinstance(cid, str)
                    or not ID.fullmatch(cid) or not allowed(channel, version)):
                return self.send_json(400, {"error": "invalid channel, version or confirmation"})
            issued = datetime.now(timezone.utc)
            cmd = dict(obj, issued_at=issued.isoformat(),
                       expires_at=(issued + timedelta(days=14)).isoformat())
        except (ValueError, TypeError, json.JSONDecodeError, KeyError):
            return self.send_json(400, {"error": "bad JSON"})
        with LOCK:
            existing = LATEST.get(channel)
            if existing and existing["request_id"] == cid:
                if existing["target_version"] != version:
                    return self.send_json(409, {"error": "request ID reused"})
                return self.send_json(200, existing)
            new = dict(LATEST, **{channel: cmd})
            try:
                save_state(new)
            except OSError:
                return self.send_json(500, {"error": "command persistence failed"})
            LATEST.clear()
            LATEST.update(new)
            for listener in list(SUBSCRIBERS[channel]):
                try:
                    listener.put_nowait(cmd)
                except queue.Full:
                    pass  # A reconnect receives the latest command.
        return self.send_json(200, cmd)

    def do_GET(self):
        parsed = urlparse(self.path)
        if parsed.path != "/v1/events":
            return self.send_json(404, {"error": "not found"})
        if not self.authorized(AGENT_TOKEN):
            return self.send_json(401, {"error": "unauthorized"})
        channel = parse_qs(parsed.query).get("channel", [""])[0]
        if channel not in VERSION or (channel == "stable" and not ALLOW_STABLE):
            return self.send_json(403, {"error": "channel disabled"})
        listener = queue.Queue(maxsize=2)
        with LOCK:
            SUBSCRIBERS[channel].add(listener)
            initial = LATEST.get(channel)
        self.send_response(200)
        self.send_header("Content-Type", "text/event-stream")
        self.send_header("Cache-Control", "no-cache, no-transform")
        self.send_header("X-Accel-Buffering", "no")
        self.end_headers()

        def send(command):
            if datetime.fromisoformat(command["expires_at"]) <= datetime.now(timezone.utc):
                return
            payload = json.dumps(command, ensure_ascii=False)
            self.wfile.write(("event: command\ndata: " + payload + "\n\n").encode("utf-8"))
            self.wfile.flush()

        try:
            if initial:
                send(initial)
            self.wfile.write(b": connected\n\n")
            self.wfile.flush()
            while True:
                try:
                    cmd = listener.get(timeout=25)
                    send(cmd)
                except queue.Empty:
                    self.wfile.write(b": keepalive\n\n")
                    self.wfile.flush()
        except (BrokenPipeError, ConnectionResetError, OSError):
            pass
        finally:
            with LOCK:
                SUBSCRIBERS[channel].discard(listener)


if __name__ == "__main__":
    if (not ADMIN_TOKEN or not AGENT_TOKEN or ADMIN_TOKEN == AGENT_TOKEN
            or not os.environ.get("CLIPCATCH_FLEET_STATE_FILE")):
        raise SystemExit("Distinct agent/admin tokens and state file are required.")
    if STATE_FILE.exists():
        LATEST.update(json.loads(STATE_FILE.read_text(encoding="utf-8")))
    print(f"ClipCatch fleet hub ready on {BIND[0]}:{BIND[1]} "
          f"(stable={ALLOW_STABLE}); HTTPS reverse proxy is REQUIRED.")
    server = ThreadingHTTPServer(BIND, Handler)
    server.daemon_threads = True
    server.serve_forever()
