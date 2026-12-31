#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""How fast is a server with very many records on a small computer?

  measure.py <name> <records> <processors> <memory in MB> <phones> <summary.md>

Fills a server with invented records, gives it only so many processors and so much memory (systemd sees to that, and
the pages of files that Linux keeps in memory count as well), and asks it for what the website asks for. Then many
phones send at once, over real encrypted packages. The phones run on the same computer, on the other processors.
With OBHIJATRA_DATABASE the records are in PostgreSQL, which is not held to these limits.
"""

import http.client
import json
import os
import pathlib
import platform
import re
import shutil
import subprocess
import sys
import tempfile
import time

SERVER = pathlib.Path(__file__).resolve().parents[2] / "server"
PORT = 18081
UNIT = "obhijatra-measured"
CONFINED = "GITHUB_ACTIONS" in os.environ  # elsewhere the server runs without limits, to try this program itself
TIMES = 9  # how often each page is asked for again


def median(values: list[float]) -> float:
    return sorted(values)[len(values) // 2]


def took(seconds: float) -> str:
    return f"{seconds * 1000:.0f} ms" if seconds < 1 else f"{seconds:.1f} s" if seconds < 120 else f"{seconds / 60:.0f} min"


def size(folder: pathlib.Path) -> int:
    return sum(f.stat().st_size for f in folder.rglob("*") if f.is_file())


def model() -> str:
    said = subprocess.run(["lscpu"], capture_output=True, text=True, check=False, env={**os.environ, "LC_ALL": "C"}).stdout
    found = re.search(r"^Model name:\s+(.+)$", said, re.MULTILINE)
    return found[1] if found else "unknown processor"


class Server:
    def __init__(self, program: pathlib.Path, folder: pathlib.Path, processors: int, memory: int):
        self.args = [str(program), "serve", "--listen", f"127.0.0.1:{PORT}", "--data", str(folder / "data"),
                     "--keys", str(folder / "keys/keys.json"), "--backups", str(folder / "backups")]
        self.kept = {k: v for k, v in os.environ.items() if k == "OBHIJATRA_DATABASE"}
        self.limits = ["-p", f"AllowedCPUs=0-{processors - 1}", "-p", f"MemoryMax={memory}M", "-p", "MemorySwapMax=0"]
        self.process, self.cookie = None, ""

    def start(self) -> float:
        """Seconds until it answers, with none of its files in memory yet."""
        if CONFINED:
            subprocess.run(["sudo", "sh", "-c", "sync; echo 3 > /proc/sys/vm/drop_caches"], check=True)
            given = [f"--setenv={k}={v}" for k, v in self.kept.items()]
            begun = time.monotonic()
            subprocess.run(["sudo", "systemd-run", "--quiet", f"--unit={UNIT}", f"--uid={os.getuid()}", *self.limits, *given, *self.args], check=True)
        else:
            begun = time.monotonic()
            self.process = subprocess.Popen(self.args, stderr=subprocess.DEVNULL)
        while time.monotonic() - begun < 600 and (CONFINED or self.process.poll() is None):
            try:
                c = http.client.HTTPConnection("127.0.0.1", PORT, timeout=60)
                c.request("GET", "/healthz")
                if c.getresponse().status == 200:
                    return time.monotonic() - begun
            except OSError:
                time.sleep(0.01)
        raise SystemExit("the server does not answer")

    def stop(self) -> None:
        if CONFINED:
            subprocess.run(["sudo", "systemctl", "stop", UNIT], check=True)
        else:
            self.process.terminate()
            self.process.wait(120)

    def show(self, name: str) -> str:
        return subprocess.run(["systemctl", "show", UNIT, "-p", name, "--value"], check=True, capture_output=True, text=True).stdout.strip()

    def memory(self) -> tuple[int, int]:
        """What the program itself holds now, and the most that it ever held, in bytes."""
        pid = self.show("MainPID") if CONFINED else self.process.pid
        said = pathlib.Path(f"/proc/{pid}/status").read_text()
        return tuple(int(re.search(rf"^{name}:\s+(\d+) kB", said, re.MULTILINE)[1]) * 1024 for name in ("VmRSS", "VmHWM"))

    def ask(self, method: str, path: str, body: object = None) -> tuple[float, bytes]:
        c = http.client.HTTPConnection("127.0.0.1", PORT, timeout=900)
        begun = time.monotonic()
        c.request(method, path, None if body is None else json.dumps(body),
                  {"X-Obhijatra": "1", "Cookie": self.cookie, "Content-Type": "application/json"})
        r = c.getresponse()
        text = r.read()
        seconds = time.monotonic() - begun
        if r.status != 200:
            raise SystemExit(f"{method} {path}: {r.status} {text[:300]!r}")
        if made := r.getheader("Set-Cookie"):
            self.cookie = made.split(";")[0]
        return seconds, text


def pages(project: str, form: str) -> dict[str, tuple[str, str, object]]:
    query, summary = f"/api/v1/forms/{form}/submissions/query", f"/api/v1/forms/{form}/submissions/summary"
    shown = ["district", "village", "name", "home/water", "money/income"]
    table = {"records": {}, "fields": shown, "sort": "@received", "desc": True, "limit": 100, "count": True}
    poor = {"all": [{"field": "district", "op": "eq", "value": "sylhet"}, {"field": "money/income", "op": "lt", "value": "5000"}]}
    return {
        "What waits, on the overview": ("GET", "/api/v1/waiting", None),
        "Table of records, the first 100": ("POST", query, table),
        "Table, only one district and a low income": ("POST", query, {**table, "records": {"where": poor}}),
        "Table, sorted by an answer": ("POST", query, {**table, "sort": "money/income"}),
        "Table, a name searched for": ("POST", query, {**table, "records": {"search": "Visit 4711"}}),
        "Charts: records by day, person and state": ("POST", summary, {"records": {}, "time_zone": "Asia/Dhaka"}),
        "Charts of six questions": ("POST", summary, {"records": {}, "time_zone": "Asia/Dhaka", "questions": [
            "district", "home/roof", "home/water", "money/income", "money/crops", "home/rooms"]}),
        "Map": ("POST", f"/api/v1/forms/{form}/submissions/points", {"records": {}, "question": "place"}),
    }


def go(step: str, folder: pathlib.Path, *before: str, **more: object) -> None:
    """Runs a step of server/internal/measure; `before` is a command that starts it."""
    env = {**os.environ, "OBHIJATRA_MEASURE": str(folder), "OBHIJATRA_MEASURE_STEP": step, **{f"OBHIJATRA_MEASURE_{k}": str(v) for k, v in more.items()}}
    subprocess.run([*before, "go", "test", "-v", "-count=1", "-timeout=150m", "-run=^TestMeasure$", "./internal/measure"], cwd=SERVER, env=env, check=True)


def main() -> None:
    name, records, processors, memory, phones, summary = sys.argv[1], *map(int, sys.argv[2:6]), pathlib.Path(sys.argv[6])
    folder = pathlib.Path(tempfile.mkdtemp(prefix="measure"))
    lines, server = [], None

    def tell(what: str, value: str) -> None:
        lines.append(f"| {what} | {value} |")
        print(f"{what}: {value}", flush=True)

    try:
        program = folder / "obhijatra"
        subprocess.run(["go", "build", "-trimpath", "-ldflags=-s -w", "-o", program, "./cmd/obhijatra"], cwd=SERVER, check=True, env={**os.environ, "CGO_ENABLED": "0"})
        go("fill", folder, RECORDS=records, PHONES=phones)
        filled = json.loads((folder / "filled.json").read_text())
        if "OBHIJATRA_DATABASE" in os.environ:
            asked = "SELECT pg_database_size(current_database())"
            room = int(subprocess.run(["psql", os.environ["OBHIJATRA_DATABASE"], "-Atc", asked], check=True, capture_output=True, text=True).stdout)
        else:
            room = size(folder / "data")
        tell("Room on the disk", f"{room / 1e6:,.0f} MB, {room / records / 1000:.1f} kB for each record")
        server = Server(program, folder, processors, memory)
        tell("From start to the first answer", took(server.start()))
        tell("Memory after the start", f"{server.memory()[0] / 1e6:.0f} MB")
        server.ask("POST", "/api/v1/login", {"email": "selina.parvin@example.org", "password": "correct horse battery"})
        first = json.loads(server.ask("POST", f"/api/v1/forms/{filled['form']}/submissions/query", {"records": {}, "limit": 100})[1])
        for what, (method, path, body) in pages(filled["project"], filled["form"]).items():
            once, _ = server.ask(method, path, body)
            again = [server.ask(method, path, body)[0] for _ in range(TIMES)]
            tell(what, f"{took(median(again))} (first time {took(once)})")
        cursor, through = first["cursor"], []
        for _ in range(20):
            seconds, text = server.ask("POST", f"/api/v1/forms/{filled['form']}/submissions/query", {"records": {}, "limit": 100, "cursor": cursor})
            cursor = json.loads(text)["cursor"]
            through.append(seconds)
        tell("Table, the next 100", took(median(through)))
        one = [server.ask("GET", f"/api/v1/submissions/{r['id']}")[0] for r in first["rows"][:20]]
        tell("One record with its history", took(median(one)))
        tell("Memory after all these pages", "{:.0f} MB, at most {:.0f} MB".format(*(m / 1e6 for m in server.memory())))
        path = f"/api/v1/forms/{filled['form']}/exports"
        asked = json.loads(server.ask("POST", path, {"format": "csv", "records": {}, "headers": "names", "values": "names", "system": True})[1])
        seconds, table = server.ask("GET", f"{path}/{asked['id']}")
        tell("Export of everything as CSV", f"{took(seconds)}, {len(table) / 1e6:,.0f} MB")
        del table
        each = max(1, 2000 // phones)
        others = ["taskset", "-c", f"{processors}-{os.cpu_count() - 1}"] if CONFINED else []  # not those of the server
        go("send", folder, *others, SERVER=f"http://127.0.0.1:{PORT}", EACH=each)
        sent = json.loads((folder / "sent.json").read_text())
        tell(f"{phones} phones send {each} records each at once",
             f"{sent['records'] / sent['seconds']:.0f} records a second; half have their receipt in {took(sent['half'])}, 95 of 100 in {took(sent['most'])}")
        begun = time.monotonic()
        subprocess.run([program, "backup", "--new-code", *server.args[4:]], check=True, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
        made = size(folder / "backups")
        tell("Backup while the server runs (made without the limits)", f"{took(time.monotonic() - begun)}, {made / 1e6:,.0f} MB")
        tell("Most memory of the program", f"{server.memory()[1] / 1e6:.0f} MB")
        tell("Written into the database by the test, without phones", f"{records / filled['seconds']:.0f} records a second")
    finally:
        if server:
            server.stop()
        machine = f"{model()}, {platform.machine()}, {os.cpu_count()} processors"
        head = f"{processors} processor{'s' * (processors > 1)} and {memory} MB for the server" if CONFINED else "no limits"
        if "OBHIJATRA_DATABASE" in os.environ:
            head += "; the records are in PostgreSQL on the same computer, which has no limits"
        text = f"### {name}: {records:,} records\n\nComputer: {machine}; {head}.\n\n| What | Result |\n|---|---|\n" + "\n".join(lines) + "\n\n"
        with summary.open("a", encoding="utf-8") as f:
            f.write(text)
        shutil.rmtree(folder, ignore_errors=True)


if __name__ == "__main__":
    main()
