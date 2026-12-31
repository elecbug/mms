"""Serve only the documentation tools and the two public renderer modules."""

from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path


ROOT = Path(__file__).resolve().parents[2]
FILES = {
    "/layers.html": "docs/tools/layers.html",
    "/score.html": "docs/tools/score.html",
    "/web/avatar.js": "web/avatar.js",
    "/web/cat-catalog.js": "web/cat-catalog.js",
}


class Preview(BaseHTTPRequestHandler):
    def do_GET(self):
        path = self.path.partition("?")[0]
        if path not in FILES:
            self.send_error(404)
            return
        try:
            data = (ROOT / FILES[path]).read_bytes()
        except OSError:
            self.send_error(404)
            return
        mime = "text/javascript" if path.endswith(".js") else "text/html"
        self.send_response(200)
        self.send_header("Content-Type", f"{mime}; charset=utf-8")
        self.send_header("Content-Length", str(len(data)))
        self.send_header("Cache-Control", "no-store")
        self.send_header("X-Content-Type-Options", "nosniff")
        self.end_headers()
        self.wfile.write(data)


if __name__ == "__main__":
    with ThreadingHTTPServer(("127.0.0.1", 0), Preview) as server:
        base = f"http://127.0.0.1:{server.server_port}"
        for path in FILES:
            if path.endswith(".html"):
                print(base + path, flush=True)
        try:
            server.serve_forever()
        except KeyboardInterrupt:
            pass
