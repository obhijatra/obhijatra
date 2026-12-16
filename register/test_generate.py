# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Unit tests for the platform register generator (S-17-1). Invented, minimal data only."""

import json
import pathlib
import tempfile
import unittest

import generate as g


def feature(kid, category, tier="Standard", engine="no", name="A feature"):
    return {"kid": kid, "category_no": str(category), "category": f"Category {category}",
            "feature": name, "catalogue_tier": tier, "engine_rule_2a": engine}


def override(kid, field, value, layer="adr17"):
    return {(kid, field, layer): {"kid": kid, "field": field, "value": value, "layer": layer, "basis": "test"}}


class SurfaceAndKindTest(unittest.TestCase):
    def test_surfaces_follow_adr17_d3(self):
        self.assertEqual(g.surface_for(1), "collect")
        self.assertEqual(g.surface_for(24), "collect")
        self.assertEqual(g.surface_for(20), "device")
        self.assertEqual(g.surface_for(25), "console")
        self.assertEqual(g.surface_for(36), "console")
        self.assertEqual(g.surface_for(39), "live")
        self.assertEqual(g.surface_for(44), "integration")
        self.assertEqual(g.surface_for(45), "import-only")
        self.assertEqual(g.surface_for(46), "watch")

    def test_kind_when_in_doubt_is_logic(self):
        self.assertEqual(g.kind_default("collect", 12)[0], "logic")
        self.assertEqual(g.kind_default("collect", 1)[0], "logic")
        # Appearances are only widget candidates: logic until a reviewed override says widget.
        kind, rule = g.kind_default("collect", 5)
        self.assertEqual(kind, "logic")
        self.assertIn("widget candidate", rule)
        self.assertEqual(g.kind_default("collect", 4)[0], "device")
        self.assertEqual(g.kind_default("console", 3)[0], "server")
        self.assertEqual(g.kind_default("device", 21)[0], "device")


class BuildTest(unittest.TestCase):
    def test_defaults_and_layers(self):
        features = [feature("KES-0001", 3), feature("KES-0002", 12, engine="yes"),
                    feature("KES-0003", 45), feature("KES-0004", 30)]
        overrides = {}
        overrides.update(override("KES-0001", "tier", "Core", layer="owner"))
        overrides.update(override("KES-0004", "status_android", "Full"))
        rows = {r["kid"]: r for r in g.build(features, overrides)}
        self.assertEqual(rows["KES-0001"]["tier"], "Core")
        self.assertEqual(rows["KES-0002"]["tier"], "Core")  # rule 2a
        self.assertTrue(rows["KES-0002"]["javarosa"]["provided"])
        self.assertFalse(rows["KES-0002"]["javarosa"]["tested"])
        self.assertEqual(rows["KES-0003"]["tier"], "Import-only")
        self.assertEqual(rows["KES-0004"]["android"]["status"], "Full")
        self.assertEqual(rows["KES-0004"]["rules"]["status_android"][0], "override")
        baseline = {r["kid"]: r for r in g.build(features, overrides, layers=("adr17",))}
        self.assertEqual(baseline["KES-0001"]["tier"], "Standard")  # owner layer left out

    def test_later_layer_wins(self):
        features = [feature("KES-0001", 3)]
        overrides = {}
        overrides.update(override("KES-0001", "kind", "logic", layer="adr17"))
        overrides.update(override("KES-0001", "kind", "device", layer="draft"))
        self.assertEqual(g.build(features, overrides)[0]["kind"], "device")

    def test_phase_is_set_only_by_override(self):
        features = [feature("KES-0001", 24, tier="Core"), feature("KES-0002", 24, tier="Core")]
        overrides = override("KES-0001", "phase", "paused", layer="adr18")
        rows = {r["kid"]: r for r in g.build(features, overrides)}
        self.assertEqual(rows["KES-0001"]["phase"], "paused")
        self.assertIsNone(rows["KES-0002"]["phase"])
        self.assertEqual(g.public_row(rows["KES-0001"])["phase_reason"], "adr18: test")
        self.assertNotIn("phase", g.public_row(rows["KES-0002"]))
        baseline = g.build(features, overrides, layers=("adr17",))
        self.assertIsNone(baseline[0]["phase"])
        self.assertTrue(g.value_errors("phase", "v1.0", {"KES-0001"}))


