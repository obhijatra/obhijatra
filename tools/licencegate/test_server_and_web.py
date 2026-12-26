# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Tests of the licence gate for the server and the website, with invented packages."""

import json
import pathlib
import sys
import tempfile
import unittest

import yaml

HERE = pathlib.Path(__file__).resolve().parent
sys.path.insert(0, str(HERE))
import server_and_web as gate  # noqa: E402
from licencegate import Policy  # noqa: E402

DATA = yaml.safe_load((HERE.parent.parent / "licensing/policy.yaml").read_text(encoding="utf-8"))
POLICY = Policy(DATA, yaml.safe_load((HERE.parent.parent / "licensing/exceptions.yaml").read_text(encoding="utf-8")))
MIT = ("Permission is hereby granted, free of charge, to any person obtaining a\n copy of this software. "
       "The software is provided \"as is\", without warranty of any kind.")
BSD = "Redistribution and use in source and binary forms, with or without modification, are permitted."


class Recognise(unittest.TestCase):
    def test_known_and_unknown(self):
        self.assertEqual(gate.recognise(MIT), "MIT")
        self.assertEqual(gate.recognise(BSD), "BSD-2-Clause")
        self.assertEqual(gate.recognise(BSD + " Neither the name of the author"), "BSD-3-Clause")
        self.assertIsNone(gate.recognise("Do as you like."))

    def test_mixed_with_a_refused_licence(self):
        self.assertIsNone(gate.recognise(MIT + " Parts are under a GNU licence."))
        self.assertIsNone(gate.recognise(MIT + " Commons Clause applies."))


class Folder(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = pathlib.Path(folder.name)

    def module(self, text):
        if text is not None:
            (self.root / "LICENSE").write_text(text, encoding="utf-8")
        return gate.judge_go(POLICY, [("example.org/m", "v1.0.0", str(self.root))])[0][2]

    def test_go_module(self):
        self.assertFalse(self.module(None))
        self.assertTrue(self.module(MIT))
        self.assertFalse(self.module("Do as you like."))

    def npm(self, name, licence, shipped):
        (self.root / "shipped.json").write_text(json.dumps([name] if shipped else ["other"]), encoding="utf-8")
        (self.root / "package-lock.json").write_text(json.dumps(
            {"packages": {"": {}, f"node_modules/{name}": {"version": "1.0.0", "license": licence}}}), encoding="utf-8")
        folder = self.root / "node_modules" / name
        folder.mkdir(parents=True, exist_ok=True)
        (folder / "package.json").write_text(json.dumps({"license": licence}), encoding="utf-8")
        return gate.judge_npm(POLICY, DATA, self.root)[0][2]

    def test_npm_package(self):
        self.assertTrue(self.npm("a", "MIT", True))
        self.assertFalse(self.npm("a", "GPL-3.0-only", False))
        self.assertTrue(self.npm("a", "MPL-2.0", False))
        self.assertFalse(self.npm("a", "MPL-2.0", True))
        self.assertTrue(self.npm("pyodide", "MPL-2.0", False))
        self.assertFalse(self.npm("pyodide", "GPL-3.0-only", False))
        self.assertFalse(self.npm("a", "MIT OR GPL-3.0-only", True))

    def test_needs_a_build_first(self):
        with self.assertRaises(SystemExit):
            gate.shipped_packages(self.root)


if __name__ == "__main__":
    unittest.main()
