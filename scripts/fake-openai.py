#!/usr/bin/env python3
"""A stand-in for an OpenAI-compatible server (stdlib only), for trying the ai binding offline.
Usage: fake-openai.py PORT   (requires Authorization: Bearer fake-key; echoes the prompt)"""
import json, sys
from http.server import BaseHTTPRequestHandler, HTTPServer

class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_POST(self):
        if self.headers.get("Authorization") != "Bearer fake-key":
            self.send_response(401); self.end_headers(); return
        body = json.loads(self.rfile.read(int(self.headers["Content-Length"])))
        if self.path == "/v1/chat/completions":
            text = "echo(" + body["model"] + "): " + body["messages"][-1]["content"]
            if body.get("stream"):
                self.send_response(200); self.send_header("Content-Type", "text/event-stream"); self.end_headers()
                for w in text.split(" "):
                    self.wfile.write(("data: " + json.dumps({"choices": [{"delta": {"content": w + " "}}]}) + "\n\n").encode()); self.wfile.flush()
                self.wfile.write(b"data: [DONE]\n\n"); return
            out = {"choices": [{"message": {"content": text}}], "usage": {"total_tokens": len(text.split())}}
        elif self.path == "/v1/embeddings":
            inp = body["input"] if isinstance(body["input"], list) else [body["input"]]
            out = {"data": [{"embedding": [len(s) / 10, 0.5, 0.25]} for s in inp]}
        else:
            self.send_response(404); self.end_headers(); return
        b = json.dumps(out).encode()
        self.send_response(200); self.send_header("Content-Type", "application/json"); self.send_header("Content-Length", str(len(b))); self.end_headers(); self.wfile.write(b)

HTTPServer(("127.0.0.1", int(sys.argv[1])), H).serve_forever()
