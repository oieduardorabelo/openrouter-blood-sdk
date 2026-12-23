"""Run after blood build demo.main -o .blood/demo."""
import json
import os
import subprocess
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
                    "messages": [{"role": "user", "content": "Say hello in Portuguese."}]}
        if (self.path != "/api/v1/chat/completions" or
                self.headers.get("Content-Type") != "application/json" or
                self.headers.get("Authorization") != "Bearer fake" or payload != expected):
            return self.reply(b"{}", 400)
        self.reply(json.dumps({
            "id": "gen", "model": "test/model",
            "choices": [{"index": 0, "finish_reason": "stop",
                         "message": {"role": "assistant", "content": "Olá"}}],
            "usage": {"prompt_tokens": 5, "completion_tokens": 1, "total_tokens": 6, "cost": 0.01}
        }).encode())

    def do_GET(self):
        if self.headers.get("Authorization") != "Bearer fake":
            return self.reply(b"{}", 401)
        if self.path == "/api/v1/models?limit=5":
            return self.reply(json.dumps({"data": [{"id": "test/model", "name": "A",
                                                   "extra": "x" * 150000}]}).encode())
        if self.path.startswith("/bad/"):
            return self.reply(b"invalid")
        if self.path.startswith("/mime/"):
            return self.reply(b"{}", mime="text/html")
        self.reply(b'{"error":{"message":"limit"}}', 429)


class SDK(unittest.TestCase):
    def call(self, path="/api/v1", key="fake", mode="models"):
        env = dict(os.environ, OPENROUTER_API_KEY=key, OPENROUTER_MODEL="test/model",
                   OPENROUTER_BASE_URL=f"http://127.0.0.1:{server.server_port}{path}")
        return subprocess.run([".blood/demo", mode], env=env, capture_output=True, timeout=5)

    def test_chat(self):
        result = self.call(mode="chat")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertIn("Olá".encode(), result.stderr)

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
    with ThreadingHTTPServer(("127.0.0.1", 0), Handler) as server:
        threading.Thread(target=server.serve_forever, daemon=True).start()
        unittest.main()