class GateTest(unittest.TestCase):
    def rows(self, overrides, features=None):
        return g.build(features or [feature("KES-0001", 3, tier="Core"), feature("KES-0002", 3)], overrides)

    def test_non_full_needs_bilingual_message(self):
        o = {}
        o.update(override("KES-0002", "status_android", "NP"))
        o.update(override("KES-0002", "fallback_android", "blank"))
        o.update(override("KES-0002", "message_android", "m.one"))
        msgs = {"m.one": {"en": "Text.", "bn": "", "bn_status": "draft"}}
        errors = g.gate_errors(self.rows(o), msgs, {})
        self.assertTrue(any(e.startswith("E_MESSAGE") for e in errors))
        msgs["m.one"]["bn"] = "লেখা।"
        self.assertEqual(g.gate_errors(self.rows(o), msgs, {}), [])

    def test_dependency_closure(self):
        o = override("KES-0001", "depends_on", "KES-0002")
        errors = g.gate_errors(self.rows(o), {}, {})
        self.assertTrue(any(e.startswith("E_DEPENDENCY") for e in errors))

    def test_core_row_cannot_depend_on_a_moved_row(self):
        features = [feature("KES-0001", 3, tier="Core"), feature("KES-0002", 3, tier="Core")]
        o = override("KES-0001", "depends_on", "KES-0002")
        self.assertEqual(g.gate_errors(g.build(features, o), {}, {}), [])
        o.update(override("KES-0002", "phase", "after-v1.0", layer="adr18"))
        errors = g.gate_errors(g.build(features, o), {}, {})
        self.assertTrue(any(e.startswith("E_DEPENDENCY") for e in errors))

    def test_any_message_id_must_exist(self):
        o = override("KES-0001", "message_android", "m.none")
        errors = g.gate_errors(self.rows(o), {}, {})
        self.assertTrue(any(e.startswith("E_MESSAGE") for e in errors))

    def test_version_gate_rules(self):
        o = override("KES-0002", "version_gate_android", "Full on Android 14+")
        self.assertTrue(any(e.startswith("E_VERSION_GATE") for e in g.gate_errors(self.rows(o), {}, {})))
        o.update(override("KES-0002", "status_android", "Fb-R"))
        o.update(override("KES-0002", "fallback_android", "fb"))
        o.update(override("KES-0002", "message_android", "m.one"))
        msgs = {"m.one": {"en": "Text.", "bn": "লেখা।", "bn_status": "draft"}}
        self.assertEqual(g.gate_errors(self.rows(o), msgs, {}), [])
        o.update(override("KES-0002", "version_gate_android", "Fb-S on Android 14+", layer="draft"))
        self.assertTrue(any(e.startswith("E_VERSION_GATE") for e in g.gate_errors(self.rows(o), msgs, {})))

    def test_security_reduction_needs_listed_owner_decision(self):
        o = override("KES-0001", "qualifiers_android", "security-reduced")
        self.assertTrue(any(e.startswith("E_SECURITY") for e in g.gate_errors(self.rows(o), {}, {})))
        o.update(override("KES-0001", "security_approval_android", "OD-41 Local sessions"))
        # Well-formed, but not in the approvals list.
        self.assertTrue(any(e.startswith("E_SECURITY") for e in g.gate_errors(self.rows(o), {}, {})))
        listed = {("OD-41", "KES-0001"): {"summary": "invented"}}
        self.assertEqual(g.gate_errors(self.rows(o), {}, {}, listed), [])
        # A listed approval that no row uses is also an error.
        unused = {("OD-41", "KES-0002"): {"summary": "invented"}}
        self.assertTrue(any(e.startswith("E_SECURITY") for e in g.gate_errors(self.rows({}), {}, {}, unused)))

    def test_manifest(self):
        rows = self.rows({})
        self.assertEqual(g.gate_errors(rows, {}, {"KES-0001": "Full"}), [])
        self.assertTrue(g.gate_errors(rows, {}, {"KES-0001": "Fb-R"}))
        self.assertTrue(g.gate_errors(rows, {}, {"KES-0999": "Full"}))


class SourceTest(unittest.TestCase):
    def test_value_errors(self):
        kids = {"KES-0001"}
        self.assertTrue(g.value_errors("status_android", "Maybe", kids))
        self.assertTrue(g.value_errors("depends_on", "KES-0002", kids))
        self.assertTrue(g.value_errors("qualifiers_android", "eviction", kids))
        self.assertFalse(g.value_errors("qualifiers_android", "provisional unverified", kids))

    def test_missing_kid_is_reported(self):
        with tempfile.TemporaryDirectory() as tmp:
            path = pathlib.Path(tmp) / "features.csv"
            lines = ["kid,category_no,category,feature,catalogue_tier,engine_rule_2a"]
            lines += [f"KES-{n:04d},1,C,F,Core,no" for n in range(1, g.EXPECTED_ROWS)]  # one short
            path.write_text("\n".join(lines) + "\n", encoding="utf-8")
            with self.assertRaises(g.Gate) as caught:
                g.load_features(path)
            self.assertIn("E_KID_MISSING", str(caught.exception))


class OutputTest(unittest.TestCase):
    def test_json_is_valid_and_deterministic(self):
        rows = g.build([feature("KES-0001", 3, name="নাম and name")], {})
        text, version = g.render_json(rows, {})
        again, version_again = g.render_json(rows, {})
        self.assertEqual(text, again)
        self.assertEqual(version, version_again)
        data = json.loads(text)
        self.assertEqual(data["register_version"], version)
        self.assertEqual(data["rows"][0]["feature"], "নাম and name")
        changed, other = g.render_json(g.build([feature("KES-0001", 4)], {}), {})
        self.assertNotEqual(version, other)


if __name__ == "__main__":
    unittest.main()
