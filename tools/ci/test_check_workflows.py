# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial
"""Seeded traps for the workflow rules and the licence-file check."""

import pathlib
import sys
import tempfile
import unittest

sys.path.insert(0, str(pathlib.Path(__file__).resolve().parent))

import check_licence_text  # noqa: E402
import check_workflows  # noqa: E402

GOOD = """
name: Good
on:
  pull_request:
permissions:
  contents: read
jobs:
  build:
    runs-on: ubuntu-24.04
    steps:
      - uses: actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1
      - name: Use a value safely
        env:
          REF: ${{ github.ref }}
        run: echo "$REF"
"""


class WorkflowRuleTests(unittest.TestCase):
    def problems(self, text):
        return check_workflows.check_text("test.yml", text)

    def test_good_workflow_passes(self):
        self.assertEqual(self.problems(GOOD), [])

    def test_trap_unpinned_action(self):
        text = GOOD.replace("@3d3c42e5aac5ba805825da76410c181273ba90b1", "@v7")
        self.assertTrue(any("not pinned" in item for item in self.problems(text)))

    def test_trap_short_sha(self):
        text = GOOD.replace("@3d3c42e5aac5ba805825da76410c181273ba90b1", "@3d3c42e")
        self.assertTrue(any("not pinned" in item for item in self.problems(text)))

    def test_trap_pull_request_target(self):
        text = GOOD.replace("pull_request:", "pull_request_target:")
        self.assertTrue(any("pull_request_target" in item for item in self.problems(text)))

    def test_trap_workflow_run(self):
        text = GOOD.replace("pull_request:", "workflow_run:\n    workflows: [x]")
        self.assertTrue(any("workflow_run" in item for item in self.problems(text)))

    def test_trap_no_permissions(self):
        text = GOOD.replace("permissions:\n  contents: read\n", "")
        self.assertTrue(any("permissions" in item for item in self.problems(text)))

    def test_trap_write_all(self):
        text = GOOD.replace("permissions:\n  contents: read\n", "permissions: write-all\n")
        self.assertTrue(any("too broad" in item for item in self.problems(text)))

    def test_trap_expression_in_run(self):
        text = GOOD.replace('run: echo "$REF"', 'run: echo "${{ github.head_ref }}"')
        self.assertTrue(any("inside a run" in item for item in self.problems(text)))

    def test_trap_secret(self):
        text = GOOD.replace("REF: ${{ github.ref }}", "REF: ${{ secrets.SIGNING_KEY }}")
        self.assertTrue(any("secret" in item for item in self.problems(text)))

    def test_trap_result_lost_in_a_pipe(self):
        for run, lost in (("check | tee -a out", True), ("check |\n  tee out", True), ("check | grep x", False),
                          ("set -o pipefail\ncheck | tee out", False), ("set -euo pipefail\ncheck | tee out", False),
                          ("check | tee out\nset -o pipefail", True), ("# set -o pipefail\ncheck | tee out", True),
                          ("check | sudo tee -a out", True), ("check | /usr/bin/tee out", True), ("check || tee out", True),
                          ("check | sudo -u root \\\n  tee out", True), ("check 2>&1 | cat >> out", True), ("check | cat", True),
                          ("check | sed 's/^/- /' >> out", True), ("check | sort -u >out", True), ("{ check; } |& cat", True),
                          ("set -o pipefail\nset +o pipefail\ncheck | tee out", True), ("set +eo pipefail", True),
                          ("set -o pipefail\ncheck | cat >> out", False), ("check > >(tee -a out)", False),
                          ("check >> out", False), ("cat list | check", False), ("check | grep x 2>/dev/null >&2", False),
                          ("echo x | sha256sum -c - > /dev/null", False), ("check || { cat out; exit 1; }", False),
                          ("check | grep x && cat out > copy", False), ("set +e\ncheck", False),
                          # Signs in quotes, comments and here-texts are not pipes, and do not end one.
                          ('echo "| Name | Size > 3 |" >> out', False), ('printf "| %s | %s |\\n" a b >> out', False),
                          ("check | grep -E 'dog|cat' file", False), ("check | grep dog\\|cat", False),
                          ("echo 'a\n| cat'", False), ("check # | tee out\ntrue", False), ('echo "(a) | cat"', False),
                          ("cat <<'END' >> out\nIt's | tee |\nEND\ncheck", False),
                          ("cat <<'END' >> out\nIt's\nEND\ncheck | tee out", True),
                          # The end word of a here-text can be any word, also in quotes; only a line of its own ends the text.
                          ("cat <<'END-OF-FILE' >> out\nIt's\nEND-OF-FILE\ncheck | tee out\necho 'x'", True),
                          ("cat <<\\EOF >> out\nIt's\nEOF\ncheck | tee out\necho 'x'", True),
                          ("cat <<'END OF FILE' >> out\nIt's\nEND OF FILE\ncheck | tee out\necho 'x'", True),
                          ("cat <<E\"O\"F >> out\nIt's\nEOF\ncheck | tee out\necho 'x'", True),
                          ("cat <<A - <<-B.C >> out\n  A\nIt's\nA\nIt's\n\tB.C\ncheck | tee out\necho 'x'", True),
                          ("cat <<'A-B' >> out\nIt's | tee out\nA-B\necho $((1 << 2)) '| cat'", False),
                          ("true # <<true\ncheck | tee out\ntrue", True),
                          # Signs in the patterns of "case" and in [[ ... ]] are not pipes either, but the commands there count.
                          ('case "$REF" in\n  refs/heads/main|refs/tags/*) echo "publish=true" >> out ;;\nesac', False),
                          ("case $x in (a | cat) echo ;; # It's\n  b|\n  tee) check > out; esac", False),
                          ("case $x in a|b) check | tee out ;; esac", True), ("echo case a in b | tee out", True),
                          ('x="$(case $x in a|b) check | tee out ;; esac)"', True),
                          ("x=$(case $x in a) check | tee out; esac)", True), ("(case b in a) ;; esac\ncheck | tee)", True),
                          ('if [[ "$REF" =~ ^refs/(heads/main|(tags|v)/.*)$ ]]; then echo; fi', False),
                          ('[[ "$REF" =~ ^(main|cat)$ ]]', False), ("[[ $x =~ ^[[:space:]]+(a|cat)$ || $x > a ]]", False),
                          ("[[ $x =~ (a|b) ]] && check | tee out", True), ('[[ "$(check | tee out)" =~ (a|b) ]]', True),
                          ("echo [[ a | tee out ]]", True),
                          # A "#" behind a bracket of a pattern begins no comment.
                          ("[[ $x =~ ^(.*)#(.*)$ ]]\ncheck | tee out\ntrue && [[ $x == a ]]", True),
                          ("[[ $x =~ ^(#|$) ]]\ncheck | tee out\ntrue && [[ $x == a ]]", True),
                          ("set -o pipefail\n[[ $x =~ ^(#|$) ]]\ncheck | tee out", False),
                          ("[[ $x =~ ^(.*)#(.*)$ ]]\ncheck | sort", False),
                          ("shopt -s extglob\necho @(a|b)#x | tee out", True),
                          ("shopt -s extglob\ncase $x in\n  @(a|b)#x) check | tee out ;;\nesac", True),
                          ("case $x in @(a|b)|cat) check ;; esac", False),
                          ("[[ ( $x == a )# it's\n]]\ncheck | tee out\necho 'x'; true && [[ $x == a ]]", True),
                          # A second shell runs the text, without the pipefail of the first.
                          ("set -o pipefail\nsudo bash <<'END'\ncheck | tee out\nEND", True),
                          ("bash <<'END'\nset -o pipefail\ncheck | tee out\nEND", False),
                          ("set -o pipefail\nsudo sh -ec 'check | tee out'", True), ('bash \\\n -c "check | cat"', True),
                          ("bash -c '\nset -o pipefail'\ncheck | tee out", True), ('eval "check | tee out"', True),
                          ("bash -c 'check > out'", False), ("python3 -c 'print(1 | 2 > 3)'", False),
                          ("check | sed 's/;/,/' >> out", True), ("check | awk '{print; n++}' >> out", True),
                          ("check | jq -r '.a | .b; .c' > out", True), ('check | grep "a;b" >> out', True),
                          ("# It's\ncheck | tee out # It's", True), ('echo "a # b"; check | tee out', True),
                          ("echo $'It\\'s' ; check | tee 'out'", True), ("echo \\' ; check | tee 'out'", True),
                          ("echo $(name)#part | tee out", True), ("echo # (a) | tee out", False),
                          ('x="$(check "$y" | tee out)"', True), ('x="a `check | tee out`"', True),
                          ('echo ")$(basename "$(pwd)")" | tee out', True), ("echo 'It | tee out", True),
                          ('echo "a | tee out', True),
                          # A comment can begin directly behind a bracket, but not behind one that is part of a word.
                          ("(true)# it's\ncheck | tee out\necho 'x'", True), ("(true)# a | tee out", False),
                          ("case $x in\n  a)# it's\n    check | tee out ;;\n  *) echo 'x' ;;\nesac", True),
                          ("f()# it's\n{ check | tee out; }\necho 'x'", True), ("((1))# it's\ncheck | tee out\necho 'x'", True),
                          ("echo <(name)#part | tee out", True), ("list=(a b)#part; check | tee out", True),
                          ("echo $((1 + 2))#part | tee out", True), ("echo `name`#part | tee out", True),
                          ("echo a\\ #b | tee out", True), ("echo a\\)#b | tee out", True),
                          ("echo a\\\n#b | tee out", True), ("echo a \\\n# | tee out", False),
                          # In `...` a comment ends with the script, and a shell reads the text twice.
                          ("echo `a # b` | tee out\necho `a # b`", True), ("x=`# it's\ncheck | tee out`\necho 'x'", True),
                          ("x=\"`echo \\\"it's\\\"`\"\ncheck | tee out\necho 'x'", True),
                          ("echo `a # \\` it's`\ncheck | tee out\necho 'x'", True),
                          # In ${ ... } no comment begins, and a double quote opens a text also between double quotes.
                          ("name=\"${name//\"'\"/}\"\ncheck | tee out\necho 'x'", True), ("echo ${x// #/} | tee out", True),
                          ("name=\"${name%\"'\"}\"\ncheck | tee out\necho 'x'", True),
                          ("name=\"${name:-\"it's\"}\"\ncheck | tee out\necho 'x'", True),
                          ("name=\"${name//'\"'/}\"\necho '| a > b'", False), ("name=${name//'\"'/}\necho '| a > b'", False),
                          ("echo ${x//|/ > } # | tee out", False), ('echo "${x:-$(check | tee out)}"', True),
                          # Two shells do not agree on this apostrophe: such a script may have no pipe.
                          ("echo \"${x:-it's}\"\ncheck | sed 's/;/,/' >> out\necho 'x'", True), ("echo \"${x:-it's}\"", False),
                          # Several commands after a pipe.
                          ('check | while read -r l; do echo "$l"; done >> out', True), ("check | (tee out)", True),
                          ("check |\n  { read -r l; echo $l; }", True), ("check | if-tool", False),
                          ("check || if true; then exit 1; fi", False),
                          ("set -o pipefail\ncheck | while read -r l; do echo; done", False)):
            text = GOOD.replace('run: echo "$REF"', "run: |\n" + "".join(f"          {line}\n" for line in run.split("\n")))
            self.assertEqual(any("would be lost" in item for item in self.problems(text)), lost, run)

    def test_repository_workflows_follow_the_rules(self):
        root = pathlib.Path(__file__).resolve().parents[2]
        files = sorted((root / ".github" / "workflows").glob("*.y*ml"))
        self.assertTrue(files)
        for path in files:
            self.assertEqual(check_workflows.check_text(path.name, path.read_text(encoding="utf-8")), [])


class LicenceTextTests(unittest.TestCase):
    def test_repository_licence_is_unchanged(self):
        root = pathlib.Path(__file__).resolve().parents[2]
        self.assertEqual(check_licence_text.problems((root / "LICENSE.md").read_bytes()), [])

    def test_trap_edited_licence_fails(self):
        root = pathlib.Path(__file__).resolve().parents[2]
        data = (root / "LICENSE.md").read_bytes().replace(b"noncommercial", b"commercial", 1)
        self.assertNotEqual(check_licence_text.problems(data), [])

    def test_trap_missing_notice_fails(self):
        root = pathlib.Path(__file__).resolve().parents[2]
        data = (root / "LICENSE.md").read_bytes()
        with tempfile.TemporaryDirectory():
            self.assertNotEqual(check_licence_text.problems(data[: check_licence_text.OFFICIAL_LENGTH]), [])


if __name__ == "__main__":
    unittest.main()
