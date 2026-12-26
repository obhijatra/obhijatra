# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
import pathlib
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).parent))
import check  # noqa: E402

ROW = {"kid": "KES-0001", "feature": "Text", "tier": "Core", "surface": "collect", "kind": "logic", "android": {"status": "Full"}}

KOTLIN = """
class ATest {
    @Test fun takesText() = Unit
    @Ignore("later") @Test fun `left out`() = Unit
    fun helper() = Unit
}
"""
FILES = {
    "README.md": "Obhijatra",
    "tracker/features.json": '{"name": "Text"}',
    "web/plain.ts": "it('takes text', run);",
    "a.test.ts": r"""
        describe('a group', () => {
            it('takes text', run);
            test("doesn\'t lose text", run);
            it.each([[1, 2], [3, 4]])('adds %i and %i', run);
            // it('first comment', run);
            /* it('second comment', run); */
            it.skip('left out', run);
            it.todo('to do');
            log("it('inside a string', run)", 'http://example.org');
            submit('not a test');
        });""",
    "a.spec.ts": "test('opens a form', async ({ page }) => {});",
    "server/a_test.go": """package a
func TestText(t *testing.T) { t.Run("keeps text", func(t *testing.T) {}) }
func TestMain(m *testing.M) {}
func helper(t *testing.T) {}
// func TestOld(t *testing.T) {}
""",
    "server/skip_test.go": """package a
func TestSkipped(t *testing.T) {
	t.Skip("later")
	t.Run("inside", func(t *testing.T) {})
}
func TestNow(t *testing.T) { t.Parallel(); t.SkipNow() }
func TestFormat(tt *testing.T) {
	// a reason
	tt.Skipf("later: %s", "{")
}
func TestParts(t *testing.T) {
	t.Run("skipped part", func(t *testing.T) { t.Skip() })
	t.Run("part", func(t *testing.T) {})
	if os.Getenv("X") == "" {
		t.Skip("needs X")
	}
}
func TestNeedsLinux(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("needs Linux")
	}
}
""",
    "skip.spec.ts": """
        describe.skip('a group', () => { it('in skip', () => { run({}); }); });
        test.describe.fixme('a group', () => { test('in fixme', run); });
        describe.skip.each([[1], [2]])('group %i', () => { it('in skip each', run); });
        describe.skipIf(process.env.X)('a group', () => { it('in skipIf', run); });
        describe('a group', { timeout: 5, skip: true }, () => { it('in a group with an option', run); });
        it('option', { skip: true }, run);
        it('nested option', { retry: { count: 2 }, todo: true }, run);
        it.each([{ a: 1 }])('option %i', { skip: true }, run);
        it.concurrent.skip('chained', run);
        describe('a group', () => {
            it('no option', { skip: false, timeout: 5 }, () => run({ skip: true }))
            it('beside', run)
            describe.skip('a group', () => { it('deeper', run) })
            it('after', run)
        });
        describe.skip('never closed', () => { it('at the end', run);""",
    "server/a.go": "func TestText(t *testing.T) {}",
    "android/app/src/test/ATest.kt": KOTLIN,
    "android/app/src/main/ATest.kt": KOTLIN,
    "android/app/src/test/CTest.kt": """
@Ignore("later")
@RunWith(AndroidJUnit4::class)
class CTest : Base({ 1 }) {
    @Test fun inIgnoredClass() { run { } }
}
@Disabled class DTest { class Inner { @Test fun inInnerClass() = Unit } }
class ETest {
    @Ignore @Config(Small::class) @Test fun ignored() = Unit
    @Test fun beside() = Unit
}
""",
    "android/app/src/androidTest/BTest.kt": """
class BTest {
    @Test
    @Config(sdk = [29])
    internal fun `takes text`() = Unit
}
""",
}


