"""Run after blood build driver.main -o .blood/driver."""
import json
import os
import subprocess
import ssl
import tempfile
import time
import threading
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer


class Handler(BaseHTTPRequestHandler):
    def reply(self, body, status=200, mime="application/json"):
        self.send_response(status)
        self.send_header("Content-Type", mime)
        self.end_headers()
        self.wfile.write(body)

    def do_POST(self):
        payload = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        expected = {"model": "test/model", "stream": False,
                    "messages": [{"role": "user", "content": "Name the third planet from the Sun."}]}
        if self.path == "/media/chat/completions":
            if payload != {
                "models": ["test/vision", "test/backup"],
                "provider": {"only": ["test"], "require_parameters": True},
                "reasoning": {"effort": "low"},
                "stream": True, "stream_options": {"include_usage": True},
                "messages": [{"role": "user", "content": [
                    {"type": "text", "text": "Describe"},
                    {"type": "image_url", "image_url": {"url": "https://example.org/photo.png"}},
                ]}],
                "tools": [{"type": "function", "function": {
                    "name": "lookup", "description": "Look up a planet", "parameters": {"type": "object"}
                }}],
            }:
                return self.reply(b"{}", 400)
            events = []
            for part in [
                {"index": 0, "id": "call_1", "type": "function",
                 "function": {"name": "lookup", "arguments": '{"name":'}},
                {"index": 0, "function": {"arguments": '"Earth"}'}},
            ]:
                events.append({"choices": [{"index": 0, "delta": {"tool_calls": [part]}}]})
            for count in [1, 2]:
                events.append({"choices": [], "usage": {
                    "prompt_tokens": 9, "completion_tokens": count, "total_tokens": 9 + count, "cost": 0.25
                }})
            data = "".join(f"data: {json.dumps(event)}\n\n" for event in events)
            return self.reply((data + "data: [DONE]\n\n").encode(), mime="text/event-stream")
        if self.path == "/conversation/chat/completions":
            expected["messages"].insert(0, {"role": "system", "content": "Use one word."})
            if payload.get("stream") is True:
                expected["stream"] = True
                expected["messages"].extend([
                    {"role": "assistant", "content": "Earth"},
                    {"role": "user", "content": "Name its satellite."},
                ])
                if payload != expected:
                    return self.reply(b"{}", 400)
                return self.reply(b'data: {"choices":[{"index":0,"delta":{"content":"Moon"}}]}\n\ndata: [DONE]\n\n',
                                  mime="text/event-stream")
        if payload.get("stream") is True:
            expected["stream"] = True
            if payload != expected or self.headers.get("Accept") != "text/event-stream":
                return self.reply(b"{}", 400)
            self.send_response(200)
            self.send_header("Content-Type", "text/event-stream; charset=utf-8")
            self.end_headers()
            self.wfile.write(b': ping\r\ndata: {"choices":[{"index":0,"delta":{"content":"one"}}]}\r\n\r\n')
            if self.path.startswith("/cancel/"):
                self.connection.settimeout(2)
                if self.connection.recv(1) == b"":
                    cancelled.set()
                return
            if self.path.startswith("/cut/"):
                return
            if not received.wait(3):
                return
            self.wfile.write(b'data: {"choices":[{"index":0,"delta":{"content":"two"}}]}\n\ndata: [DONE]\n\n')
            return
        if (self.path not in ("/api/v1/chat/completions", "/conversation/chat/completions") or
                self.headers.get("Content-Type") != "application/json" or
                self.headers.get("Authorization") != "Bearer fake" or payload != expected):
            return self.reply(b"{}", 400)
        self.reply(json.dumps({
            "id": "gen", "model": "test/model",
            "choices": [{"index": 0, "finish_reason": "stop",
                         "message": {"role": "assistant", "content": "Earth"}}],
            "usage": {"prompt_tokens": 5, "completion_tokens": 1, "total_tokens": 6, "cost": 0.01}
        }).encode())

    def do_GET(self):
        if self.headers.get("Authorization") != "Bearer fake":
            return self.reply(b"{}", 401)
        if self.path.startswith("/retry/"):
            self.server.attempts += 1
            if self.server.attempts == 1:
                return self.reply(b"{}", 503)
            return self.reply(b'{"data":[]}')
        if self.path == "/api/v1/models?limit=5&offset=0":
            return self.reply(json.dumps({"data": [{"id": "test/model", "name": "A",
                                                   "extra": "x" * 150000}]}).encode())
        if self.path.startswith("/slow/"):
            time.sleep(2)
            return
        if self.path.startswith("/bad/"):
            return self.reply(b"invalid")
        if self.path.startswith("/mime/"):
            return self.reply(b"{}", mime="text/html")
        self.reply(b'{"error":{"message":"limit"}}', 429)


