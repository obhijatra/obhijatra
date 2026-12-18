# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Seeded traps and controls for the engine boundary check (tools/ci/check_engine_boundary.py).

Each trap writes one bad file into a small made-up repository and must make the check fail with
the expected message; each control must pass. The made-up files exist only while a test runs.
"""

import pathlib
import shutil
import subprocess
import sys
import tempfile
import unittest
from unittest import mock

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

import check_engine_boundary  # noqa: E402

PACKAGE = "org." + "javarosa"  # written in two parts so this file never looks like a use of JavaRosa
LIBRARY = "org.getodk:" + "javarosa"

TABLE = f"""# Engine touchpoints
<!-- touchpoints:begin -->
| Class | Why |
|---|---|
| `{PACKAGE}.core.model.FormDef` | parsed form |
| `{PACKAGE}.form.api.FormEntryController` | navigation |
<!-- touchpoints:end -->
"""

GOOD_MAIN = f"""package io.github.obhijatra.app.engine.javarosa

import io.github.obhijatra.app.engine.api.FormEngine
import {PACKAGE}.core.model.FormDef
import {PACKAGE}.form.api.FormEntryController

internal fun event(): Int = FormEntryController.EVENT_QUESTION
"""

GOOD_BUILD = f"""plugins {{
    alias(libs.plugins.kotlin.jvm)
}}

dependencies {{
    api(project(":engine:api"))
    // JavaRosa is `implementation` only: its types must not reach other modules.
    implementation("{LIBRARY}") {{
        version {{ strictly(libs.versions.javarosa.get()) }}
    }}
}}
"""

APP_BUILD = """dependencies {
    // The app wires the engine; JavaRosa itself stays inside :engine:javarosa.
    implementation(project(":engine:javarosa"))
}
"""

CATALOGUE = """[versions]
javarosa = "7.0.1"