class CheckTest(unittest.TestCase):
    def setUp(self):
        folder = tempfile.TemporaryDirectory()
        self.addCleanup(folder.cleanup)
        self.root = pathlib.Path(folder.name)
        for path, text in FILES.items():
            (self.root / path).parent.mkdir(parents=True, exist_ok=True)
            (self.root / path).write_text(text, encoding="utf-8")
        self.entry = check.new_entry(ROW)

    def problems(self, features=None):
        return check.check(self.root, {"rows": [ROW]}, {"KES-0001": self.entry} if features is None else features)

    def test_new_entries_are_failing_where_they_apply(self):
        self.assertEqual([self.entry[p] for p in check.PLATFORMS], ["not-applicable", "failing", "failing", "failing"])
        self.assertEqual(self.problems(), [])

    def test_missing_and_unknown_features(self):
        self.assertEqual(self.problems({}), ["KES-0001: missing"])
        self.assertEqual(self.problems({"KES-0001": self.entry, "KES-9999": {}}), ["KES-9999: not in the register"])

    def refused(self, platform, *evidence):
        """The evidence that the check does not accept for this platform."""
        answer = []
        for item in evidence:
            self.entry = check.new_entry(ROW) | {platform: "passing", "evidence": {platform: [item]}}
            if self.problems():
                answer.append(item)
        return answer

    def test_passing_needs_a_test_that_exists(self):
        self.entry["web"] = "passing"
        self.assertEqual(self.problems(), ["KES-0001: web is passing without evidence"])
        good = ("a.test.ts::takes text", "a.test.ts::doesn't lose text", "a.test.ts::adds %i and %i", "a.spec.ts::opens a form")
        self.assertEqual(self.refused("web", *good), [])
        bad = ("a.test.ts::other", "b.test.ts::takes text", "a.test.ts", "a.test.ts:: ", "../../etc/passwd::root")
        self.assertEqual(self.refused("web", *bad), list(bad))

    def test_only_a_test_counts_not_any_text(self):
        bad = ("README.md::Obhijatra", "tracker/features.json::Text", "a.test.ts::takes", "a.test.ts::a group",
               "a.test.ts::first comment", "a.test.ts::second comment", "a.test.ts::left out", "a.test.ts::to do",
               "a.test.ts::inside a string", "a.test.ts::not a test", "web/plain.ts::takes text")
        self.assertEqual(self.refused("web", *bad), list(bad))

    def test_the_test_belongs_to_the_platform(self):
        by_platform = {
            "server": ["server/a_test.go::TestText", "server/a_test.go::keeps text"],
            "web": ["a.test.ts::takes text"],
            "ios": ["a.spec.ts::opens a form::webkit"],
            "android": ["android/app/src/test/ATest.kt::takesText", "android/app/src/androidTest/BTest.kt::takes text"],
        }
        for platform in check.PLATFORMS:
            for owner, evidence in by_platform.items():
                self.assertEqual(self.refused(platform, *evidence), [] if platform == owner else evidence, (platform, owner))
        self.assertEqual(len(self.refused("ios", "a.spec.ts::opens a form", "a.test.ts::takes text::webkit")), 2)
        bad = ["server/a_test.go::TestMain", "server/a_test.go::helper", "server/a_test.go::TestOld", "server/a.go::TestText"]
        self.assertEqual(self.refused("server", *bad), bad)
        bad = ["android/app/src/test/ATest.kt::helper", "android/app/src/test/ATest.kt::left out",
               "android/app/src/main/ATest.kt::takesText"]
        self.assertEqual(self.refused("android", *bad), bad)

    def test_a_skipped_test_does_not_count(self):
        good = [f"server/skip_test.go::{title}" for title in ("TestParts", "part", "TestNeedsLinux")]
        bad = [f"server/skip_test.go::{title}" for title in ("TestSkipped", "inside", "TestNow", "TestFormat", "skipped part")]
        self.assertEqual(self.refused("server", *good, *bad), bad)
        good = [f"skip.spec.ts::{title}" for title in ("no option", "beside", "after")]
        bad = [f"skip.spec.ts::{title}" for title in (
            "in skip", "in fixme", "in skip each", "in skipIf", "in a group with an option", "option", "nested option",
            "option %i", "chained", "deeper", "at the end")]
        self.assertEqual(self.refused("web", *good, *bad), bad)
        self.assertEqual(self.refused("ios", *(f"{item}::webkit" for item in good + bad)), [f"{item}::webkit" for item in bad])
        bad = [f"android/app/src/test/CTest.kt::{title}" for title in ("inIgnoredClass", "inInnerClass", "ignored")]
        self.assertEqual(self.refused("android", "android/app/src/test/CTest.kt::beside", *bad), bad)

    def test_reason_and_status(self):
        self.entry["reasons"] = {}
        self.assertEqual(self.problems(), ["KES-0001: server is not-applicable without a reason"])
        self.entry = check.new_entry(ROW) | {"web": "done"}
        self.assertEqual(self.problems(), ["KES-0001: web has no valid status"])

    def test_renamed_feature(self):
        self.entry["name"] = "Other"
        self.assertEqual(self.problems(), ["KES-0001: name differs from the register"])


if __name__ == "__main__":
    unittest.main()
