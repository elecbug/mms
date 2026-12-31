"""Rehearse a stopped file-store copy with a temporary Go server and three guest clients."""

from contextlib import contextmanager
from http.cookiejar import CookieJar
import json
import os
from pathlib import Path
import shutil
import socket
import subprocess
import sys
from tempfile import TemporaryDirectory
import time
from urllib.error import URLError
from urllib.request import HTTPCookieProcessor, ProxyHandler, Request, build_opener


ROOT = Path(__file__).resolve().parents[1]


def check(condition, message):
    if not condition:
        raise RuntimeError(message)


def browser():
    return build_opener(ProxyHandler({}), HTTPCookieProcessor(CookieJar()))


def create(client, base, name):
    request = Request(base + "/api/auth/guest", json.dumps({"name": name}).encode(),
                      {"Content-Type": "application/json", "Origin": base, "X-MMS-Session": "none"})
    with client.open(request, timeout=5) as response:
        user = json.load(response)
        check(response.status == 200 and user["guest"] and user["name"] == name, "guest creation failed")


def observe(client, base, expected):
    with client.open(base + "/api/auth/session", timeout=5) as response:
        user = json.load(response)["user"]
        if expected is None:
            check(user is None, "a guest from another version of the file was present")
        else:
            check(user and user["guest"] and user["name"] == expected, "missing expected guest")


@contextmanager
def running(binary, address, path):
    # Use a fresh working directory and pass only this exercise's settings.
    env = {
        "ADDR": address, "MMS_DB_BACKEND": "file", "MMS_DB_PATH": str(path),
        "MMS_SIGNUP_MODE": "closed",
    }
    base = "http://" + address
    child = subprocess.Popen([binary], cwd=binary.parent, env=env)
    try:
        probe = browser()
        for _ in range(100):
            check(child.poll() is None, "server stopped before readiness")
            try:
                with probe.open(base + "/healthz", timeout=3) as response:
                    if response.status == 200 and response.read() == b"ok\n" and path.is_file():
                        break
            except (TimeoutError, URLError):
                pass
            time.sleep(0.05)
        else:
            raise RuntimeError("local readiness timeout")
        check(child.poll() is None, "server stopped during readiness")
        yield base
    finally:
        if child.poll() is None:
            child.terminate()
        try:
            code = child.wait(timeout=12)
        except subprocess.TimeoutExpired:
            child.kill()
            child.wait()
            raise
    check(code == 0, f"unclean server shutdown, exit {code}")


def exercise(directory):
    binary = directory / "mms"
    subprocess.run(
        ["go", "build", "-buildvcs=false", "-mod=readonly", "-o", binary, "./cmd/server"],
        cwd=ROOT, check=True,
        env=dict(os.environ, GOPROXY="off", GOTOOLCHAIN="local", GOWORK="off", GOFLAGS=""),
    )
    with socket.socket() as port:
        port.bind(("127.0.0.1", 0))
        address = f"127.0.0.1:{port.getsockname()[1]}"
    original = directory / "original.db"
    snapshot = directory / "snapshot.db"
    recovered = directory / "recovered.db"
    empty = directory / "new.db"
    early, late, branch = browser(), browser(), browser()

    with running(binary, address, original) as base:
        create(early, base, "EarlyCat")
        observe(early, base, "EarlyCat")

    # All database processes must have exited before copying or comparing files.
    saved = original.read_bytes()
    shutil.copyfile(original, snapshot)
    snapshot.chmod(0o400)
    check(saved and snapshot.read_bytes() == saved, "snapshot differs from source")
    print("PASS stopped source copied with the early guest")

    with running(binary, address, original) as base:
        observe(early, base, "EarlyCat")
        create(late, base, "LateCat")
        observe(late, base, "LateCat")

    with running(binary, address, empty) as base:
        observe(early, base, None)
        observe(late, base, None)
    print("PASS empty store is healthy and recognizes neither guest")

    shutil.copyfile(snapshot, recovered)
    recovered.chmod(0o600)
    check(recovered.read_bytes() == saved, "restore copy differs from snapshot")
    with running(binary, address, recovered) as base:
        observe(early, base, "EarlyCat")
        observe(late, base, None)
        create(branch, base, "CopyCat")
    with running(binary, address, recovered) as base:
        observe(early, base, "EarlyCat")
        observe(late, base, None)
        observe(branch, base, "CopyCat")
    print("PASS restored working copy has its own writes after restart")

    with running(binary, address, original) as base:
        observe(early, base, "EarlyCat")
        observe(late, base, "LateCat")
        observe(branch, base, None)
    check(snapshot.read_bytes() == saved, "snapshot changed after the rehearsal")
    print("PASS independent original and unchanged snapshot")


if __name__ == "__main__":
    if len(sys.argv) != 1:
        raise SystemExit("This exercise creates all its own files and accepts no paths.")
    with TemporaryDirectory(prefix="mms-recovery-") as tmp:
        exercise(Path(tmp).resolve())
