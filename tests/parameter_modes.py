"""Run both shipped commands from CONFIG against a local media fixture."""
import json
import os
import secrets
import socket
import subprocess
import tempfile
import threading
import time
from contextlib import ExitStack
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from pathlib import Path
from urllib.request import Request, build_opener, ProxyHandler

client = build_opener(ProxyHandler({}))


class Origin(BaseHTTPRequestHandler):
    def do_POST(self):
        assert self.path == "/v/api/v1/stream"
        self.send_response(200)
        self.send_header("Content-Type", "application/json")
        self.end_headers()
        self.wfile.write(json.dumps({"url": source + "/clip"}).encode())

    def do_GET(self):
        assert self.path == "/clip" and self.headers["Range"] == "bytes=1-3"
        self.send_response(206)
        self.send_header("Content-Range", "bytes 1-3/5")
        self.send_header("Content-Length", "3")
        self.end_headers()
        if self.command == "GET":
            self.wfile.write(b"123")

    do_HEAD = do_GET


def address():
    with socket.socket() as s:
        s.bind(("127.0.0.1", 0))
        return "127.0.0.1:%d" % s.getsockname()[1]


def start(stack, name, cfg, addr, **env):
    path = work / (name + ".yaml")
    # JSON is a YAML subset. Both loaders should accept the same scalar types.
    path.write_text(json.dumps(cfg))
    exe = work / ("unified" if "services" in cfg else "proxy")
    proc = subprocess.Popen([exe], cwd=work, env=dict(os.environ, CONFIG=str(path), **env))

    def stop():
        proc.terminate()
        proc.wait(timeout=8)

    stack.callback(stop)
    host, port = addr.split(":")
    for _ in range(120):
        if proc.poll() is not None:
            raise RuntimeError(name + " failed to start")
        try:
            with socket.create_connection((host, int(port)), timeout=0.3):
                return
        except OSError:
            time.sleep(0.05)
    raise TimeoutError(name)


def check(mode):
    front, media = address(), address()
    while media == front:
        media = address()
    gateway = "http://" + media
    direct = mode in ("single", "split")
    common = dict(allowed_upstreams=[source.split("//")[1]])
    roots = [str(work)]
    with ExitStack() as stack:
        if mode == "unified":
            service = dict(common, type="fntv", token_key_file=str(key))
            cfg = dict(allow_http=True, media_public_base_url=gateway)
            start(stack, "unified-media", dict(cfg, role="media", listen=media,
                  services={"fntv": service}), media)
            proxy = dict(service, hosts=["fn.test"], target=source, allowed_strm_roots=roots)
            start(stack, "unified-proxy", dict(cfg, role="proxy", listen=front,
                  services={"fntv": proxy}), front)
        else:
            cfg = dict(common, stream_mode="redirect" if mode == "redirect" else "relay")
            if direct:
                cfg["media"] = dict(allow_http=True, public_base_url=gateway,
                                    listen=media, token_key_file=str(key))
            if mode == "split":
                start(stack, "media", dict(cfg, role="media"), media)
            cfg.update(role="all" if mode == "single" else "proxy", target=source,
                       allowed_strm_roots=roots, delivery_mode="direct" if direct else "proxy")
            start(stack, mode, cfg, front, FNTV_LISTEN=front)

        base = "http://" + front
        with client.open(Request(base + "/v/api/v1/stream", data=b"{}",
                                 headers={"Host": "fn.test"}), timeout=5) as response:
            url = json.load(response)["url"]
        if url.startswith("/"):
            url = base + url
        expected = {"redirect": source, "relay": base}.get(mode, gateway)
        assert url.startswith(expected + "/"), mode
        for method in ("GET", "HEAD"):
            req = Request(url, method=method, headers={"Range": "bytes=1-3"})
            with client.open(req, timeout=5) as r:
                assert r.status == 206 and r.headers["Content-Range"] == "bytes 1-3/5"
                assert r.read() == (b"123" if method == "GET" else b"")
    print(mode, "OK")


if __name__ == "__main__":
    with tempfile.TemporaryDirectory() as tmp, ThreadingHTTPServer(("127.0.0.1", 0), Origin) as server:
        work = Path(tmp)
        source = "http://127.0.0.1:%d" % server.server_port
        threading.Thread(target=server.serve_forever, daemon=True).start()
        key = work / "test.key"
        key.write_text(secrets.token_hex(32))
        key.chmod(0o600)
        for name, package in [("proxy", "./cmd"), ("unified", "./cmd/unified")]:
            subprocess.run(["go", "build", "-o", work / name, package], check=True)
        for mode in ("redirect", "relay", "single", "split", "unified"):
            check(mode)
        server.shutdown()