class SDK(unittest.TestCase):
    def environment(self, path, key):
        env = dict(os.environ, OPENROUTER_RETRIES="0", OPENROUTER_TIMEOUT_MS="4000", OPENROUTER_API_KEY=key, OPENROUTER_MODEL="test/model",
                   OPENROUTER_BASE_URL=f"http://127.0.0.1:{server.server_port}{path}")
        return env

    def call(self, path="/api/v1", key="fake", mode="models"):
        return subprocess.run([".blood/driver", mode], env=self.environment(path, key),
                              capture_output=True, timeout=5)

    def test_stream(self):
        with subprocess.Popen([".blood/driver", "stream"], stderr=subprocess.PIPE,
                              env=self.environment("/api/v1", "fake")) as proc:
            self.assertEqual(proc.stderr.readline(), b"one\n")
            received.set()
            self.assertEqual(proc.stderr.readline(), b"two\n")
            self.assertEqual(proc.wait(timeout=3), 0)

    def test_cancel(self):
        result = self.call("/cancel", mode="cancel")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertTrue(cancelled.wait(3))

    def test_interrupted(self):
        result = self.call("/cut", mode="stream")
        self.assertGreater(result.returncode, 0)
        self.assertIn(b"one", result.stderr)

    def test_media_and_streamed_tools(self):
        result = self.call("/media", mode="media")
        self.assertEqual(result.returncode, 0, result.stderr)

    def test_conversation(self):
        result = self.call("/conversation", mode="conversation")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(b"Moon", result.stderr)

    def test_chat(self):
        result = self.call(mode="chat")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("Earth".encode(), result.stderr)

    def test_retry(self):
        for retries, timeout, attempts in [("0", "4000", 1), ("1", "200", 1), ("1", "4000", 2)]:
            server.attempts = 0
            env = self.environment("/retry", "fake")
            env.update(OPENROUTER_RETRIES=retries, OPENROUTER_TIMEOUT_MS=timeout)
            result = subprocess.run([".blood/driver"], env=env, capture_output=True, timeout=5)
            self.assertEqual(server.attempts, attempts)
            self.assertEqual(result.returncode == 0, attempts == 2, result.stderr)

    def test_timeout(self):
        env = self.environment("/slow", "fake")
        env["OPENROUTER_TIMEOUT_MS"] = "100"
        result = subprocess.run([".blood/driver"], env=env, capture_output=True, timeout=1.5)
        self.assertGreater(result.returncode, 0, result.stderr)

    def test_untrusted_certificate(self):
        with tempfile.TemporaryDirectory() as tmp, ThreadingHTTPServer(("127.0.0.1", 0), Handler) as tls:
            cert, key = tmp + "/cert.pem", tmp + "/key.pem"
            subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes",
                            "-subj", "/CN=127.0.0.1", "-keyout", key, "-out", cert],
                           capture_output=True, check=True)
            context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
            context.load_cert_chain(cert, key)
            tls.socket = context.wrap_socket(tls.socket, server_side=True)
            threading.Thread(target=tls.serve_forever, daemon=True).start()
            env = self.environment("", "fake")
            env["OPENROUTER_BASE_URL"] = f"https://127.0.0.1:{tls.server_port}/api/v1"
            result = subprocess.run([".blood/driver"], env=env, capture_output=True, timeout=5)
            tls.shutdown()
            self.assertGreater(result.returncode, 0, result.stderr)

    def test_models(self):
        result = self.call()
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn(b"test/model", result.stderr)

    def test_errors(self):
        for path, key in [("/bad", "fake"), ("/mime", "fake"), ("/limit", "fake"),
                          ("/api/v1", "wrong"), ("/api/v1", "bad\nheader")]:
            with self.subTest(path=path):
                result = self.call(path, key)
                self.assertGreater(result.returncode, 0, result.stderr)


if __name__ == "__main__":
    received = threading.Event()
    cancelled = threading.Event()
    with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        unittest.main()
