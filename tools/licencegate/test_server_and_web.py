# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Tests of the licence gate for the server and the website, with invented packages."""

import datetime
import hashlib
import json
import pathlib
import re
import sys
import tempfile
import unittest
import zipfile

import yaml

HERE = pathlib.Path(__file__).resolve().parent
ROOT = HERE.parent.parent
sys.path.insert(0, str(HERE))
import server_and_web as gate  # noqa: E402
from licence_texts import recognise  # noqa: E402
from licencegate import PASSING, Policy  # noqa: E402

DATA = yaml.safe_load((ROOT / "licensing/policy.yaml").read_text(encoding="utf-8"))
POLICY = Policy(DATA, yaml.safe_load((ROOT / "licensing/exceptions.yaml").read_text(encoding="utf-8")))
TEXTS = {file.stem: file.read_text(encoding="utf-8") for file in (HERE / "fixtures/texts").iterdir()}
MIT = TEXTS["MIT"]
NOTHING = gate.Reviewed({}, "")
RULE = "=" * 80
WASM = '"AGFzbQEAAAABBgFg"'
# Kept apart from the invented holders below, which would otherwise look like real notices to tools/snippetcheck.
MARK, RESERVED = "Copyright (c)", "All rights " + "reserved."


def sha256(text):
    return hashlib.sha256(text.encode()).hexdigest()


class Recognise(unittest.TestCase):
    def test_known_texts(self):
        for name in ("MIT", "BSD-2-Clause", "BSD-3-Clause"):
            self.assertEqual(recognise(TEXTS[name]), name)
        notices = (ROOT / "THIRD-PARTY-NOTICES.txt").read_text(encoding="utf-8")
        self.assertIsNone(recognise(notices))
        mozilla = re.search(r"^Mozilla Public Licen[s]e.*?(?=\n={80}\n)", notices, re.MULTILINE | re.DOTALL).group(0)
        self.assertEqual(recognise(mozilla), "MPL-2.0")

    def test_layout_title_and_holder_do_not_matter(self):
        body = MIT.split("\n\n", 2)[2]
        for text in (body, "(The MIT License)\n\n" + body.replace("\n", "\r\n   "),
                     MIT.replace("<copyright holders>", "A <a@b.example>"), body.replace('"', "'")):
            self.assertEqual(recognise(text), "MIT")
        named = TEXTS["BSD-3-Clause"].replace("Neither the name of the copyright holder", "Neither the name of Example Inc.")
        self.assertEqual(recognise(named), "BSD-3-Clause")

    def test_any_added_limit_makes_it_another_licence(self):
        for name in ("JSON", "BSD-4-Clause"):
            self.assertIsNone(recognise(TEXTS[name]), name)
        for limit in ("Not for commercial purposes.", "Use in production needs a paid licence.", "Commons Clause applies.",
                      "Parts are under a GNU licence."):
            self.assertIsNone(recognise(MIT + "\n" + limit), limit)
            self.assertIsNone(recognise(limit + "\n" + MIT), limit)
        for holder in ("A. Only in schools.", "A. For schools.", "A, unless you sell it"):
            self.assertIsNone(recognise(MIT.replace("<copyright holders>", holder)), holder)
        hidden = TEXTS["BSD-3-Clause"].replace("name of the copyright holder", "name of A, not for use in B")
        self.assertIsNone(recognise(hidden))
        self.assertIsNone(recognise(TEXTS["BSD-3-Clause"].replace("name of the copyright holder", "name of A, 禁止商业使用")))
        self.assertIsNone(recognise("Do as you like."))

    def test_a_limit_in_any_script_makes_it_another_licence(self):
        for limit in ("禁止商业使用。", "Коммерческое использование запрещено.", "বাণিজ্যিক ব্যবহার নিষিদ্ধ।", "يمنع الاستخدام التجاري"):
            self.assertIsNone(recognise(MIT + "\n" + limit), limit)
            self.assertIsNone(recognise(MIT.replace("<copyright holders>", "Example Ltd. " + limit)), limit)
        unreadable = "Коммерческое использование запрещено".encode("cp1251").decode("utf-8", errors="replace")
        self.assertIsNone(recognise(MIT + "\n" + unreadable))

    def test_a_copyright_line_only_names_the_holder(self):
        for line in ("2024 ACME, redistribution forbidden", "2024 ACME. Redistribution Forbidden.",
                     "2024 ACME. Evaluation copy, production usage requires a paid subscription",
                     "2024 ACME, companies with over 10 employees need a paid agreement", "2024 ACME, nutzbar in Schulen",
                     "2024 ACME. NONCOMMERCIAL", "2024 ACME Noncommercial", "2024 noncommercial", "2024 ACME (Unlicensed)",
                     "2024 ACME, see the EULA file", "2024 ACME, see https://acme.example/eula", "2024 ACME Proprietary",
                     "2024 ACME. Confidential", "2024 ACME Subscribers"):
            self.assertIsNone(recognise(f"{MARK} {line}\n{MIT}"), line)
        for line in ("(c) under an agreement with ACME", "© ACME 10 seats"):
            self.assertIsNone(recognise(line + "\n" + MIT), line)
        for name in ("ACME Noncommercial", "noncommercial"):
            self.assertIsNone(recognise(TEXTS["BSD-3-Clause"].replace("name of the copyright holder", "name of " + name)), name)
        for line in (f"{MARK} 2014-present Zoë D’Arc <zoe@a.example> (https://a.example/~zoe) and other contributors",
                     f"\u00a9 2009, 2011 The Example Authors. {RESERVED}",
                     f"{MARK.upper()} 2012 by various contributors (see AUTHORS)",
                     f"{MARK[:-4]} 2024 - present, handle, @other & Example-Works, Inc.",
                     f"{MARK} 2023 [these people](https://a.example)"):
            self.assertEqual(recognise(line + "\n" + MIT), "MIT", line)


