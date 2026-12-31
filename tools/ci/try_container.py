#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Runs the server in a container as server/container/compose.yaml describes it, for an office without internet: set-up,
a backup, a newer version, and the way back to the older one. See try_install.py, which does the same without one."""

import http.client
import os
import pathlib
import re
import ssl
import subprocess
import tempfile

import try_install as on
from try_install import must, step

IMAGE = "ghcr.io/obhijatra/obhijatra"


def main() -> None:
    on.allowed()
    at = on.own_address()
    with tempfile.TemporaryDirectory(ignore_cleanup_errors=True) as tmp:
        folder = pathlib.Path(tmp).resolve()
        step("Images of three versions are built")
        for version, program in on.build(folder).items():
            subprocess.run([on.ROOT / "tools/ci/image.sh", folder / version, f"{on.PROCESSOR}={program}"], check=True)
            subprocess.run(["docker", "build", "--quiet", "--build-arg", f"TARGETARCH={on.PROCESSOR}", "--tag", f"{IMAGE}:{version}", folder / version], check=True)

        # What a person changes in the file.
        office = folder / "office"
        office.mkdir()
        text = (on.ROOT / "server/container/compose.yaml").read_text("utf-8")
        changes = [("      OBHIJATRA_DOMAIN:", "      # OBHIJATRA_DOMAIN:"), ("      # OBHIJATRA_OFFICE: 192.168.1.10", f"      OBHIJATRA_OFFICE: {at}")]
        if on.has_web_port():
            changes.append(('"443:443"', f'"{at}:443:443"'))
        for old, new in changes:
            must(text.count(old) == 1, f"compose.yaml has no line {old}")
            text = text.replace(old, new)
        (office / "compose.yaml").write_text(text, "utf-8")
        (office / "backups").mkdir()
        subprocess.run(["sudo", "-n", "chown", "10001:10001", office / "backups"], check=True)

        def compose(version: str, *args: str, works: bool = True) -> str:
            (office / ".env").write_text(f"OBHIJATRA_VERSION={version}\n", "utf-8")
            print("$ docker compose", *args, flush=True)
            done = subprocess.run(["docker", "compose", "--project-directory", office, *args], stdin=subprocess.DEVNULL, stdout=subprocess.PIPE, stderr=subprocess.STDOUT,
                                  encoding="utf-8", timeout=300, check=False)
            print(done.stdout, flush=True)
            must((done.returncode == 0) == works, f"docker compose {' '.join(args)} ended with {done.returncode}")
            return done.stdout

        def status(version: str) -> str:
            command = ["docker", "compose", "--project-directory", str(office), "exec", "-T", "obhijatra", "/obhijatra", "status"]
            on.wait(lambda: subprocess.run(command, capture_output=True, check=False).returncode == 0)
            said = compose(version, "exec", "-T", "obhijatra", "/obhijatra", "status")
            must(f"Obhijatra {version} has been running" in said, f"version {version} should be running")
            return said

        def backups(kind: str) -> list[str]:
            return [f"/backups/{n}" for n in sorted(os.listdir(office / "backups")) if n.endswith(".zip") and kind in n]

        try:
            step("Start")
            compose("1.0.0", "up", "--detach")
            said = status("1.0.0")
            trust = on.office(at, said)

            class Site(on.Site):
                def connect(self) -> http.client.HTTPConnection:
                    return http.client.HTTPSConnection(at, 443, timeout=30, context=trust)

            code = re.search(r"code=(\S+)", compose("1.0.0", "logs"))
            must(code, "no set-up code in the log")
            site = Site()
            site.set_up(code[1])
            site.add("Before the update")
            before = {"Before the update"}
            one = compose("1.0.0", "ps", "--quiet").strip()
            rights = subprocess.run(["docker", "inspect", "--format", "{{.Config.User}} {{.HostConfig.ReadonlyRootfs}} {{.HostConfig.CapDrop}}", one], capture_output=True, text=True, check=True).stdout.strip()
            must(rights == "10001:10001 true [ALL]", f"the container may do more than it needs: {rights}")

            step("A backup, and a try of it")
            compose("1.0.0", "exec", "-T", "obhijatra", "/obhijatra", "backup")
            must(len(backups("")) == 1, "there is no backup")
            compose("1.0.0", "exec", "-T", "obhijatra", "/obhijatra", "restore", "--try", backups("")[0])

            step("A newer version, which changes the database")
            compose("1.1.0", "up", "--detach")
            status("1.1.0")
            on.holds(Site(), before)
            must(len(backups("before-update")) == 1, "the database was not copied before the update")
            site.sign_in()
            site.add("After the update")

            step("Back to the version before, with the backup from before the update")
            compose("1.1.0", "down")
            compose("1.0.0", "run", "--rm", "-T", "obhijatra", "restore", "--replace", backups("before-update")[0])
            compose("1.0.0", "up", "--detach")
            status("1.0.0")
            on.holds(Site(), before)

            step("Docker sees that it is well")
            on.wait(lambda: "(healthy)" in subprocess.run(["docker", "ps"], capture_output=True, text=True, check=True).stdout, 180)
        except BaseException:
            subprocess.run(["docker", "compose", "--project-directory", office, "logs", "--tail", "60"], check=False)
            raise
        finally:
            subprocess.run(["docker", "compose", "--project-directory", office, "down", "--volumes"], check=False)
            subprocess.run(["sudo", "-n", "rm", "-rf", office / "backups"], check=False)  # they belong to the server


if __name__ == "__main__":
    on.with_summary(main)