[libraries]
junit = { module = "junit:junit", version = "4.13.2" }
"""

OUTSIDE = "android/engine/api/src/main/kotlin/io/github/obhijatra/app/engine/api/Trap.kt"
MAIN = "android/engine/javarosa/src/main/kotlin/io/github/obhijatra/app/engine/javarosa/Engine.kt"
BUILD = "android/engine/javarosa/build.gradle.kts"
APP = "android/app/build.gradle.kts"
TOML = "android/gradle/libs.versions.toml"
LEAK = "could hand JavaRosa"


def write(root, files):
    for relative, text in files.items():
        if text is None:
            continue
        path = root / relative
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(text, encoding="utf-8")


class EngineBoundaryTests(unittest.TestCase):
    def run_check(self, extra=None, table=TABLE, main=GOOD_MAIN, build=GOOD_BUILD):
        with tempfile.TemporaryDirectory() as folder:
            root = pathlib.Path(folder)
            files = {"ENGINE-TOUCHPOINTS.md": table, MAIN: main, BUILD: build, APP: APP_BUILD, TOML: CATALOGUE}
            files.update(extra or {})
            write(root, files)
            problems, _, _ = check_engine_boundary.check(root)
            return problems

    def assert_trap(self, problems, expected):
        self.assertTrue(problems, "the trap passed; it must fail")
        self.assertTrue(any(expected in line for line in problems), f"no '{expected}' in {problems}")

    # ---- Controls: these must pass ----
    def test_control_good_tree_passes(self):
        self.assertEqual(self.run_check(), [])

    def test_control_prose_and_own_package_pass(self):
        text = ("package io.github.obhijatra.app.engine.api\n"
                "// The facade hides JavaRosa; see :engine:javarosa and io.github.obhijatra.app.engine.javarosa.\n"
                "val javarosaVersion = \"7.0.1\"\nval other = \"org.javarosax.Thing\"\n")
        self.assertEqual(self.run_check({OUTSIDE: text}), [])

    def test_control_tests_of_the_allowed_module_are_not_in_the_table(self):
        test = f"import {PACKAGE}.core.model.QuestionDef\n"
        path = "android/engine/javarosa/src/test/kotlin/io/github/obhijatra/app/engine/javarosa/T.kt"
        self.assertEqual(self.run_check({path: test}), [])

    def test_control_markdown_and_python_are_not_scanned(self):
        self.assertEqual(self.run_check({"docs/notes.md": f"{PACKAGE}.core", "tools/x.py": f"'{PACKAGE}'"}), [])

    def test_control_test_code_may_name_the_downloaded_forms(self):
        path = "android/engine/javarosa/src/test/kotlin/io/github/obhijatra/app/engine/javarosa/Forms.kt"
        text = 'val names = listOf("whova_form.xml", "child_vaccination_VOL_tool_v12.xml")\n'
        self.assertEqual(self.run_check({path: text}), [])

    # ---- Traps outside android/engine/javarosa/src: each must fail ----
    def test_trap_import(self):
        problems = self.run_check({OUTSIDE: f"import {PACKAGE}.core.model.FormDef\n"})
        self.assert_trap(problems, "names JavaRosa's package")

    def test_trap_wildcard_import(self):
        path = "android/app/src/main/java/io/github/obhijatra/app/Trap.kt"
        self.assert_trap(self.run_check({path: f"import {PACKAGE}.core.model.*\n"}), "names JavaRosa's package")

    def test_trap_import_alias(self):
        text = f"import {PACKAGE}.form.api.FormEntryController as Controller\n"
        self.assert_trap(self.run_check({OUTSIDE: text}), "names JavaRosa's package")

    def test_trap_java_static_import(self):
        path = "android/app/src/main/java/io/github/obhijatra/app/Trap.java"
        text = f"import static {PACKAGE}.form.api.FormEntryController.EVENT_QUESTION;\n"
        self.assert_trap(self.run_check({path: text}), "names JavaRosa's package")

    def test_trap_full_name_without_import(self):
        text = f"val form: {PACKAGE}.core.model.FormDef? = null\n"
        self.assert_trap(self.run_check({OUTSIDE: text}), "names JavaRosa's package")

    def test_trap_full_name_split_over_lines_and_spaces(self):
        text = "val form: org\n    . javarosa.core.model.FormDef? = null\n"
        self.assert_trap(self.run_check({OUTSIDE: text}), "names JavaRosa's package")

    def test_trap_full_name_split_by_a_comment(self):
        text = "val form: org./* hidden */javarosa.core.model.FormDef? = null\n"
        self.assert_trap(self.run_check({OUTSIDE: text}), "names JavaRosa's package")

    def test_trap_backticks(self):
        text = "val form: `org`.`javarosa`.core.model.FormDef? = null\n"
        self.assert_trap(self.run_check({OUTSIDE: text}), "names JavaRosa's package")

    def test_trap_reflection(self):
        text = f'val type = Class.forName("{PACKAGE}.core.model.FormDef")\n'
        self.assert_trap(self.run_check({OUTSIDE: text}), "names JavaRosa's package")

    def test_trap_kotlin_string_constant(self):
        text = f'const val ENGINE_ENTRY = "{PACKAGE}.xform.util.XFormUtils"\n'
        self.assert_trap(self.run_check({OUTSIDE: text}), "names JavaRosa's package")

    def test_trap_unicode_escape(self):
        text = 'val type = Class.forName("org.jav\\u0061rosa.core.model.FormDef")\n'
        self.assert_trap(self.run_check({OUTSIDE: text}), "names JavaRosa's package")

    def test_trap_resource_path(self):
        text = 'val url = javaClass.getResource("/org/javarosa/core/model/FormDef.class")\n'
        self.assert_trap(self.run_check({OUTSIDE: text}), "names JavaRosa's package")

    def test_trap_spikes_are_not_exempt(self):
        path = "spikes/s-18-1/app/src/main/kotlin/Trap.kt"
        self.assert_trap(self.run_check({path: f"import {PACKAGE}.core.model.FormDef\n"}), "names JavaRosa's package")

    def test_trap_package_folder_named_build_is_still_checked(self):
        path = "android/app/src/main/kotlin/io/github/obhijatra/app/build/Leak.kt"
        self.assert_trap(self.run_check({path: f"import {PACKAGE}.core.model.FormDef\n"}), "names JavaRosa's package")

    def test_trap_folder_named_node_modules_is_still_checked(self):
        path = "android/app/src/main/kotlin/node_modules/Leak.kt"
        self.assert_trap(self.run_check({path: f"import {PACKAGE}.core.model.FormDef\n"}), "names JavaRosa's package")

    def test_trap_project_nested_inside_the_allowed_module(self):
        extra = {
            "android/engine/javarosa/leak/build.gradle.kts": f'dependencies {{\n    api("{LIBRARY}:7.0.1")\n}}\n',
            "android/engine/javarosa/leak/src/main/kotlin/L.kt": f"import {PACKAGE}.core.model.QuestionDef\n",
        }
        problems = self.run_check(extra)
        self.assert_trap(problems, "leak/build.gradle.kts: asks for the JavaRosa library")
        self.assert_trap(problems, "leak/src/main/kotlin/L.kt: names JavaRosa's package")

    def test_trap_library_in_another_build_file(self):
        path = "android/feature/formentry/build.gradle.kts"
        text = f'dependencies {{\n    implementation("{LIBRARY}:7.0.1")\n}}\n'
        self.assert_trap(self.run_check({path: text}), "asks for the JavaRosa library")

    def test_trap_catalogue_alias_in_another_build_file(self):
        text = "dependencies {\n    implementation(libs.javarosa)\n}\n"
        self.assert_trap(self.run_check({APP: text}), "asks for the JavaRosa library")

    def test_trap_catalogue_entry_under_another_name(self):
        catalogue = CATALOGUE + f'odk-engine = {{ module = "{LIBRARY}", version.ref = "javarosa" }}\n'
        app = "dependencies {\n    implementation(libs.odk.engine)\n}\n"
        self.assert_trap(self.run_check({TOML: catalogue, APP: app}), f"{TOML}: asks for the JavaRosa library")

    def test_trap_catalogue_entry_with_group_and_name(self):
        catalogue = CATALOGUE + 'odk-engine = { group = "org.getodk", name = "javarosa", version = "7.0.1" }\n'
        self.assert_trap(self.run_check({TOML: catalogue}), f"{TOML}: asks for the JavaRosa library")

    def test_trap_named_argument_coordinate(self):
        text = 'dependencies {\n    implementation(group = "org.getodk", name = "javarosa", version = "7.0.1")\n}\n'
        self.assert_trap(self.run_check({APP: text}), "asks for the JavaRosa library")

    def test_trap_coordinate_in_build_logic_code(self):
        path = "android/build-logic/src/main/kotlin/io/github/obhijatra/buildlogic/Engine.kt"
        text = f'fun add(project: Project) = project.dependencies.add("implementation", "{LIBRARY}:7.0.1")\n'
        self.assert_trap(self.run_check({path: text}), "asks for the JavaRosa library")

    def test_trap_group_and_name_in_that_order_in_settings(self):
        path = "android/settings.gradle.kts"
        text = 'dependencyResolutionManagement {\n    versionCatalogs {\n        create("odk") {\n' \
               '            library("engine", "org.getodk", "javarosa").version("7.0.1")\n        }\n    }\n}\n'
        self.assert_trap(self.run_check({path: text}), "asks for the JavaRosa library")

    # ---- Traps in android/engine/javarosa/build.gradle.kts: JavaRosa must not reach other modules ----
    def test_trap_api_declaration(self):
        build = GOOD_BUILD.replace(f'implementation("{LIBRARY}")', f'api("{LIBRARY}")')
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_api_as_a_string(self):
        build = GOOD_BUILD.replace(f'implementation("{LIBRARY}")', f'"api"("{LIBRARY}")')
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_add_to_api(self):
        build = GOOD_BUILD + f'dependencies {{\n    add("api", "{LIBRARY}:7.0.1")\n}}\n'
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_api_with_group_and_name(self):
        build = GOOD_BUILD + 'dependencies {\n    api(group = "org.getodk", name = "javarosa", version = "7.0.1")\n}\n'
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_api_extends_from_implementation(self):
        build = GOOD_BUILD + "configurations.api { extendsFrom(configurations.implementation.get()) }\n"
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_configurations_api_accessor(self):
        build = GOOD_BUILD + (
            "configurations.api { dependencies.addAll(configurations.implementation.get().dependencies) }\n"
        )
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_configurations_api_get(self):
        build = GOOD_BUILD + (
            "configurations . api.get().dependencies.addAll(configurations.implementation.get().dependencies)\n"
        )
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_api_configuration_name(self):
        build = GOOD_BUILD + 'dependencies {\n    add(sourceSets.main.get().apiConfigurationName, "x:y:1")\n}\n'
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_control_gradle_package_name_in_the_allowed_build_file_passes(self):
        build = "import org.gradle.api.tasks.testing.logging.TestExceptionFormat\n" + GOOD_BUILD
        self.assertEqual(self.run_check(build=build), [])

    def test_trap_java_plugin_api_constant(self):
        build = GOOD_BUILD + (
            "configurations.getByName(JavaPlugin.API_CONFIGURATION_NAME)"
            ".dependencies.addAll(configurations.implementation.get().dependencies)\n"
        )
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_java_plugin_api_constant_by_full_name(self):
        build = GOOD_BUILD + (
            "configurations.getByName(org.gradle.api.plugins.JavaPlugin.API_ELEMENTS_CONFIGURATION_NAME)"
            ".dependencies.addAll(configurations.implementation.get().dependencies)\n"
        )
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_java_plugin_api_constant_imported_under_another_name(self):
        build = "import org.gradle.api.plugins.JavaPlugin.COMPILE_ONLY_API_CONFIGURATION_NAME as X\n" + GOOD_BUILD + (
            "configurations.getByName(X).dependencies.addAll(configurations.implementation.get().dependencies)\n"
        )
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_api_elements_configuration_name(self):
        build = GOOD_BUILD + 'dependencies {\n    add(sourceSets.main.get().apiElementsConfigurationName, "x:y:1")\n}\n'
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_compile_only_api_configuration_name(self):
        build = GOOD_BUILD + (
            'dependencies {\n    add(sourceSets.main.get().compileOnlyApiConfigurationName, "x:y:1")\n}\n'
        )
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_dependencies_dot_api(self):
        build = GOOD_BUILD + "dependencies.api(configurations.implementation.get().dependencies.first())\n"
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_runtime_elements_marked_as_api(self):
        build = GOOD_BUILD + (
            "configurations.runtimeElements { attributes { attribute(Usage.USAGE_ATTRIBUTE, "
            "objects.named(Usage.JAVA_API)) } }\n"
        )
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_api_in_other_letter_case(self):
        build = GOOD_BUILD + 'dependencies {\n    add("API".lowercase(), "x:y:1")\n}\n'
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_control_ordinary_build_file_wording_passes(self):
        build = GOOD_BUILD + (
            "// One lockfile per JavaRosa version: gradle.lockfile and gradle-javarosa-7.0.0.lockfile.\n"
            "val dir = layout.projectDirectory.dir(\"src\").asFile.apply { }\n"
            "tasks.test { exclude(\"**/*.tmp\") }\n"
        )
        self.assertEqual(self.run_check(build=build), [])

    def test_trap_web_address_in_quotes_cannot_hide_code(self):
        build = GOOD_BUILD + 'val docs = "https://getodk.org"; dependencies { api("x:y:1") }\n'
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_file_patterns_in_quotes_cannot_hide_code(self):
        build = GOOD_BUILD + (
            'tasks.test { exclude("**/*Trap*") }\n'
            f'dependencies {{ add("x", "{LIBRARY}:7.0.1") }}\n'
            "/** End of file. */\n"
        )
        self.assert_trap(self.run_check(build=build), "names JavaRosa other than as implementation")

    def test_trap_escaped_slashes_cannot_hide_code(self):
        build = GOOD_BUILD + 'val s = "\\u002F\\u002F"; dependencies { api("x:y:1") }\n'
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_api_in_a_comment(self):
        build = GOOD_BUILD + "// TODO: move this to api later\n"
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_package_named_in_the_allowed_build_file(self):
        build = GOOD_BUILD + f'val engineClass = "{PACKAGE}.core.model.FormDef"\n'
        self.assert_trap(self.run_check(build=build), "build.gradle.kts: names JavaRosa's package")

    def test_trap_other_modules_configured_from_the_engine_build_file(self):
        build = GOOD_BUILD + (
            'rootProject.subprojects { plugins.withId("com.android.application") { dependencies { '
            f'implementation("{LIBRARY}") }} }} }}\n'
        )
        self.assert_trap(self.run_check(build=build), "reaching other projects")

    def test_trap_another_project_named_from_the_engine_build_file(self):
        build = GOOD_BUILD + (
            'project(":app") { configurations["implementation"].dependencies'
            '.addAll(configurations["implementation"].dependencies) }\n'
        )
        self.assert_trap(self.run_check(build=build), "reaching other projects")

    def test_trap_build_logic_pulled_in_from_another_file(self):
        build = GOOD_BUILD + 'apply(from = "exports.gradle.kts")\n'
        self.assert_trap(self.run_check(build=build), "reaching other projects")

    def test_trap_plugin_applied_by_hand(self):
        build = GOOD_BUILD + 'plugins . apply("obhijatra.exports")\n'
        self.assert_trap(self.run_check(build=build), "reaching other projects")

    def test_trap_gradle_project_callback(self):
        build = GOOD_BUILD + "gradle.projectsEvaluated { }\n"
        self.assert_trap(self.run_check(build=build), "reaching other projects")

    def test_trap_build_script_under_src(self):
        extra = {
            "android/engine/javarosa/src/deps.gradle.kts": f'dependencies {{\n    add("api", "{LIBRARY}:7.0.1")\n}}\n',
        }
        self.assert_trap(self.run_check(extra), "src/deps.gradle.kts: asks for the JavaRosa library")

    def test_trap_project_nested_under_src(self):
        extra = {
            "android/engine/javarosa/src/leak/build.gradle.kts": f'dependencies {{\n    api("{LIBRARY}:7.0.1")\n}}\n',
            "android/engine/javarosa/src/leak/src/main/kotlin/L.kt": f"import {PACKAGE}.core.model.QuestionDef\n",
        }
        problems = self.run_check(extra)
        self.assert_trap(problems, "src/leak/build.gradle.kts: asks for the JavaRosa library")
        self.assert_trap(problems, "src/leak/src/main/kotlin/L.kt: names JavaRosa's package")

    def test_trap_build_file_under_src_test(self):
        extra = {
            "android/engine/javarosa/src/test/build.gradle.kts": f'dependencies {{\n    api("{LIBRARY}:7.0.1")\n}}\n',
        }
        self.assert_trap(self.run_check(extra), "src/test/build.gradle.kts: asks for the JavaRosa library")

    def test_trap_compile_only_api(self):
        build = GOOD_BUILD + f'dependencies {{\n    compileOnlyApi("{LIBRARY}:7.0.1")\n}}\n'
        self.assert_trap(self.run_check(build=build), LEAK)

    def test_trap_catalogue_alias_in_the_allowed_build_file(self):
        build = GOOD_BUILD.replace(f'implementation("{LIBRARY}")', "implementation(libs.javarosa)")
        self.assert_trap(self.run_check(build=build), "names JavaRosa other than as implementation")

    # ---- Traps inside android/engine/javarosa/src (outside src/test): the touchpoint table ----
    def test_trap_class_missing_from_table(self):
        main = GOOD_MAIN + f"import {PACKAGE}.form.api.FormEntryModel\n"
        self.assert_trap(self.run_check(main=main), "does not list")

    def test_trap_full_name_missing_from_table(self):
        main = GOOD_MAIN + f"internal val model: {PACKAGE}.form.api.FormEntryModel? = null\n"
        self.assert_trap(self.run_check(main=main), "does not list")

    def test_trap_comment_inside_an_import(self):
        main = GOOD_MAIN + "import org./*x*/javarosa.core.model.QuestionDef\n"
        self.assert_trap(self.run_check(main=main), "does not list")

    def test_trap_other_source_folder_of_the_module(self):
        path = "android/engine/javarosa/src/extra/kotlin/X.kt"
        text = f"import {PACKAGE}.core.model.QuestionDef\nval q: QuestionDef? = null\n"
        self.assert_trap(self.run_check({path: text}), "does not list")

    def test_trap_wildcard_inside_allowed_module(self):
        main = GOOD_MAIN + f"import {PACKAGE}.core.model.*\n"
        self.assert_trap(self.run_check(main=main), "wildcard import")

    def test_trap_table_lists_unused_class(self):
        table = TABLE.replace("<!-- touchpoints:end -->",
                              f"| `{PACKAGE}.core.model.QuestionDef` | not used |\n<!-- touchpoints:end -->")
        self.assert_trap(self.run_check(table=table), "no longer uses")

    def test_trap_table_lists_a_package(self):
        table = TABLE.replace("<!-- touchpoints:end -->", f"| `{PACKAGE}.core` | a package |\n<!-- touchpoints:end -->")
        self.assert_trap(self.run_check(table=table), "not a class name")

    def test_trap_table_without_markers_stops_the_check(self):
        with self.assertRaises(SystemExit):
            self.run_check(table=TABLE.replace("<!-- touchpoints:begin -->", ""))

    def test_trap_missing_table_stops_the_check(self):
        with self.assertRaises(SystemExit):
            self.run_check({"ENGINE-TOUCHPOINTS.md": None}, table=None)

    # ---- Traps: a copy of a downloaded public test form ----
    def test_trap_downloaded_form_by_name(self):
        path = "android/engine/javarosa/src/test/resources/smoketests/whova_form.xml"
        self.assert_trap(self.run_check({path: "<h:html/>\n"}), "has the name of a public test form")

    def test_trap_downloaded_form_by_name_in_other_letter_case(self):
        self.assert_trap(self.run_check({"docs/Child_Vaccination_VOL_tool_v12.XML": "x\n"}),
                         "has the name of a public test form")

    def test_trap_downloaded_form_by_fingerprint(self):
        # The real forms are never written here; a made-up file stands in for one, by patching the list.
        stand_in = b"<h:html>invented stand-in</h:html>\n"
        fingerprint = {(len(stand_in), check_engine_boundary.git_blob_sha1(stand_in))}
        with mock.patch.object(check_engine_boundary, "TEST_FORM_FINGERPRINTS", fingerprint):
            with tempfile.TemporaryDirectory() as folder:
                root = pathlib.Path(folder)
                write(root, {"ENGINE-TOUCHPOINTS.md": TABLE, MAIN: GOOD_MAIN, BUILD: GOOD_BUILD})
                (root / "docs").mkdir()
                (root / "docs" / "renamed.xml").write_bytes(stand_in)
                problems, _, _ = check_engine_boundary.check(root)
        self.assert_trap(problems, "docs/renamed.xml: is a copy of a public test form")

    def test_git_blob_sha1_matches_git(self):
        # Value printed by `git hash-object` for "hello" plus a line break.
        self.assertEqual(check_engine_boundary.git_blob_sha1(b"hello\n"), "ce013625030ba8dba906f756967f9e9ca394464a")

    # ---- In a git working copy, git's list of files decides ----
    @unittest.skipUnless(shutil.which("git"), "git is not installed")
    def test_git_lists_a_committed_file_inside_a_build_folder(self):
        with tempfile.TemporaryDirectory() as folder:
            root = pathlib.Path(folder)
            subprocess.run(["git", "init", "-q", str(root)], check=True)
            leak = "android/app/src/main/kotlin/io/github/obhijatra/app/build/Leak.kt"
            output = "android/app/build/generated/Generated.kt"
            write(root, {"ENGINE-TOUCHPOINTS.md": TABLE, MAIN: GOOD_MAIN, BUILD: GOOD_BUILD, ".gitignore": "build/\n",
                         leak: f"import {PACKAGE}.core.model.FormDef\n",
                         output: f"import {PACKAGE}.core.model.FormDef\n"})
            subprocess.run(["git", "-C", str(root), "add", "-f", leak], check=True)
            problems, _, _ = check_engine_boundary.check(root)
        # The committed file is caught; build output that git ignores (and so is never committed) is not read.
        self.assert_trap(problems, f"{leak}: names JavaRosa's package")
        self.assertFalse(any(output in line for line in problems), problems)

    def test_main_exit_codes(self):
        with tempfile.TemporaryDirectory() as folder:
            self.assertEqual(check_engine_boundary.main(["--root", folder]), 2)
            root = pathlib.Path(folder)
            write(root, {"ENGINE-TOUCHPOINTS.md": TABLE, MAIN: GOOD_MAIN, BUILD: GOOD_BUILD})
            self.assertEqual(check_engine_boundary.main(["--root", folder]), 0)
            write(root, {OUTSIDE: f"import {PACKAGE}.core.model.FormDef\n"})
            self.assertEqual(check_engine_boundary.main(["--root", folder]), 1)


if __name__ == "__main__":
    unittest.main()