class Folder(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = pathlib.Path(folder.name).resolve()

    def put(self, path, text):
        file = self.root / path
        file.parent.mkdir(parents=True, exist_ok=True)
        file.write_text(text if isinstance(text, str) else json.dumps(text), encoding="utf-8")


class GoModules(Folder):
    def judge(self, reviewed=NOTHING, path="example.org/m", use="server"):
        return gate.judge_go(POLICY, reviewed, [(path, "v1.0.0", str(self.root), use)])[0]

    def test_needs_a_known_licence_file(self):
        self.assertFalse(self.judge()[2])
        self.put("LICENSE", MIT)
        self.assertTrue(self.judge()[2])
        self.put("LICENSE", TEXTS["JSON"])
        self.assertFalse(self.judge()[2])

    def test_every_licence_file_counts(self):
        self.put("LICENSE", MIT)
        for path in ("LICENSE_GPL", "LICENSES/Other.txt", "internal/part/LICENCE.md", "Unlicense.txt", "COPYING3",
                     "third_party_licenses.txt"):
            self.put(path, "Some other terms.")
            self.assertFalse(self.judge()[2], path)
            (self.root / path).unlink()
        self.put("license.go", "package license")
        self.assertTrue(self.judge()[2])

    def test_a_reviewed_file_passes_until_it_changes(self):
        reviewed = gate.Reviewed({"licence_files": [
            {"library": "example.org/m", "file": "LICENSE", "sha256": sha256(MIT + "Thanks to A."), "licence": "MIT"}]}, "")
        self.put("LICENSE", MIT + "Thanks to A.")
        self.assertTrue(self.judge(reviewed)[2])
        self.assertFalse(self.judge(reviewed, path="example.org/other")[2])
        self.put("LICENSE", MIT + "Thanks to B.")
        self.assertFalse(self.judge(reviewed)[2])

    def test_review_cannot_allow_a_refused_licence(self):
        reviewed = gate.Reviewed({"licence_files": [
            {"library": "example.org/m", "file": "LICENSE", "sha256": sha256("x"), "licence": "GPL-3.0-only"}]}, "")
        self.put("LICENSE", "x")
        self.assertFalse(self.judge(reviewed)[2])

    def test_google_services_are_refused_by_name(self):
        self.put("LICENSE", MIT)
        for path in ("firebase.google.com/go/v4", "cloud.google.com/go/storage", "google.golang.org/api",
                     "github.com/googleapis/gax-go/v2", "github.com/GoogleCloudPlatform/x"):
            for use in ("server", "server test"):
                self.assertFalse(self.judge(path=path, use=use)[2], path)
        for path in ("golang.org/x/text", "google.golang.org/protobuf", "github.com/google/uuid"):
            self.assertTrue(self.judge(path=path)[2], path)

    def test_go_itself_is_part_of_the_program(self):
        self.put("LICENSE", TEXTS["BSD-3-Clause"])
        self.put("PATENTS", "About patents.")
        self.put("src/cmd/vendor/tool/LICENSE", "Other terms, of a tool that is in no program of ours.")
        _, use, passed, licence, texts = gate.judge_go_itself(POLICY, NOTHING, self.root)
        self.assertEqual((use, passed, licence, texts[1]), ("server", True, "BSD-3-Clause", "About patents."))
        self.put("LICENSE", "Other terms.")
        self.assertFalse(gate.judge_go_itself(POLICY, NOTHING, self.root)[2])

    def test_trap_the_program_with_the_texts_of_other_libraries(self):
        texts = gate.all_notices([("a@1", "server", True, "MIT", ["Terms of A."]), ("b@1", "server test", True, "MIT", ["B"]),
                                  ("licences.txt", "server", True, "", [])], ("server",))
        self.assertIn(f"{RULE}\na@1 (MIT)\n{RULE}\n\nTerms of A.\n", texts)
        self.assertEqual(texts.count(RULE), 2)
        self.assertFalse(gate.judge_program(texts, self.root / "licences.txt")[2])
        self.put("licences.txt", texts)
        self.assertTrue(gate.judge_program(texts, self.root / "licences.txt")[2])
        self.assertFalse(gate.judge_program(texts + "\nMore.\n", self.root / "licences.txt")[2])

    def test_the_bill_of_materials_names_what_is_shipped_and_nothing_else(self):
        core = {"name": "core, inside and out", "version": "in X 1.2 and 3", "licence": "MIT", "words": MIT, "inside": ["@a/b@1.0"]}
        part = gate.judge_part(gate.Policy(DATA, {}), core, "@a/b@1.0")
        bill = gate.bill_of_materials("1.2.3", [
            ("golang", [("example.org/x@v1.0.0", "server", True, "MIT", []), ("example.org/y@v1", "server test", True, "MIT", [])]),
            ("npm", [("@a/b@1.0", "website", True, "ISC", []), ("tool@1", "build tool", True, "MIT", []), part])], [core])
        self.assertEqual(bill["metadata"]["component"]["version"], "1.2.3")
        self.assertRegex(bill["serialNumber"], r"^urn:uuid:[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$")
        self.assertEqual([(c["name"], c["version"], c.get("purl"), c["licenses"]) for c in bill["components"]], [
            ("@a/b", "1.0", "pkg:npm/%40a/b@1.0", [{"expression": "ISC"}]),
            ("core, inside and out", "in X 1.2 and 3", None, [{"expression": "MIT"}]),
            ("example.org/x", "v1.0.0", "pkg:golang/example.org/x@v1.0.0", [{"expression": "MIT"}])])
        self.assertEqual(bill["components"][1]["description"], "inside @a/b@1.0")

    def test_sees_every_computer_and_the_tests(self):
        names = {"everywhere": "main.go", "onwindows": "only_windows.go", "onarm": "only_arm64.go",
                 "onmac": "only_darwin.go", "intests": "main_test.go", "inwindowstests": "win_windows_test.go"}
        requires = "".join(f"require example.org/{name} v0.0.0\nreplace example.org/{name} => ./{name}\n" for name in names)
        self.put("go.mod", "module example.org/server\n\ngo 1.21\n\n" + requires)
        self.put("cmd/server/main.go", "package main\n\nfunc main() {}\n")
        for name, file in names.items():
            self.put(f"{name}/go.mod", f"module example.org/{name}\n\ngo 1.21\n")
            self.put(f"{name}/{name}.go", f"package {name}\n")
            part = "import _ \"example.org/" + name + "\"\n"
            path = f"cmd/server/{file}"
            self.put(path, "package main\n\n" + part + ("\nfunc main() {}\n" if file == "main.go" else ""))
        found = {path.rsplit("/", 1)[1]: use for path, _, _, use in gate.go_modules(self.root)}
        self.assertEqual(found, {name: "server test" if "tests" in name else "server" for name in names})

    def test_checks_the_computers_that_the_workflow_builds_for(self):
        workflow = (ROOT / ".github/workflows/server-web.yml").read_text(encoding="utf-8")
        self.assertEqual(tuple(re.search(r"for target in (.+); do", workflow).group(1).split()), gate.TARGETS)


class NpmPackages(Folder):
    def package(self, name, licence="MIT", text=MIT, dependencies=(), **files):
        """Installs an invented package. Files are given with "__" for a dot."""
        self.lock = getattr(self, "lock", {"": {}})
        self.lock[f"node_modules/{name}"] = {"version": "1.0.0", "license": licence,
                                             "dependencies": dict.fromkeys(dependencies, "*")}
        self.put("package-lock.json", {"packages": self.lock})
        self.put(f"node_modules/{name}/package.json", {"license": licence})
        if text is not None:
            self.put(f"node_modules/{name}/LICENSE", text)
        for file, content in files.items():
            self.put(f"node_modules/{name}/dist/{file.replace('__', '.')}", content)

    def judge(self, shipped, reviewed=NOTHING):
        """What fails, and what counts as part of the website."""
        self.put("shipped.json", {"assets/a.js": {"packages": shipped, "imports": []}})
        self.put("site/index.html", "<!doctype html>")
        results = gate.judge_npm(POLICY, DATA, reviewed, self.root, self.root / "site")
        return {r[0]: r[3] for r in results if not r[2]}, {r[0] for r in results if r[1] == "website"}

    def passes(self, name, licence, shipped):
        self.package(name, licence)
        return not self.judge([name] if shipped else ["other"], NOTHING)[0].get(f"{name}@1.0.0")

    def test_declared_licence(self):
        self.assertTrue(self.passes("a", "MIT", True))
        self.assertFalse(self.passes("a", "GPL-3.0-only", False))
        self.assertTrue(self.passes("a", "MPL-2.0", False))
        self.assertFalse(self.passes("a", "MPL-2.0", True))
        self.assertFalse(self.passes("a", "MIT OR GPL-3.0-only", True))
        self.assertTrue(self.passes("pyodide", "MPL-2.0", False))
        self.assertFalse(self.passes("pyodide", "GPL-3.0-only", False))

    def test_needs_a_build_first(self):
        with self.assertRaises(SystemExit):
            gate.shipped_packages(self.root, self.root / "site")

    def test_the_list_of_packages_belongs_to_the_built_website(self):
        """The tests of the converter once wrote a list of their own over it, and the gate judged a part of the website."""
        self.package("a")
        self.put("site/assets/a.js", "")
        self.assertEqual(self.judge(["a"])[0], {})
        self.put("site/assets/b.js", "")
        with self.assertRaisesRegex(SystemExit, "b.js"):
            self.judge(["a"])

    def test_shipped_package_that_is_not_locked(self):
        self.package("a")
        self.assertEqual(set(self.judge(["a", "b"])[0]), {"b"})

    def test_shipped_package_needs_its_licence_text(self):
        self.package("a", text=None)
        self.assertEqual(set(self.judge(["a"])[0]), {"a@1.0.0"})
        self.assertEqual(self.judge(["b"])[0].keys() & {"a@1.0.0"}, set())
        entry = {"name": "a", "version": "1.0.0", "licence": "MIT", "text": "A", "sha256": sha256("Terms of A.")}
        notices = "=" * 80 + "\nA\n" + "=" * 80 + "\nTerms of A.\n"
        self.assertEqual(self.judge(["a"], gate.Reviewed({"libraries": [entry]}, notices))[0], {})
        older = gate.Reviewed({"libraries": [entry | {"version": "0.9.0"}]}, notices)
        self.assertEqual(set(self.judge(["a"], older)[0]), {"a@1.0.0"})
        with self.assertRaises(SystemExit):
            gate.Reviewed({"libraries": [entry]}, notices.replace("Terms", "New terms"))

    def test_licence_files_of_a_shipped_package(self):
        self.package("a", text=TEXTS["JSON"])
        self.assertEqual(set(self.judge(["a"])[0]), {"a@1.0.0"})

    def test_code_packed_inside_a_package(self):
        sources = ["../src/a.js", "webpack://a/./node_modules/@s/locked/i.js", "../node_modules/unknown/i.js",
                   "../../neighbour/src/i.js"]
        self.package("a", index__js="", index__js__map={"sources": sources})
        self.package("@s/locked", licence="MPL-2.0")
        failed, website = self.judge(["a"])
        self.assertEqual(set(failed), {"unknown", "../neighbour", "@s/locked@1.0.0"})
        self.assertIn("@s/locked@1.0.0", website)
        inside = {"version": "2.0.0", "licence": "MIT", "inside": ["a@1.0.0"], "no_text": "none"}
        entries = [inside | {"name": "unknown"}, inside | {"name": "b", "seen_as": ["../neighbour"]}]
        self.assertEqual(set(self.judge(["a"], gate.Reviewed({"libraries": entries}, ""))[0]), {"@s/locked@1.0.0"})
        entries[0]["licence"] = "MIT AND GPL-2.0-only"
        self.assertIn("unknown 2.0.0, inside a@1.0.0", self.judge(["a"], gate.Reviewed({"libraries": entries}, ""))[0])

    def test_without_a_source_map(self):
        self.package("a", dependencies=["loaded", "inside", "@types/x"], index__js='import x from"loaded/part";')
        for name in ("loaded", "inside", "@types/x"):
            self.package(name)
        self.assertEqual(self.judge(["a"]), ({}, {"a@1.0.0", "inside@1.0.0"}))
        self.put("node_modules/a/dist/index.d.ts.map", {"sources": ["../src/index.ts"]})
        self.assertEqual(self.judge(["a"]), ({}, {"a@1.0.0", "inside@1.0.0"}))
        self.put("node_modules/a/dist/index.mjs.map", {"sources": ["../src/index.ts"]})
        self.assertEqual(self.judge(["a"]), ({}, {"a@1.0.0"}))

    def test_paths_in_a_script_name_what_is_packed_inside(self):
        self.package("a", index__js="""
            //#region ../node_modules/.pnpm/unlisted@1.0.0/node_modules/unlisted/dist/index.js
            // node_modules/@s/locked/index.js
            const tools = ["node_modules/.bin/x", "node_modules/a/own.js", "node_modules/"];""")
        self.package("@s/locked", licence="MPL-2.0")
        failed, website = self.judge(["a"])
        self.assertEqual(set(failed), {"unlisted", "@s/locked@1.0.0"})
        self.assertIn("@s/locked@1.0.0", website)

    def test_compiled_code_needs_a_review(self):
        entry = {"name": "c", "version": "1", "licence": gate.PUBLIC_DOMAIN, "inside": ["a@1.0.0"],
                 "no_text": "public domain"}
        for file, content in (("x__wasm", ""), ("x__js", f"load({WASM})")):
            self.package("a", **{file: content})
            self.assertEqual(set(self.judge(["a"])[0]), {"a@1.0.0"})
            self.assertEqual(self.judge(["a"], gate.Reviewed({"libraries": [entry]}, ""))[0], {})
            (self.root / "node_modules/a/dist" / file.replace("__", ".")).unlink()

    def test_a_part_that_waits_for_the_owner(self):
        self.package("pyodide", licence="MPL-2.0", core__wasm="compiled")
        part = {"name": "p", "version": "1", "licence": "MPL-2.0", "inside": ["pyodide@1.0.0"], "waiting_for_owner": True,
                "text": "P", "sha256": sha256("Terms of P.")}
        answer = {"date": datetime.date(2027, 1, 3), "status": "approved", "record": "Decision 1"}
        no_text = {key: part[key] for key in part.keys() - {"text", "sha256"}} | {"no_text": "later"}

        def refused(entry, shipped="other"):
            notices = f"{RULE}\nP\n{RULE}\nTerms of P.\n" if "text" in entry else ""
            reviewed = gate.Reviewed({"libraries": [entry]}, notices)
            return self.judge([shipped, "a"], reviewed)[0].get("p 1, inside pyodide@1.0.0")

        self.package("a")
        self.package("other")
        for licence in ("MPL-2.0", "bzip2-1.0.6 AND HPND"):
            self.assertIsNone(refused(part | {"licence": licence}))
        self.assertTrue(refused(part, shipped="pyodide"), "packed into a script of the website")
        for file, text in (("assets/x-1234.bin", "compiled"), ("tools/Pyodide/core.js", "changed")):
            self.put(f"site/{file}", text)
            self.assertIsNone(refused(part | {"owner_answer": answer}), file)
            for entry in (part, part | {"owner_answer": answer | {"status": "refused"}}, no_text | {"owner_answer": answer},
                          *(part | {"owner_answer": answer | {key: None}} for key in answer)):
                self.assertTrue(refused(entry), (file, entry))
            (self.root / "site" / file).unlink()
        self.assertTrue(refused(part | {"licence": "GPL-3.0-only", "owner_answer": answer}))

    def test_google_services_are_refused_by_name(self):
        names = ["firebase", "@firebase/app", "firebase-admin", "@react-native-firebase/app", "@google-analytics/data",
                 "googleapis", "@google-cloud/storage", "vue-gtag", "react-ga4", "@types/google.maps"]
        for name in names + ["a", "saga", "gallery"]:
            self.package(name)
        self.assertEqual(set(self.judge(["a", "firebase"])[0]), {name + "@1.0.0" for name in names})


class Notices(unittest.TestCase):
    """THIRD-PARTY-NOTICES.txt holds nothing that nobody has reviewed."""

    START = "What this is.\n"

    def read(self, texts, own=(), libraries=(), change=lambda notices: notices):
        notices = self.START + "".join(f"\n{RULE}\n{name}\n{RULE}\n{text}\n" for name, text in texts)
        return gate.Reviewed({"own_files": list(own), "libraries": list(libraries),
                              "introduction_sha256": sha256(self.START.strip())}, change(notices))

    def test_every_section_needs_a_review(self):
        fonts = {"name": "fonts", "licence": "OFL-1.1", "text": "Fonts", "sha256": sha256("Terms of A.")}
        library = {"name": "b", "version": "1", "licence": "MIT", "text": "B", "sha256": sha256("Terms of B.")}
        both = [("Fonts", "Terms of A."), ("B", "Terms of B.")]
        self.read(both, [fonts], [library])
        for texts, own, libraries in ((both, [], [library]), (both, [fonts], []), ([("Fonts", "New terms.")], [fonts], []),
                                      ([], [fonts], []), ([("Fonts", "Hidden terms."), *both], [fonts], [library])):
            with self.assertRaises(SystemExit):
                self.read(texts, own, libraries)

    def test_trap_a_section_that_the_gate_could_miss(self):
        """Each of these once passed without a word."""
        entry = {"name": "b", "version": "1", "licence": "MIT", "text": "B", "sha256": sha256("Terms of B.")}
        hidden = "GNU GENERAL PUBLIC " + "LICENSE"
        for more in (f"\n{RULE}\nTwo lines\nof heading\n{RULE}\n{hidden}\n", f"\n{RULE}\nNo second rule\n{hidden}\n",
                     f"\n{RULE}\n\nEmpty line\n{RULE}\n{hidden}\n", f"\n{RULE}\nSpace\n{RULE} \n{hidden}\n",
                     f"\n{RULE} \nSpace\n{RULE}\n{hidden}\n", f"\n{RULE}=\nLonger\n{RULE}=\n{hidden}\n"):
            with self.assertRaises(SystemExit, msg=more):
                self.read([("B", "Terms of B.")], libraries=[entry], change=lambda notices: notices + more)
        with self.assertRaises(SystemExit):
            self.read([("B", "Terms of B.")], libraries=[entry], change=lambda notices: hidden + "\n" + notices)
        self.read([("B", "Terms of B.")], libraries=[entry])


class Converter(Folder):
    def wheel(self, files=(), name="forms", licence="MIT"):
        """Puts an invented package where the build puts them: (its line in converter/bundle.json, its review)."""
        path = self.root / f"{name}-1.0-py3-none-any.whl"
        with zipfile.ZipFile(path, "w") as archive:
            archive.writestr(f"{name}/__init__.py", "")
            archive.writestr(f"{name}-1.0.dist-info/licenses/LICENSE", MIT)
            files = {f"{name}-1.0.dist-info/METADATA": f"Name: {name}\nLicense: MIT\n"} | dict(files)
            for file, content in files.items():
                archive.writestr(file, content)
        digest = hashlib.sha256(path.read_bytes()).hexdigest()
        both = {"name": name, "version": "1.0", "licence": licence}
        line = both | {"url": f"https://a.example/{path.name}", "sha256": digest}
        return line, both | {"text": f"{name} 1.0", "sha256": sha256(MIT.strip()), "wheel_sha256": digest}

    def judge(self, line, *entries, left_out=(), text=MIT):
        notices = "".join(f"{RULE}\n{entry['text']}\n{RULE}\n{text}\n" for entry in entries)
        bundle = {"wheels": [line], "leftOut": list(left_out)}
        return gate.judge_converter(POLICY, DATA, gate.Reviewed({"libraries": list(entries)}, notices), bundle, self.root)

    def test_a_python_package_needs_a_reviewed_text(self):
        line, entry = self.wheel()
        self.assertEqual(self.judge(line, entry), [("forms@1.0", "website", True, "MIT", [MIT.strip()])])
        self.assertFalse(self.judge(line)[0][2])
        self.assertFalse(self.judge(line, entry | {"version": "0.9"})[0][2])
        self.assertTrue(self.judge(*self.wheel(licence="MIT AND PSF-2.0"))[0][2])

    def test_both_files_name_the_same_allowed_licence(self):
        line, entry = self.wheel()
        self.assertFalse(self.judge(line | {"licence": "BSD-2-Clause"}, entry)[0][2])
        for refused in ("GPL-3.0-only", "MIT AND GPL-3.0-only"):
            self.assertFalse(self.judge(line | {"licence": refused}, entry | {"licence": refused})[0][2])

    def test_trap_another_file_under_the_same_name(self):
        line, entry = self.wheel()
        other, changed = self.wheel({"forms/more.py": "print()"})
        self.assertIn("not the reviewed file", self.judge(other, entry)[0][3])
        self.assertIn("not the reviewed file", self.judge(line, entry)[0][3], "the file on the disk is another one")
        self.assertIn("not the reviewed file", self.judge(line, changed)[0][3])
        self.assertTrue(self.judge(other, changed)[0][2])
        del changed["wheel_sha256"]
        self.assertFalse(self.judge(other, changed)[0][2])
        (self.root / "forms-1.0-py3-none-any.whl").unlink()
        self.assertIn("run npm run build", self.judge(line, entry)[0][3])

    def test_trap_refused_code_inside_an_allowed_package(self):
        """Like the two folders of lark that converter/bundle.json leaves out."""
        files = {"forms/hook/a.py": "# Distributed under the terms of the GNU General " + "Public License (version 2)",
                 "forms/hook/b.py": "# SPDX-License-" + "Identifier: (GPL-2.0-or-later WITH Bootloader-exception)",
                 "forms/tools/c.py": "#  subject to the terms of the Mozilla\n#  Public " + "License, v. 2.0.",
                 "forms/tools/d.jar": b"PK\0\3"}
        for file, content in files.items():
            line, entry = self.wheel({file: content})
            self.assertIn(file, self.judge(line, entry)[0][3])
            self.assertTrue(self.judge(line, entry, left_out=["forms/hook/", "forms/tools/"])[0][2], file)
        line, entry = self.wheel(files)
        self.assertFalse(self.judge(line, entry, left_out=["forms/hook/"])[0][2])

    def test_trap_a_licence_file_with_other_words_than_the_reviewed_ones(self):
        for file in ("forms-1.0.dist-info/LICENCE.python", "forms/vendored/COPYING"):
            line, entry = self.wheel({file: "Do as you like."})
            self.assertIn(file, self.judge(line, entry)[0][3])
            both = MIT + "\nDo as you like."
            self.assertTrue(self.judge(line, entry | {"sha256": sha256(both)}, text=both)[0][2])

    def test_trap_a_package_that_gives_itself_another_licence(self):
        """A new version under another licence, for which somebody changed the fingerprints but not the licence."""
        about = "forms-1.0.dist-info/METADATA"
        for content in ("License-Expression: GPL-3.0-only", "License: GPLv3", "License: The MIT License\nLicense: MPL-2.0",
                        "Classifier: License :: OSI Approved :: GNU General " + "Public License v3 (GPLv3)",
                        "License-Expression: MIT AND GPL-3.0-only", "License-Expression: Apache-2.0",
                        "Classifier: License :: Other/Proprietary License"):
            line, entry = self.wheel({about: f"Name: forms\n{content}\n\nText"})
            self.assertIn("calls its own licence", self.judge(line, entry)[0][3], content)
        for content in ("License: MIT", "License-Expression: MIT OR GPL-3.0-only", "License: The MIT License (MIT)",
                        "License: (MIT or Apache-2.0)", "License: UNKNOWN\nLicense: MIT",
                        "Classifier: License :: OSI Approved\nClassifier: License :: OSI Approved :: MIT License"):
            line, entry = self.wheel({about: f"Name: forms\n{content}\n\nLicense: GPLv3"})
            self.assertTrue(self.judge(line, entry)[0][2], content)
        for content in ("License: UNKNOWN", "Summary: License: MIT", "Classifier: License :: OSI Approved"):
            line, entry = self.wheel({about: f"Name: forms\n{content}\n\nLicense: MIT"})
            self.assertIn("does not say its own licence", self.judge(line, entry)[0][3], content)
            self.assertTrue(self.judge(line, entry | {"declares_nothing": True})[0][2], content)
        for name, licence in (("ISC License (ISCL)", "ISC"), ("BSD License", "BSD-3-Clause AND MIT"), ("PSFL", "PSF-2.0"),
                              ("Boost Software License 1.0 (BSL-1.0)", "BSL-1.0"), ("zlib/libpng License", "Zlib")):
            self.assertTrue(gate.fits(name, licence), name)
            self.assertFalse(gate.fits(name, "MIT"), name)
        line, entry = self.wheel({"forms/about.py": '__license__ = "GPLv3"'})
        self.assertIn("forms/about.py", self.judge(line, entry)[0][3])

    def test_trap_a_library_packed_inside_a_python_package(self):
        """It has a METADATA file of its own, or an older egg-info, and may be under another licence."""
        for file in ("forms/_vendor/x-1.dist-info/METADATA", "forms/_vendor/x.egg-info/PKG-INFO", "x-1.egg-info"):
            for about, licence, passes in (("License: GPLv3", None, False), ("License: MIT", None, False),
                                           ("License: GPLv3", "MIT", False), ("License: MIT", "MIT", True)):
                line, entry = self.wheel({file: f"Name: X\n{about}\n\nText"})
                part = entry | {"name": "x", "licence": licence, "text": "x", "inside": ["forms@1.0"]}
                known = self.judge(line | {"alsoHolds": ["x"]}, entry, part) if licence else self.judge(line, entry)
                result = known[0]
                self.assertEqual(result[2], passes, (file, about, licence, result[3]))

    def test_trap_a_refused_licence_in_the_licence_file(self):
        """The reviewed text is the same one, because somebody pasted it without reading it."""
        gnu = "GNU General " + "Public License"
        free = "This program is free " + "software: you can " + "redistribute it and/or " + "modify it as you like."
        for words in (f"{gnu.upper()}\nVersion 3", "Mozilla Public " + "License Version 2.0", free,
                      f"Forms is licensed under the {gnu} v3.", "GPL-3.0-" + "only"):
            line, entry = self.wheel({"forms-1.0.dist-info/licenses/LICENSE.txt": words})
            both = MIT + "\n" + words
            entry |= {"sha256": sha256(both)}
            self.assertIn("refused licence", self.judge(line, entry, text=both)[0][3], words)
            story = {"sha256": sha256(both), "why": "only a story"}
            self.assertTrue(self.judge(line, entry | {"mentions": story}, text=both)[0][2], words)
            # The reason was written about the text before, says nothing, or does not say about which text.
            for old in (story | {"sha256": sha256(MIT)}, {"sha256": sha256(both)}, "only a story"):
                self.assertIn("mentions", self.judge(line, entry | {"mentions": old}, text=both)[0][3], words)

    def test_trap_a_refused_licence_under_its_short_name(self):
        """People write such lines themselves; no known text of a licence is in them."""
        rules = gate.notice_check.Policy(DATA)

        def judge(words):
            return gate.refused_words(rules, {"licence": "MIT", "words": MIT + "\n" + words, "sha256": "1"})

        for words in ("This library is licensed under CC BY-SA 4.0", "Creative Commons BY-NC 4.0", "It is under the A" + "GPL.",
                      "License: " + "GPLv3 or MIT", "Dual MIT/" + "GPL", "Free for non-commercial use", "Under the\nElastic License",
                      "This part is MPL2", "under the EPLv2", "EUPLv1.2 applies", "It is SSPLv1", "Free for non commercial use",
                      "Not for commercial use", "GNU Free Documentation License", "CC\u2011BY\u2011SA 4.0",
                      "It may only be used for Good, not Evil.", "This part is under Elastic-2.0", "It is under ELv2",
                      "The Commons-Clause applies", "Under CC-BY-SA4.0", "Under CC-BY-NC4", "BY-NC4.0", "Under BSL 1.1",
                      "Server-Side Public License", "Commercial use is not permitted."):
            self.assertIn("refused licence", judge(words) or "", words)
        for words in ("For any purpose, commercial or\nnon-commercial.", "Do as you simply like, by nature.", "Example: display", "Under BSL-1.0, as Boost is.",
                      "Commercial use is permitted."):
            self.assertIsNone(judge(words), words)

    def test_trap_a_refused_licence_in_a_section_of_the_notices(self):
        """Also for a part inside a package, whose text no file of the package holds."""
        entry = {"name": "b", "version": "1", "licence": "MIT", "text": "B", "inside": ["forms@1.0"]}
        rules = gate.notice_check.Policy(DATA)
        for words, passes in ((MIT, True), ("From b.\n\n" + MIT, True), ("GNU GENERAL PUBLIC " + "LICENSE\nVersion 3", False),
                              ("GPL-3.0-" + "only", False)):
            notices = f"{RULE}\nB\n{RULE}\n{words}\n"
            reviewed = gate.Reviewed({"libraries": [entry | {"sha256": sha256(words.strip())}]}, notices)
            self.assertEqual([result[2] for result in gate.judge_notices(rules, reviewed)], [] if passes else [False], words)
        reviewed = gate.Reviewed({"libraries": [entry | {"licence": "Zlib", "sha256": sha256(MIT.strip())}]},
                                 f"{RULE}\nB\n{RULE}\n{MIT}\n")
        self.assertIn("its text is MIT", gate.judge_notices(rules, reviewed)[0][3], "a known text of another licence")

    def test_the_converter_brings_the_same_notices(self):
        """converter/build.mjs writes the sections under alsoHolds into the converter's own licence file."""
        line, entry = self.wheel()
        part = entry | {"name": "pattern", "text": "pattern", "inside": ["forms@1.0"]}
        self.assertIn("alsoHolds", self.judge(line, entry, part)[0][3])
        self.assertIn("alsoHolds", self.judge(line | {"alsoHolds": ["other"]}, entry, part)[0][3])
        self.assertTrue(self.judge(line | {"alsoHolds": ["pattern"]}, entry, part)[0][2])

    def test_trap_a_package_without_a_licence_file(self):
        line, entry = self.wheel()
        path = self.root / "forms-1.0-py3-none-any.whl"
        with zipfile.ZipFile(path, "w") as archive:
            archive.writestr("forms/__init__.py", "")
        digest = hashlib.sha256(path.read_bytes()).hexdigest()
        self.assertIn("without a licence file", self.judge(line | {"sha256": digest}, entry | {"wheel_sha256": digest})[0][3])

    def test_parts_of_a_python_package_are_judged_too(self):
        line, entry = self.wheel()
        part = entry | {"name": "pattern", "text": "pattern", "licence": "Apache-2.0", "inside": ["forms@1.0"]}
        line["alsoHolds"] = ["pattern"]
        self.assertEqual([result[:4] for result in self.judge(line, entry, part)],
                         [("forms@1.0", "website", True, "MIT"),
                          ("pattern 1.0, inside forms@1.0", "website", True, "Apache-2.0")])
        self.assertFalse(self.judge(line, entry, part | {"licence": "GPL-3.0-only"})[1][2])

    def test_google_services_are_refused_by_name(self):
        for name in ("google-cloud-storage", "firebase_admin", "Google_Api_Core", "googleapis-common-protos"):
            line, entry = self.wheel(name=name)
            self.assertEqual(self.judge(line, entry)[0][2:4], (False, gate.GOOGLE), name)


class Repository(unittest.TestCase):
    def test_reviewed_libraries(self):
        """The list can be read, every stored text is the reviewed one, and every licence is allowed or waits."""
        data = yaml.safe_load((ROOT / gate.REVIEW).read_text(encoding="utf-8"))
        reviewed = gate.Reviewed(data, (ROOT / "THIRD-PARTY-NOTICES.txt").read_text(encoding="utf-8"))
        for entry in reviewed.libraries:
            allowed = gate.accepted(POLICY, entry["licence"]) or gate.approved_to_ship(DATA, entry["name"], entry["licence"])
            self.assertNotEqual(allowed, bool(entry.get("waiting_for_owner")), entry["name"])
            self.assertTrue(entry["evidence"].startswith("https://"), entry["name"])
        # Letters are the one work that the policy allows under a licence for fonts.
        for entry in data["own_files"]:
            for part in entry["licence"].split(" AND "):
                self.assertIn(POLICY.classify(part), PASSING + ("NOT-FOR-CODE",) * ("font" in entry["name"]), entry["name"])

    def test_no_notice_names_a_refused_licence(self):
        """A line like this once stood below the texts of the fonts, and was false."""
        named = re.compile(r"^\W*(?:SPDX-)?Licen[cs]e(?:-Identifier)?:\s*(.+)", re.IGNORECASE)
        for number, line in enumerate((ROOT / "THIRD-PARTY-NOTICES.txt").read_text(encoding="utf-8").splitlines(), 1):
            for licence in re.findall(r"[\w.+-]+", (named.match(line) or [None, ""])[1]):
                self.assertNotEqual(POLICY.classify(licence), "DENY", f"line {number}: {line}")

    def test_the_converters_packages_are_the_reviewed_ones(self):
        """The gate itself also opens the files, which are there only after a build."""
        libraries = yaml.safe_load((ROOT / gate.REVIEW).read_text(encoding="utf-8"))["libraries"]
        reviewed = {(entry["name"], entry["version"]): entry for entry in libraries}
        bundle = json.loads((ROOT / "converter/bundle.json").read_text(encoding="utf-8"))
        for wheel in bundle["wheels"]:
            entry = reviewed[wheel["name"], wheel["version"]]
            self.assertEqual((wheel["sha256"], wheel["licence"], wheel["url"]),
                             (entry["wheel_sha256"], entry["licence"], entry["evidence"]), wheel["name"])

    def test_no_library_is_from_google_today(self):
        packages = json.loads((ROOT / "web/package-lock.json").read_text(encoding="utf-8"))["packages"]
        self.assertEqual([path for path in packages if gate.GOOGLE_NAME.search(path.rsplit("node_modules/", 1)[-1])], [])
        modules = re.findall(r"^\t(\S+) v", (ROOT / "server/go.mod").read_text(encoding="utf-8"), re.MULTILINE)
        self.assertTrue(modules)
        self.assertEqual([path for path in modules if gate.GOOGLE_GO.search(path)], [])
        wheels = json.loads((ROOT / "converter/bundle.json").read_text(encoding="utf-8"))["wheels"]
        self.assertEqual([wheel["name"] for wheel in wheels if gate.GOOGLE_NAME.search(wheel["name"].lower())], [])


if __name__ == "__main__":
    unittest.main()
