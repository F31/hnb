#!/usr/bin/env python3
import json
import os
import pathlib
import subprocess
import sys
import tempfile
import threading
import unittest
from http.server import BaseHTTPRequestHandler, HTTPServer

SCRIPT = pathlib.Path(__file__).with_name("provider-manifest-bootstrap.py")


class FakePlatformAPI(BaseHTTPRequestHandler):
    manifests = {}
    posts = 0

    def log_message(self, *_args):
        pass

    def do_GET(self):
        provider_id = self.path.removeprefix("/v1/providers/").removesuffix("/manifest")
        manifest = self.manifests.get(provider_id)
        self.respond(200 if manifest else 404, manifest or {"error": "not_found"})

    def do_POST(self):
        FakePlatformAPI.posts += 1
        provider_id = self.path.removeprefix("/v1/providers/").removesuffix("/manifest")
        body = self.rfile.read(int(self.headers["Content-Length"]))
        self.manifests[provider_id] = {**json.loads(body), "conformanceLevel": "none"}
        self.respond(201, self.manifests[provider_id])

    def respond(self, status, body):
        payload = json.dumps(body).encode()
        self.send_response(status)
        self.send_header("Content-Type", "application/json")
        self.send_header("Content-Length", str(len(payload)))
        self.end_headers()
        self.wfile.write(payload)


class ProviderManifestBootstrapTest(unittest.TestCase):
    def setUp(self):
        FakePlatformAPI.manifests = {}
        FakePlatformAPI.posts = 0
        self.server = HTTPServer(("127.0.0.1", 0), FakePlatformAPI)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()
        self.api = f"http://127.0.0.1:{self.server.server_port}"
        self.temp = tempfile.TemporaryDirectory()
        self.dir = pathlib.Path(self.temp.name)
        (self.dir / "provider.json").write_text(json.dumps({
            "name": "Provider", "version": "0.1.0", "protocolVersion": "2.0.0",
            "capabilities": ["lifecycle"], "actions": ["import", "upgrade"],
        }))

    def tearDown(self):
        self.server.shutdown()
        self.server.server_close()
        self.temp.cleanup()

    def run_script(self, *extra):
        env = {**os.environ, "PLATFORM_API_TOKEN": "test-token"}
        return subprocess.run([sys.executable, str(SCRIPT), "--api", self.api,
                               "--manifest-dir", str(self.dir), *extra],
                              capture_output=True, text=True, env=env)

    def test_missing_apply(self):
        result = self.run_script()
        self.assertEqual(result.returncode, 1)
        self.assertIn("missing provider", result.stdout)
        result = self.run_script("--apply")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(FakePlatformAPI.manifests["provider"]["actions"], ["import", "upgrade"])
        result = self.run_script()
        self.assertEqual(result.returncode, 0)
        self.assertIn("ok provider", result.stdout)

    def test_conformance_requires_explicit_reset(self):
        FakePlatformAPI.manifests["provider"] = {"name": "Provider", "version": "0.1.0",
            "protocolVersion": "2.0.0", "capabilities": ["lifecycle"],
            "actions": ["import"], "conformanceLevel": "production_ready"}
        result = self.run_script("--apply")
        self.assertEqual(result.returncode, 3)
        self.assertEqual(FakePlatformAPI.posts, 0)
        result = self.run_script("--apply", "--allow-conformance-reset")
        self.assertEqual(result.returncode, 0, result.stderr)
        self.assertEqual(FakePlatformAPI.posts, 1)


if __name__ == "__main__":
    unittest.main()
