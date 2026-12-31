#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Installs the server on this computer as a person would, and tries what can happen to it afterwards.

It builds three versions from this folder: the present one, one that changes the database, and one that changes the
database and then does not start. With them it installs, updates, goes back, lives through a bad update, is killed,
stopped, taken away and installed again, and looks each time whether the server answers and its data is there.

It changes the computer: a service, a user, programs, open ports. So it runs only on GitHub's machines, which are
thrown away afterwards, or where OBHIJATRA_TRY_INSTALL=here says that this is wanted. It needs an administrator:
sudo without a password, or on Windows a window that was opened as administrator.
"""

import hashlib
import http.client
import http.server
import json
import os
import pathlib
import platform
import re
import shutil
import socket
import ssl
import subprocess
import sys
import tempfile
import threading
import time

ROOT = pathlib.Path(__file__).resolve().parents[2]
WINDOWS, MAC = os.name == "nt", sys.platform == "darwin"
SYSTEM = {"nt": "windows", "darwin": "darwin"}.get(os.name if WINDOWS else sys.platform, "linux")
PROCESSOR = {"x86_64": "amd64", "amd64": "amd64", "arm64": "arm64", "aarch64": "arm64"}[platform.machine().lower()]
END = ".exe" if WINDOWS else ""
PORT = 8123

if WINDOWS:
    PROGRAMS = pathlib.Path(os.environ["ProgramFiles"], "Obhijatra")
    HOME = pathlib.Path(os.environ["ProgramData"], "Obhijatra")
else:
    PROGRAMS = pathlib.Path("/usr/local/bin")
    HOME = pathlib.Path("/Library/Application Support/Obhijatra" if MAC else "/var/lib/obhijatra")
PROGRAM = PROGRAMS / f"obhijatra{END}"
PREVIOUS = PROGRAMS / f"obhijatra-previous{END}"

OWNER = {"email": "selina@example.org", "password": "seven words that nobody would ever guess"}

steps: list[str] = []


def step(text: str) -> None:
    steps.append(text)
    print(f"\n=== {text}", flush=True)


def must(true: object, text: str) -> None:
    if not true:
        raise SystemExit(f"::error::{text}")


def as_admin(args: list, env: dict | None = None) -> list:
    if WINDOWS:
        return args
    return ["sudo", "-n", "env", *(f"{k}={v}" for k, v in (env or {}).items()), *args]


def run(*args, admin: bool = True, works: bool | None = True, env: dict | None = None) -> str:
    """Runs a program and returns what it says. works is None if it does not matter whether it does."""
    args = [str(a) for a in args]
    print("$", " ".join(args), flush=True)
    done = subprocess.run(
        as_admin(args, env) if admin else args,
        env={**os.environ, **(env or {})},
        stdin=subprocess.DEVNULL,
        stdout=subprocess.PIPE,
        stderr=subprocess.STDOUT,
        encoding="utf-8",
        errors="replace",
        timeout=600,
        check=False,
    )
    print(done.stdout, flush=True)
    if works is not None and (done.returncode == 0) != works:
        logs()
        must(False, f"{' '.join(args)} ended with {done.returncode}")
    return done.stdout


def logs() -> None:
    """What the server and the system say, for whoever has to find out why."""
    if SYSTEM == "linux":
        subprocess.run(["sudo", "-n", "journalctl", "-u", "obhijatra", "-n", "60", "--no-pager"], check=False)
        subprocess.run(["systemctl", "status", "obhijatra", "--no-pager"], check=False)
        subprocess.run(["sudo", "-n", "ss", "--tcp", "--listening", "--numeric", "--processes"], check=False)  # who has a port
        subprocess.run(["sudo", "-n", "ss", "--tcp", "--all", "--numeric", "sport = :443"], check=False)
        return
    file = HOME / "log" / "obhijatra.log"
    print(f"--- {file}", flush=True)
    if WINDOWS:
        print(file.read_text("utf-8", "replace")[-6000:] if file.exists() else "there is none", flush=True)
        subprocess.run(["sc.exe", "queryex", "Obhijatra"], check=False)
    else:
        subprocess.run(["sudo", "-n", "tail", "-n", "60", str(file)], check=False)
        subprocess.run(["sudo", "-n", "launchctl", "print", "system/io.github.obhijatra.server"], check=False)


def build(folder: pathlib.Path) -> dict[str, pathlib.Path]:
    server = ROOT / "server"
    migrations = server / "internal/store/migrations"
    serve = server / "cmd/obhijatra/serve.go"
    text = serve.read_text("utf-8")
    anchor = "\tdefer s.Close()\n\t_ = s.Room()"
    must(text.count(anchor) == 1, "serve.go looks different now, so the version that does not start cannot be made")
    changes = {
        "1.0.0": {},
        "1.1.0": {migrations / "9001_try.sql": "CREATE TABLE try_one (id TEXT PRIMARY KEY);\n"},
        "1.2.0": {
            migrations / "9001_try.sql": "CREATE TABLE try_one (id TEXT PRIMARY KEY);\n",
            migrations / "9002_try.sql": "DROP TABLE try_one;\n",
            serve: text.replace(anchor, anchor + '\n\tif s != nil {\n\t\treturn errors.New("broken on purpose")\n\t}'),
        },
    }
    programs = {}
    for version, files in changes.items():
        replace = {}
        for n, (file, content) in enumerate(files.items()):
            own = folder / f"{version}-{n}{file.suffix}"
            own.write_text(content, "utf-8")
            replace[str(file)] = str(own)
        overlay = folder / f"{version}.json"
        overlay.write_text(json.dumps({"Replace": replace}), "utf-8")
        programs[version] = folder / f"download-{version}{END}"
        subprocess.run(
            ["go", "build", "-trimpath", "-overlay", overlay, "-o", programs[version],
             "-ldflags", f"-X github.com/obhijatra/obhijatra/server/internal/site.Version={version}", "./cmd/obhijatra"],
            cwd=server, env={**os.environ, "CGO_ENABLED": "0"}, check=True,
        )
    return programs


class Site:
    """The server as a browser on this computer sees it."""

    cookie = ""

    def connect(self) -> http.client.HTTPConnection:
        return http.client.HTTPConnection("127.0.0.1", PORT, timeout=30)

    def ask(self, what: str, body: object = None, expect: int = 200):
        method, path = what.split()
        c = self.connect()
        headers = {"X-Obhijatra": "1", "Cookie": self.cookie}
        if body is not None:
            headers["Content-Type"] = "application/json"
        c.request(method, path, None if body is None else json.dumps(body), headers)
        r = c.getresponse()
        text = r.read()
        must(r.status == expect, f"{what}: {r.status} {text[:300]!r}")
        if made := r.getheader("Set-Cookie"):
            self.cookie = made.split(";")[0]
        return json.loads(text) if text and r.getheader("Content-Type", "").startswith("application/json") else text

    def set_up(self, code: str) -> None:
        self.ask("POST /api/v1/setup", {**OWNER, "name": "Selina Parvin", "code": code, "organisation": "Try", "language": "en"})

    def sign_in(self) -> None:
        self.ask("POST /api/v1/login", OWNER)

    def add(self, project: str) -> None:
        self.ask("POST /api/v1/projects", {"name": project, "description": "", "colour": "blue"})

    def projects(self) -> set[str]:
        return {p["name"] for p in self.ask("GET /api/v1/projects")}


def processes() -> set[int]:
    if WINDOWS:
        out = subprocess.run(["tasklist", "/FI", "IMAGENAME eq obhijatra.exe", "/FO", "CSV", "/NH"], capture_output=True, text=True, check=True).stdout
        return {int(line.split('","')[1]) for line in out.splitlines() if line.startswith('"obhijatra')}
    out = subprocess.run(["pgrep", "-x", "obhijatra"], capture_output=True, text=True, check=False).stdout
    return {int(n) for n in out.split()}


def user_of(pid: int) -> str:
    if WINDOWS:
        return subprocess.run(
            ["powershell", "-NoProfile", "-Command", "(Get-CimInstance Win32_Service -Filter \"Name='Obhijatra'\").StartName"],
            capture_output=True, text=True, check=True).stdout.strip()
    return subprocess.run(["ps", "-o", "user=", "-p", str(pid)], capture_output=True, text=True, check=True).stdout.strip()


def is_there(path: pathlib.Path) -> bool:
    if WINDOWS:
        return path.exists()
    return subprocess.run(["sudo", "-n", "test", "-e", str(path)], check=False).returncode == 0


def backups(kind: str = "") -> list[str]:
    folder = str(HOME / "backups")
    names = os.listdir(folder) if WINDOWS else subprocess.run(["sudo", "-n", "ls", folder], capture_output=True, text=True, check=True).stdout.split("\n")
    return [n for n in names if n.endswith(".zip") and kind in n]


def runs(version: str, projects: set[str]) -> None:
    said = run(PROGRAM, "status")
    must(f"Obhijatra {version} has been running" in said, f"version {version} should be running")
    holds(Site(), projects)


def holds(site: Site, projects: set[str]) -> None:
    must(b"<title>" in site.ask("GET /"), "the website is not in the program")
    site.sign_in()
    must(site.projects() == projects, f"the projects are {site.projects()}, and should be {projects}")


class Shelf:
    """A place with releases, as on GitHub. Only the newest one counts."""

    def __init__(self, folder: pathlib.Path):
        folder.mkdir()
        self.folder = folder

        class Quiet(http.server.SimpleHTTPRequestHandler):
            def __init__(self, *args):
                super().__init__(*args, directory=str(folder))

            def log_message(self, *_):
                pass

        web = http.server.ThreadingHTTPServer(("127.0.0.1", 0), Quiet)
        threading.Thread(target=web.serve_forever, daemon=True).start()
        self.address = f"http://localhost:{web.server_port}"

    def put(self, version: str, program: pathlib.Path, damage: bool = False) -> None:
        name = f"obhijatra-{version}-{SYSTEM}-{PROCESSOR}{END}"
        content = program.read_bytes()
        about = {"name": name, "bytes": len(content), "sha256": hashlib.sha256(content).hexdigest()}
        if damage:
            content = content[:-1] + bytes([content[-1] ^ 1])
        (self.folder / name).write_bytes(content)
        (self.folder / "release.json").write_text(json.dumps({"version": version, "files": {f"{SYSTEM}-{PROCESSOR}": about}}), "utf-8")


def own_address() -> str:
    """The address of this computer in its own network. Nothing is sent."""
    with socket.socket(socket.AF_INET, socket.SOCK_DGRAM) as s:
        s.connect(("192.0.2.1", 9))
        return s.getsockname()[0]


def wait(what, seconds: int = 90):
    end = time.monotonic() + seconds
    while time.monotonic() < end:
        if result := what():
            return result
        time.sleep(1)
    logs()
    raise SystemExit("::error::waited too long")


def has_web_port() -> bool:
    """Some of GitHub's Linux computers have a program of their own at 127.0.0.2:443. It is not ours to end, and the port
    is free at the address of the computer itself."""
    listen = "import socket; socket.create_server(('', 443)).close()"
    return SYSTEM == "linux" and "Address already in use" in run(sys.executable, "-c", listen, works=None)


def web_port(at: str) -> str:
    """What to give --listen for the usual port of an office's server. It is ":443" unless one of GitHub's own programs
    has that port. Then the server has to say so, and to go on running as before."""

    def refused() -> None:
        said = run(PROGRAM, "install", "--yes", "--office", at, "--listen", ":443", works=False)
        must("another program on this computer has the port" in said and "runs as before" in said, "does not say that a port is taken")

    if has_web_port():
        refused()
        return f"{at}:443"
    # The Windows computers run a web server.
    if not WINDOWS or not os.environ.get("GITHUB_ACTIONS"):
        return ":443"

    def taken() -> list[int]:
        out = []
        for port in (80, 443):
            with socket.socket(socket.AF_INET, socket.SOCK_STREAM) as s:
                try:
                    s.bind(("0.0.0.0", port))
                except OSError:
                    out.append(port)
        return out

    for service in ("W3SVC", "http"):
        if taken():
            refused()
            run("net", "stop", service, "/y", works=None)
    if left := taken():
        run("netsh", "http", "show", "servicestate", works=None)
        must(False, f"another program still has {left}")
    return ":443"


def well() -> bool:
    return run(PROGRAM, "status", "--answering", works=None).strip() == ""


def office(at: str, said: str) -> ssl.SSLContext:
    """The certificate of an office without internet, on the usual ports, as a phone there meets it. The server has
    said its fingerprint. The result trusts it."""
    must(f"http://{at}" in said, "the page about the certificate is not named")
    c = http.client.HTTPConnection(at, 80, timeout=30)
    c.request("GET", "/obhijatra.crt")
    certificate = c.getresponse().read()
    must(hashlib.sha256(certificate).hexdigest() in re.sub(r"[^0-9a-f]", "", said.lower()), "that is not the certificate that was named")
    trust = ssl.create_default_context(cadata=ssl.DER_cert_to_PEM_cert(certificate))
    s = http.client.HTTPSConnection(at, 443, timeout=30, context=trust)
    s.request("GET", "/healthz")
    must(s.getresponse().status == 200, "no answer over https")
    # A phone that does not know the certificate is stopped.
    try:
        s = http.client.HTTPSConnection(at, 443, timeout=30)
        s.request("GET", "/healthz")
        must(False, "somebody who does not know the certificate got through")
    except ssl.SSLCertVerificationError:
        pass
    return trust


def allowed() -> None:
    must(os.environ.get("GITHUB_ACTIONS") == "true" or os.environ.get("OBHIJATRA_TRY_INSTALL") == "here",
         "this changes the computer that it runs on; see the text at the beginning of the file")


def main() -> None:
    allowed()
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as tmp:
        folder = pathlib.Path(tmp).resolve()
        step("Three versions are built")
        programs = build(folder)
        shelf = Shelf(folder / "shelf")
        update = {"OBHIJATRA_RELEASES": shelf.address}

        step("Another program has the port, so the server does not start, and then nobody starts it by itself")
        with socket.create_server(("127.0.0.1", PORT)):
            said = run(programs["1.0.0"], "install", "--yes", "--listen", f"127.0.0.1:{PORT}", works=False)
        must(f"has the port {PORT} already" in said, "wrong reason")
        time.sleep(8)  # Windows would do it after five seconds
        must(not processes(), "it runs, although nobody has started it")
        if WINDOWS:
            must("RESTART" in run("sc.exe", "qfailure", "Obhijatra"), "Windows would not start it again after a failure")

        step("Install")
        said = run(programs["1.0.0"], "install", "--yes", "--listen", f"127.0.0.1:{PORT}")
        code = re.search(r"Set-up code:\s+(\S+)", said)
        must(code, "no set-up code was shown")
        site = Site()
        site.set_up(code[1])
        site.add("Before the update")
        before = {"Before the update"}
        runs("1.0.0", before)
        who = user_of(min(processes()))
        steps.append(f"It runs as {who}")
        must(who not in ("root", "LocalSystem", "NT AUTHORITY\\SYSTEM", ""), f"the server runs as {who}")
        if not WINDOWS:
            for file in "keys/keys.json", "data/obhijatra.db":
                run("sudo", "-n", "-u", "nobody", "cat", HOME / file, works=False)
        else:
            rights = run("icacls", HOME / "keys")
            must("BUILTIN\\Users" not in rights and "Everyone" not in rights, "anybody can read the key file")

        step("A backup by hand, as administrator, and the server can still work with everything")
        run(PROGRAM, "backup")
        must(backups(), "there is no backup")
        runs("1.0.0", before)

        step("No newer version")
        shelf.put("1.0.0", programs["1.0.0"])
        must("there is no newer one" in run(PROGRAM, "update", "--yes", env=update), "it should have said so")

        step("A download that is damaged is refused")
        shelf.put("1.1.0", programs["1.1.0"], damage=True)
        must("not the file that the release describes" in run(PROGRAM, "update", "--yes", env=update, works=False), "wrong reason")
        runs("1.0.0", before)

        step("Update to a version that changes the database")
        shelf.put("1.1.0", programs["1.1.0"])
        run(PROGRAM, "update", "--yes", env=update)
        must(len(backups("before-update")) == 1, f"the backups are {backups()}")
        runs("1.1.0", before)
        site.sign_in()
        site.add("After the update")

        step("Go back to the version before")
        run(PROGRAM, "go-back", "--yes")
        runs("1.0.0", before)
        must(not is_there(PREVIOUS), "one cannot go back twice")

        step("Update again, and then to a version that does not start: everything goes back by itself")
        run(PROGRAM, "update", "--yes", env=update)
        site.sign_in()
        site.add("Second")
        after = before | {"Second"}
        shelf.put("1.2.0", programs["1.2.0"])
        said = run(PROGRAM, "update", "--yes", env=update, works=False)
        must("broken on purpose" in said and "runs as before, with its database" in said, "wrong reason")
        must("nothing was changed" not in said, "does not say that the database was put back, which signs everyone out")
        runs("1.1.0", after)
        must(is_there(PREVIOUS), "the way back to 1.0.0 is gone, although 1.1.0 is still the present version")

        step("Another folder for the data, with nothing in it, is refused")
        said = run(PROGRAM, "install", "--yes", "--data", HOME / "empty", works=False)
        must("would start empty" in said, "wrong reason")
        runs("1.1.0", after)

        step("The server is killed, and starts again by itself")
        old = processes()
        if WINDOWS:
            run("taskkill", "/F", "/IM", "obhijatra.exe")
        else:
            run("pkill", "-9", "-x", "obhijatra")
        wait(lambda: processes() and not processes() & old and well())
        runs("1.1.0", after)

        step("Stop and start")
        run(PROGRAM, "stop")
        must(not processes(), "it still runs")
        run(PROGRAM, "status", works=False)
        run(PROGRAM, "start")  # it waits until the server answers
        runs("1.1.0", after)
        if SYSTEM == "linux":
            must(run("systemctl", "is-enabled", "obhijatra", admin=False).strip() == "enabled", "it does not start with the computer")

        step("An office without internet")
        at = own_address()
        office(at, run(PROGRAM, "install", "--yes", "--office", at, "--listen", web_port(at)))

        step("Take it away, and the data stays")
        run(PROGRAM, "uninstall", "--yes")
        must(not processes(), "it still runs")
        must(not is_there(PROGRAM), "the program is still there")
        must(is_there(HOME / "data" / "obhijatra.db") and is_there(HOME / "keys" / "keys.json"), "the data is gone")

        step("Install again, with the data that is there")
        run(programs["1.1.0"], "install", "--yes", "--office=", "--listen", f"127.0.0.1:{PORT}")
        runs("1.1.0", after)
        run(PROGRAM, "uninstall", "--yes")

        if SYSTEM == "linux":
            with_postgres(programs, shelf, update)
            run(PROGRAM, "uninstall", "--yes")


def with_postgres(programs: dict[str, pathlib.Path], shelf: Shelf, update: dict) -> None:
    """The server may not empty a PostgreSQL database, so the way back leads into a new one."""

    def database(name: str) -> str:
        run("sudo", "-n", "-u", "postgres", "psql", "-v", "ON_ERROR_STOP=1", "-c", f"CREATE DATABASE {name} OWNER trying")
        return f"postgres://trying:trying@127.0.0.1:5432/{name}?sslmode=disable"

    step("With PostgreSQL, and a folder for the backups in new folders")
    run("systemctl", "start", "postgresql.service")
    run("sudo", "-n", "-u", "postgres", "psql", "-v", "ON_ERROR_STOP=1", "-c", "CREATE ROLE trying LOGIN PASSWORD 'trying'")
    said = run(programs["1.0.0"], "install", "--yes", "--database", database("try_first"), "--backups", "/srv/obhijatra-try/new/backups")
    site = Site()
    site.set_up(re.search(r"Set-up code:\s+(\S+)", said)[1])
    site.add("Kept in PostgreSQL")
    kept = {"Kept in PostgreSQL"}
    runs("1.0.0", kept)
    shelf.put("1.1.0", programs["1.1.0"])
    run(PROGRAM, "update", "--yes", env=update)
    runs("1.1.0", kept)

    step("Go back with PostgreSQL")
    must("go-back --database" in run(PROGRAM, "go-back", "--yes", works=False), "it does not say what to do")
    runs("1.1.0", kept)
    run(PROGRAM, "go-back", "--yes", "--database", database("try_second"))
    runs("1.0.0", kept)

    step("A version that does not start, with PostgreSQL: what it says brings the server back")
    shelf.put("1.2.0", programs["1.2.0"])
    must("go-back --database" in run(PROGRAM, "update", "--yes", env=update, works=False), "it does not say what to do")
    run(PROGRAM, "status", works=False)
    run(PROGRAM, "go-back", "--yes", "--database", database("try_third"))
    runs("1.0.0", kept)


def with_summary(what) -> None:
    try:
        what()
    finally:
        if summary := os.environ.get("GITHUB_STEP_SUMMARY"):
            with open(summary, "a", encoding="utf-8") as f:
                f.write(f"### {platform.platform()} ({PROCESSOR})\n\n" + "".join(f"- {s}\n" for s in steps))


if __name__ == "__main__":
    with_summary(main)
