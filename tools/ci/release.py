#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Makes the files of a release of the server: the program for each kind of computer, release.json, which "obhijatra
update" reads, the checksums, and the text of the page on GitHub. It publishes nothing.

  release.py newest                     the newest version in CHANGES.md
  release.py check <version>            may it be released, as far as CHANGES.md tells?
  release.py make <version> <folder>    into a folder that is not there yet; the text goes beside it, as notes.md
  release.py sums <folder>              SHA256SUMS, when everything is in the folder
  release.py try <version> <folder>     starts the program for this computer and asks it for its website

The website must have been built before "make" (npm run build in web/), because it is inside the program.
"""

import hashlib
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
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parents[2]
SERVER = ROOT / "server"
REPOSITORY = "https://github.com/obhijatra/obhijatra"
# Those on which tools/ci/try_install.py really installs it (.github/workflows/server-web.yml).
COMPUTERS = {
    "linux-amd64": "Linux on a PC, laptop or rented server",
    "linux-arm64": "Linux on a Raspberry Pi 3, 4 or 5 (64-bit)",
    "windows-amd64": "Windows 10 or 11, Windows Server",
    "darwin-arm64": "Mac with an Apple processor (M1 or newer)",
}


def newest(text: str | None = None) -> tuple[str, str, str]:
    """The newest version in CHANGES.md, its date if it has one, and what is new in it."""
    if text is None:
        text = (SERVER / "internal/changes/CHANGES.md").read_text("utf-8")
    first = re.search(r"^## .*$", text, re.MULTILINE)
    if not first:
        raise SystemExit("CHANGES.md names no version")
    entry = re.compile(r"## (\d+\.\d+\.\d+)(?:, (\d{1,2} [A-Z][a-z]+ \d{4}))?\n(.*?)(?=^## |\Z)", re.MULTILINE | re.DOTALL).match(text, first.start())
    if not entry:
        raise SystemExit(f'CHANGES.md begins with the line "{first[0]}", which should look like "## 1.2.0, 5 March 2027"')
    if not entry[3].strip():
        raise SystemExit("CHANGES.md has to begin with a version and with what is new in it")
    return entry[1], entry[2] or "", entry[3].strip()


def check(version: str, text: str | None = None) -> None:
    found, date, _ = newest(text)
    if found != version:
        raise SystemExit(f"the newest version in CHANGES.md is {found}, not {version}")
    if not date:
        raise SystemExit(f'the line "## {version}" in CHANGES.md needs the day of the release, as in "## {version}, 5 March 2027"')


def verify(file: str) -> str:
    """The command that shows that a file was made from main, by the workflow for releases and nothing else."""
    return (f"gh attestation verify {file} --repo obhijatra/obhijatra "
            "--signer-workflow obhijatra/obhijatra/.github/workflows/release.yml --source-ref refs/heads/main")


def notes(version: str, new: str, files: dict) -> str:
    table = "\n".join(f"| {COMPUTERS[c]} | `{f['name']}` | {f['bytes'] / 1e6:.0f} MB |" for c, f in files.items())
    at = f"{REPOSITORY}/blob/server-v{version}"
    return f"""**Not yet independently audited.** Nobody from outside the project has checked how safe Obhijatra is. [What it does not protect against]({at}/docs/security/limits.md)

{new}

## Which file

| Your computer | File | Size |
|---|---|---|
{table}

