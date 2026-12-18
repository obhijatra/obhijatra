#!/usr/bin/env python3
# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Engine boundary check (ADR-18 D2.2; the import and touchpoint parts of test plan CF-07; Wave 1 step 1).

Plain English: JavaRosa, ODK's form engine, may be used only by the code in android/engine/javarosa/src
and asked for only by android/engine/javarosa/build.gradle.kts. This check FAILS if
1. a Kotlin, Java or Gradle file anywhere else names JavaRosa's package (org.javarosa) in a way its
   text shows. "Anywhere else" means anything but Kotlin or Java code in a source set's kotlin or java
   folder under android/engine/javarosa/src, so a build script under src, or a project nested in the
   module, counts as elsewhere. The ways it is caught: an import
   (also `import ... as X`, wildcards and Java's `import static`), a full name in code (also split by
   spaces, line breaks, comments or backticks), a string such as Class.forName("org.javarosa..."), a
   resource path "org/javarosa/...", a \\u escape that spells it, or a comment (write "JavaRosa" in prose);
2. any of those files, or a version catalogue (*.toml), asks for the JavaRosa library:
   "org.getodk:javarosa", the group "org.getodk" with the name "javarosa" (named or in that order), or
   the catalogue alias libs.javarosa;
3. android/engine/javarosa/build.gradle.kts could hand JavaRosa to other modules. The whole file is read,
   comments and quoted text included, so a web address or a file pattern in quotes cannot hide code.
   There, JavaRosa may be named only as implementation("org.getodk:javarosa"), and its package is never
   named. Once the one allowed line api(project(":engine:api")) and Gradle's own package name
   org.gradle.api are set aside, the letters "api" and "elements" and the word "extendsFrom" never
   appear in any letter case, even inside longer names (so api(...), "api", configurations.api,
   dependencies.api, apiElements, compileOnlyApi, apiConfigurationName, JavaPlugin.API_CONFIGURATION_NAME
   and Usage.JAVA_API are all refused). The file also never reaches other projects or pulls in build
   logic from elsewhere: rootProject, subprojects, allprojects, project, parent, buildscript,
   evaluationDependsOn, pluginManager, a top-level apply, plugins.apply and Gradle's project callbacks
   (such as gradle.projectsEvaluated) are refused. Rule 1 stays the
   backstop: even if JavaRosa did reach another module, that module's code could not name it;
4. android/engine/javarosa's own code (its Kotlin and Java code under src, except its tests in src/test)
   uses a wildcard import of JavaRosa or a JavaRosa class that ENGINE-TOUCHPOINTS.md does not list in
   its checked table, or the table lists a class that this code no longer uses;
5. the repository holds a copy of either public form that the engine tests download
   (whova_form.xml or child_vaccination_VOL_tool_v12.xml), found by file name or by git's fingerprint
   of the file: CLAUDE.md rule 8 allows them only as downloads, never committed.

Which files: in a git working copy, every file git lists (committed, staged, or new and not ignored),
so a committed file is checked even inside a folder named build or node_modules. Without git (the unit
tests), every file under --root except the .git folder.

Known gaps, stated rather than hidden: it reads text, so a name assembled at run time from pieces (for
example "org." + "javarosa", or a string template) is not caught, and neither is a configuration name
assembled at run time from pieces in the build file (such as "a" + "pi"); build logic in other files
(the root build file, settings, or a plug-in in build-logic) can still change this module's
configurations without the text showing it here. The complete check, on what every other project and build
variant actually resolves and declares, is the build's engineBoundaryGate (android/build-logic, Wave 1
step 2), and this text check stays as the early warning; a changed or renamed copy of a
test form is not caught; inside android/engine/javarosa a class used only through an inferred type is
caught only because that module names every JavaRosa type it uses (ENGINE-TOUCHPOINTS.md). JavaRosa
methods, and a check on the compiled code, come with S-18-2 (Wave 1 step 6); the build's javaRosaPin gate
(Wave 1 step 2) checks that JavaRosa is pinned with `strictly` and ships at exactly that version.

