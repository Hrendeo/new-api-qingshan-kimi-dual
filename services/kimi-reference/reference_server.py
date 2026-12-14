"""Local Kimi Chat input metering over a systemd-owned Unix socket."""

import json
import os
from pathlib import Path
import socket
import socketserver
import sys
import threading
from http.server import BaseHTTPRequestHandler

ROOT = Path(__file__).resolve().parent
sys.path[:0] = [str(ROOT), str(ROOT / "vendor")]
from count_reference import count_reference, tokenizer

MAX_BODY = 8 << 20


class CountHandler(BaseHTTPRequestHandler):
    timeout = 4

    def log_message(self, *args):
        pass

    def reply(self, status, data):
        payload = json.dumps(data, separators=(",", ":")).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.send_header("Connection", "close")
        self.end_headers()
        self.wfile.write(payload)

    def do_POST(self):
        if self.path not in ("/count","/commit"):
            return self.reply(404, {"error": "unknown_path"})
        lengths = self.headers.get_all("Content-Length", [])
        if "Transfer-Encoding" in self.headers or len(lengths) != 1:
            return self.reply(400, {"error": "content_length_required"})
        length = lengths[0]
        if not length.isascii() or not length.isdecimal() or len(length) > 8 or int(length) > MAX_BODY:
            return self.reply(413, {"error": "invalid_size"})
        raw = self.rfile.read(int(length))
        if len(raw) != int(length):
            return self.reply(400, {"error": "incomplete_body"})
        try:
            body = json.loads(raw)
            if not isinstance(body, dict):
                raise ValueError()
            if self.path == "/commit":
                from prefix78 import commit
                if set(body) != {"ticket"} or not commit(body.get("ticket")):
                    return self.reply(409, {"error":"expired_or_unknown"})
                self.send_response(204)
                self.send_header("Connection","close")
                self.end_headers()
                return
            scope = self.headers.get("X-Local-Scope", "")
            ttl = self.headers.get("X-Local-TTL", "")
            if scope and (len(scope) != 64 or not all(c in "abcdef0123456789" for c in scope)):
                raise ValueError()
            result = count_reference(body, scope=scope, ttl=ttl)
        except (ValueError, KeyError, TypeError, AttributeError, OSError, OverflowError, RecursionError):
            return self.reply(422, {"error": "unsupported_request"})
        except Exception:
            return self.reply(500, {"error": "count_unavailable"})
        self.reply(200, result)


class CountServer(socketserver.ThreadingMixIn, socketserver.UnixStreamServer):
    daemon_threads = True

    def __init__(self, listener):
        super().__init__(listener.getsockname(), CountHandler, bind_and_activate=False)
        self.socket.close()
        self.socket = listener
        self.slots = threading.BoundedSemaphore(6)

    def process_request(self, request, client_address):
        if not self.slots.acquire(blocking=False):
            try:
                request.settimeout(0.1)
                request.sendall(b"HTTP/1.0 503 Busy\r\nConnection: close\r\nContent-Length: 0\r\n\r\n")
            except OSError:
                pass
            finally:
                self.shutdown_request(request)
            return
        try:
            super().process_request(request, client_address)
        except BaseException:
            self.slots.release()
            raise

    def process_request_thread(self, request, client_address):
        try:
            super().process_request_thread(request, client_address)
        finally:
            self.slots.release()

    def handle_error(self, request, client_address):
        # Socket disconnects and invalid input never log request content.
        pass


if __name__ == "__main__":
    if os.geteuid() == 0:
        raise SystemExit("the socket-activated service requires a non-root user")
    if os.environ.get("LISTEN_PID") != str(os.getpid()) or os.environ.get("LISTEN_FDS") != "1":
        raise SystemExit("one systemd listener is required")
    tokenizer()
    with CountServer(socket.socket(fileno=3)) as server:
        server.serve_forever()