**A server that is installed already:** `sudo obhijatra update`; on Windows `obhijatra update`, in a window that was opened as administrator. It copies the database first, and goes back by itself if the new version does not start (only a PostgreSQL database that was changed already needs [a step by hand]({at}/server/README.md#installing-it-for-good)).

**A new server,** with every step and pictures: [in a small office]({at}/docs/guides/small-office.md), or [on a rented computer]({at}/docs/guides/rented-server.md). In short:

- Linux: open a terminal in the folder with the file.

  ```bash
  chmod +x {files["linux-amd64"]["name"]}
  sudo ./{files["linux-amd64"]["name"]} install
  ```

  On a Raspberry Pi the file is `{files["linux-arm64"]["name"]}`.
- Mac: the same with `{files["darwin-arm64"]["name"]}`. macOS stops it the first time: open System Settings, Privacy & Security, press **Open Anyway** ([Apple explains it](https://support.apple.com/en-us/102445)), and type the last line again.
- Windows: click on `{files["windows-amd64"]["name"]}` twice. Windows warns first: press **More info**, then **Run anyway**.
- [In a container]({at}/server/README.md#in-a-container): with `compose.yaml`.

## Is the file the real one?

GitHub has signed for each file here, except `SHA256SUMS`, from which source text it was made. [GitHub's command line](https://cli.github.com) checks that (once before: `gh auth login`):

```bash
{verify("<file>")}
```

`SHA256SUMS` only shows that a file arrived whole: `sha256sum --check --ignore-missing SHA256SUMS`, on Windows `Get-FileHash <file>`. Whoever could exchange a file here could exchange that list too.

The programs carry no paid signature of Microsoft or Apple yet, so Windows and macOS warn before they open them.

`obhijatra-{version}-contents.cdx.json` lists every library of others inside, with its version and licence. Obhijatra itself is free for personal and noncommercial use; commercial use needs a licence.
"""


def sha256(file: pathlib.Path) -> str:
    with file.open("rb") as f:
        return hashlib.file_digest(f, "sha256").hexdigest()


def make(version: str, folder: pathlib.Path) -> None:
    found, _, new = newest()
    if found != version:
        raise SystemExit(f"the newest version in CHANGES.md is {found}, not {version}")
    if not (SERVER / "internal/webui/dist/index.html").is_file():
        raise SystemExit("the website is not built yet: npm run build in web/")
    folder.mkdir()
    files = {}
    for computer in COMPUTERS:
        system, processor = computer.split("-")
        file = folder / f"obhijatra-{version}-{computer}{'.exe' if system == 'windows' else ''}"
        subprocess.run(
            ["go", "build", "-trimpath", "-o", file, "-ldflags",
             f"-s -w -X github.com/obhijatra/obhijatra/server/internal/site.Version={version}", "./cmd/obhijatra"],
            cwd=SERVER, env={**os.environ, "CGO_ENABLED": "0", "GOOS": system, "GOARCH": processor}, check=True)
        files[computer] = {"name": file.name, "bytes": file.stat().st_size, "sha256": sha256(file)}
        print(f"{file.name}: {file.stat().st_size:,} bytes", flush=True)
    (folder / "release.json").write_text(json.dumps({"version": version, "files": files}, indent=1) + "\n", "utf-8", newline="\n")
    shutil.copy(SERVER / "container/compose.yaml", folder)
    (folder.parent / "notes.md").write_text(notes(version, new, files), "utf-8", newline="\n")


def sums(folder: pathlib.Path) -> None:
    files = sorted(f for f in folder.iterdir() if f.name != "SHA256SUMS")
    (folder / "SHA256SUMS").write_text("".join(f"{sha256(f)}  {f.name}\n" for f in files), "utf-8", newline="\n")


def try_it(version: str, folder: pathlib.Path) -> None:
    """The program for this computer, as somebody who has just fetched it would use it."""
    system = {"Linux": "linux", "Darwin": "darwin", "Windows": "windows"}[platform.system()]
    computer = f"{system}-{'arm64' if platform.machine().lower() in ('arm64', 'aarch64') else 'amd64'}"
    said = json.loads((folder / "release.json").read_text("utf-8"))
    file = folder / said["files"][computer]["name"]
    if (said["version"], said["files"][computer]["sha256"]) != (version, sha256(file)):
        raise SystemExit("release.json describes another program")
    file.chmod(0o755)  # GitHub's parcels between two jobs do not keep this right
    answer = subprocess.run([file, "version"], capture_output=True, text=True, check=True).stdout
    if version not in answer.split():
        raise SystemExit(f"the program says that it is {answer!r}")
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as data:
        at = "127.0.0.1:18080"
        server = subprocess.Popen([file, "serve", "--data", f"{data}/data", "--keys", f"{data}/keys/keys.json", "--listen", at])
        try:
            for _ in range(60):
                try:
                    page = urllib.request.urlopen(f"http://{at}/", timeout=5).read()
                    break
                except OSError:
                    if server.poll() is not None:
                        raise SystemExit(f"the program ended with {server.returncode}") from None
                    time.sleep(1)
            else:
                raise SystemExit("the program does not answer")
        finally:
            server.terminate()
            server.wait(60)
    if b"<title>" not in page:
        raise SystemExit("the website is not in the program")
    print(f"{file.name} starts here and shows its website")


def main() -> None:
    what, *rest = sys.argv[1:] or [""]
    if what == "newest" and not rest:
        return print(newest()[0])
    if what == "sums" and len(rest) == 1:
        return sums(pathlib.Path(rest[0]))
    if (what, len(rest)) not in {("check", 1), ("make", 2), ("try", 2)} or not re.fullmatch(r"\d+\.\d+\.\d+", rest[0]):
        raise SystemExit(__doc__)
    if what == "check":
        check(rest[0])
    else:
        {"make": make, "try": try_it}[what](rest[0], pathlib.Path(rest[1]).resolve())


if __name__ == "__main__":
    main()