Exit codes: 0 no problems; 1 problems found; 2 the check could not run (for example no table, or git
failed).
"""

import argparse
import hashlib
import os
import pathlib
import re
import subprocess
import sys

MODULE = "android/engine/javarosa/"
ALLOWED_SOURCE_ROOT = MODULE + "src/"
TEST_ROOT = MODULE + "src/test/"
ALLOWED_BUILD_FILE = MODULE + "build.gradle.kts"
TOUCHPOINTS = "ENGINE-TOUCHPOINTS.md"
BEGIN = "<!-- touchpoints:begin -->"
END = "<!-- touchpoints:end -->"
SOURCE_SUFFIXES = (".kt", ".kts", ".java", ".gradle", ".groovy")
CATALOGUE_SUFFIX = ".toml"

# The two public forms the engine tests download (owner's decision, 18 December 2026), by lower-case
# file name, and by (size in bytes, git blob SHA-1) as read from JavaRosa at commit 297297fe3c23.
TEST_FORM_NAMES = {"whova_form.xml", "child_vaccination_vol_tool_v12.xml"}
TEST_FORM_FINGERPRINTS = {
    (1_570_007, "cf4f54c9cfd0580a661b93233ebc0525198effc2"),
    (65_330, "f24899221abd5ae3aa1f09717a36bc38fa8322e1"),
}

UNICODE_ESCAPE = re.compile(r"\\u+([0-9A-Fa-f]{4})")  # Java also accepts \uu0061
BLOCK_COMMENT = re.compile(r"/\*.*?\*/", re.S)
LINE_COMMENT = re.compile(r"//[^\n]*")
AROUND_DOT = re.compile(r"\s*\.\s*")
PACKAGE = re.compile(r"(?<![\w$])org[./]javarosa(?![\w$])")
LIBRARY = re.compile(
    r"org\.getodk\s*:\s*javarosa(?![\w$-])"
    r"|[\"']org\.getodk[\"']\s*,\s*(?:name\s*=\s*)?[\"']javarosa[\"']"
    r"|(?<![\w$.])libs\.javarosa(?![\w$])"
)
GROUP = re.compile(r"(?<![\w$])group\s*[=:]\s*[\"']org\.getodk[\"']")
NAME = re.compile(r"(?<![\w$])name\s*[=:]\s*[\"']javarosa[\"']")
# A dot may come before these two: with comments kept, a comment's closing full stop joins the next line, and
# reaching another project's dependencies is refused separately (CROSS_PROJECT).
ALLOWED_DECLARATION = re.compile(r"(?<![\w$])implementation\s*\(\s*\"org\.getodk:javarosa\"\s*\)")
FACADE_ON_API = re.compile(r"(?<![\w$])api\s*\(\s*project\s*\(\s*\":engine:api\"\s*\)\s*\)")
GRADLE_API_PACKAGE = re.compile(r"(?<![\w$.])org\.gradle\.api\.")
# Rule 3 refuses any spelling of the api route by refusing the letters themselves: after the facade line
# and Gradle's package name are removed, "api", "elements" and "extendsFrom" may not appear in any case.
EXPORT = re.compile(r"api|elements|extendsfrom", re.I)
# Rule 3 also refuses reaching other projects, or pulling in build logic, from the engine's build file.
CROSS_PROJECT = re.compile(
    r"(?<![\w$])(?:rootProject|subprojects|allprojects|evaluationDependsOn|pluginManager|buildscript)(?![\w$])"
    r"|(?<![\w$.])(?:project|parent|apply)(?![\w$])"
    r"|(?<![\w$])plugins\s*\.\s*apply(?![\w$])"
    r"|(?<![\w$])gradle\s*\.\s*(?:projectsEvaluated|projectsLoaded|afterProject|beforeProject|lifecycle"
    r"|includedBuilds?|settingsEvaluated|add\w*Listener)(?![\w$])"
)
# Module code: Kotlin or Java source directly inside one of the module's source sets. Any other file under
# android/engine/javarosa (a build script under src/, or a project nested inside the module) counts as
# outside, so it may neither name JavaRosa nor ask for the library.
MODULE_CODE = re.compile(r"^android/engine/javarosa/src/[^/]+/(?:kotlin|java)/.+\.(?:kt|java)$")
IMPORT = re.compile(
    r"^[ \t]*import[ \t]+(?:static[ \t]+)?(org\.javarosa(?:\.[\w$]+)*?)(\.\*)?"
    r"(?:[ \t]+as[ \t]+[\w$]+)?[ \t]*;?[ \t]*$",
    re.M,
)
FULL_NAME = re.compile(r"(?<![\w$.])org\.javarosa(?:\.[\w$]+)+")
TABLE_ROW = re.compile(r"^\|\s*`(org\.javarosa(?:\.[\w$]+)+)`\s*\|", re.M)


def decode(text):
    return UNICODE_ESCAPE.sub(lambda match: chr(int(match.group(1), 16)), text).replace("`", "")


def without_comments(text):
    return LINE_COMMENT.sub(" ", BLOCK_COMMENT.sub(" ", text))


def views(text):
    """Two normalised views of a file (comments kept, comments removed); a name found in either counts."""
    decoded = decode(text)
    return [AROUND_DOT.sub(".", decoded), AROUND_DOT.sub(".", without_comments(decoded))]


def asks_for_library(view):
    return bool(LIBRARY.search(view) or (GROUP.search(view) and NAME.search(view)))


def listed_files(root):
    """Relative paths of the files to check: what git lists in a git working copy, otherwise everything."""
    if (root / ".git").exists():
        command = ["git", "-C", str(root), "ls-files", "-z", "--cached", "--others", "--exclude-standard"]
        try:
            output = subprocess.run(command, check=True, capture_output=True).stdout
        except (OSError, subprocess.CalledProcessError) as error:
            raise SystemExit(f"git could not list the files ({error})")
        names = {name for name in output.decode("utf-8", "surrogateescape").split("\0") if name}
        return sorted(name for name in names if (root / name).is_file())
    found = []
    for directory, subdirectories, files in os.walk(root):
        subdirectories[:] = sorted(name for name in subdirectories if name != ".git")
        for name in sorted(files):
            found.append(pathlib.Path(directory, name).relative_to(root).as_posix())
    return found


def read(path):
    return path.read_text(encoding="utf-8", errors="replace")


def git_blob_sha1(data):
    return hashlib.sha1(b"blob %d\0" % len(data) + data, usedforsecurity=False).hexdigest()


def downloaded_form_problem(root, relative):
    """A message if the file is a copy of one of the downloaded public test forms, otherwise None."""
    if relative.rsplit("/", 1)[-1].lower() in TEST_FORM_NAMES:
        return f"{relative}: has the name of a public test form the engine tests download; never commit it"
    path = root / relative
    size = path.stat().st_size
    if any(size == expected for expected, _ in TEST_FORM_FINGERPRINTS):
        if (size, git_blob_sha1(path.read_bytes())) in TEST_FORM_FINGERPRINTS:
            return f"{relative}: is a copy of a public test form the engine tests download; never commit it"
    return None


def outside_problems(relative, text):
    problems = []
    texts = views(text)
    if any(PACKAGE.search(view) for view in texts):
        problems.append(f"{relative}: names JavaRosa's package (org.javarosa); only Kotlin or Java code in "
                        f"{ALLOWED_SOURCE_ROOT}<source set>/kotlin or /java may use JavaRosa")
    if any(asks_for_library(view) for view in texts):
        problems.append(f"{relative}: asks for the JavaRosa library; only {ALLOWED_BUILD_FILE} may")
    return problems


def snippet(text, match):
    """The text around a match, on one line, so a message shows where it is."""
    return " ".join(text[max(0, match.start() - 30):match.end() + 30].split())


def build_file_problems(text):
    """Rule 3: JavaRosa never reaches other modules through android/engine/javarosa/build.gradle.kts."""
    # Comments and quoted text are kept: stripping comments without knowing about strings would let a "//"
    # or "/*" inside quotes hide real code.
    code = AROUND_DOT.sub(".", decode(text))
    problems = []
    if PACKAGE.search(code):
        problems.append(f"{ALLOWED_BUILD_FILE}: names JavaRosa's package (org.javarosa); only Kotlin or Java code "
                        f"in {ALLOWED_SOURCE_ROOT}<source set>/kotlin or /java may use JavaRosa")
    if asks_for_library(ALLOWED_DECLARATION.sub(" ", code)):
        problems.append(f"{ALLOWED_BUILD_FILE}: names JavaRosa other than as implementation(\"org.getodk:javarosa\"); "
                        "use exactly that, so JavaRosa never reaches other modules")
    rest = GRADLE_API_PACKAGE.sub(" ", FACADE_ON_API.sub(" ", code))
    found = EXPORT.search(rest)
    if found:
        problems.append(f"{ALLOWED_BUILD_FILE}: could hand JavaRosa to other modules (found \"{found.group(0)}\" in "
                        f"\"{snippet(rest, found)}\"); apart from api(project(\":engine:api\")) and Gradle's "
                        "package name org.gradle.api, the letters \"api\" and \"elements\" and the word "
                        "extendsFrom may not appear in any letter case, even inside longer names or comments")
    reach = CROSS_PROJECT.search(rest)
    if reach:
        problems.append(f"{ALLOWED_BUILD_FILE}: could hand JavaRosa to other modules by reaching other projects or "
                        f"pulling in build logic (found \"{reach.group(0)}\" in \"{snippet(rest, reach)}\"); "
                        "say \"module\" in comments instead of \"project\"")
    return problems


def references(text):
    """JavaRosa names used by one source file: (imported or written names, wildcard imports)."""
    found, wildcards = set(), set()
    for view in views(text):
        for match in IMPORT.finditer(view):
            if match.group(2):
                wildcards.add(match.group(1) + ".*")
            else:
                found.add(match.group(1))
        found.update(FULL_NAME.findall(IMPORT.sub("", view)))
    return found, sorted(wildcards)


def covered(reference, entry):
    return reference == entry or reference.startswith(entry + ".")


def load_table(root):
    path = pathlib.Path(root, TOUCHPOINTS)
    if not path.is_file():
        raise SystemExit(f"{TOUCHPOINTS} is missing; it lists every JavaRosa class the app uses (ADR-18 D2.2)")
    text = read(path)
    if text.count(BEGIN) != 1 or text.count(END) != 1 or text.index(BEGIN) > text.index(END):
        raise SystemExit(f"{TOUCHPOINTS}: the checked table must sit between one '{BEGIN}' and one '{END}'")
    table = text[text.index(BEGIN):text.index(END)]
    entries = TABLE_ROW.findall(table)
    problems = []
    for entry in sorted({item for item in entries if entries.count(item) > 1}):
        problems.append(f"{TOUCHPOINTS}: `{entry}` is listed more than once")
    for entry in sorted(set(entries)):
        if not entry.rsplit(".", 1)[-1][:1].isupper():
            problems.append(f"{TOUCHPOINTS}: `{entry}` is not a class name (list classes, not packages)")
    return set(entries), problems


def check(root):
    root = pathlib.Path(root)
    problems = []
    used = {}
    scanned = 0
    for relative in listed_files(root):
        form = downloaded_form_problem(root, relative)
        if form:
            problems.append(form)
        if relative.endswith(CATALOGUE_SUFFIX):
            if any(asks_for_library(view) for view in views(read(root / relative))):
                problems.append(f"{relative}: asks for the JavaRosa library; only {ALLOWED_BUILD_FILE} may")
            continue
        if not relative.endswith(SOURCE_SUFFIXES):
            continue
        scanned += 1
        text = read(root / relative)
        if relative == ALLOWED_BUILD_FILE:
            problems += build_file_problems(text)
        elif not MODULE_CODE.match(relative):
            problems += outside_problems(relative, text)
        elif not relative.startswith(TEST_ROOT):
            found, wildcards = references(text)
            for wildcard in wildcards:
                problems.append(f"{relative}: wildcard import `{wildcard}`; import each JavaRosa class by name")
            for reference in found:
                used.setdefault(reference, relative)
    entries, table_problems = load_table(root)
    problems += table_problems
    for reference, relative in sorted(used.items()):
        if not any(covered(reference, entry) for entry in entries):
            problems.append(f"{relative}: uses `{reference}`, which {TOUCHPOINTS} does not list")
    for entry in sorted(entries):
        if not any(covered(reference, entry) for reference in used):
            problems.append(f"{TOUCHPOINTS}: lists `{entry}`, which {ALLOWED_SOURCE_ROOT} (outside src/test) "
                            "no longer uses")
    return problems, scanned, len(used)


def main(argv=None):
    parser = argparse.ArgumentParser(description="Only android/engine/javarosa may use JavaRosa (ADR-18 D2.2)")
    parser.add_argument("--root", default=".", help="repository root (default: the current folder)")
    args = parser.parse_args(argv)
    try:
        problems, scanned, used = check(pathlib.Path(args.root))
    except SystemExit as stop:
        print(f"Engine boundary check could not run: {stop}", file=sys.stderr)
        return 2
    for line in problems:
        print(line)
    outcome = "no problems." if not problems else f"{len(problems)} problems."
    print(f"Checked {scanned} Kotlin, Java and Gradle files; {used} JavaRosa names used in "
          f"{ALLOWED_SOURCE_ROOT} (outside src/test): {outcome}")
    return 1 if problems else 0


if __name__ == "__main__":
    sys.exit(main())
