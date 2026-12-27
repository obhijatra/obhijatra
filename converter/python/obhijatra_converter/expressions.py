# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Reads the expressions of a form just far enough to check and translate them.

This is not an XPath parser. It finds function calls, their arguments, ${references} and the
mistakes people coming from Excel make. Everything it does not touch is kept character by character.
"""

import re
from collections.abc import Callable, Iterator
from dataclasses import dataclass

from pyxform.parsing.expression import ncname_regex, ncname_regex_ns
from pyxform.parsing.sheet_headers import RE_SMART_QUOTES, SMART_QUOTES

from .limits import MAX_EXPRESSION_DEPTH

_TOKEN = re.compile(
    r"(?P<text>\"[^\"]*\"|'[^']*')"
    r"|(?P<reference>\$\{[^}]*\})"
    r"|(?P<number>\d+(?:\.\d*)?|\.\d+)"
    rf"|(?P<call>{ncname_regex_ns})(?P<gap>\s*)\("
    rf"|(?P<name>{ncname_regex_ns})"
    r"|(?P<space>\s+)"
    r"|(?P<foreign>==|&&|\|\||<>|=>|=<|!(?!=)|%|&|;)"
    r"|(?P<symbol>!=|<=|>=|//|\.\.|::|[=<>+\-*/|.,()\[\]@$])"
    r"|(?P<open_text>[\"'])"
    r"|(?P<stray>.)",
    re.DOTALL,
)
_REFERENCE = re.compile(rf"\$\{{(?P<last>last-saved#)?(?P<name>{ncname_regex})\}}")
_ANY_REFERENCE = re.compile(r"\$\{([^}]*)(\}?)")
_QUOTED_OR_DATE = re.compile(r"\"[^\"]*\"|'[^']*'|\$\{[^}]*\}|(?<![\w.-])(?P<date>\d{4}-\d{2}-\d{2})(?![\w-])")
# Written like functions when a bracket follows, but they are operators and node tests.
_NOT_FUNCTIONS = {"and", "or", "div", "mod", "node", "text", "comment", "processing-instruction"}
_FOREIGN = {"==": "=", "&&": "and", "||": "or", "<>": "!=", "=>": ">=", "=<": "<=", "!": "not( )"}

Handler = Callable[[str, list[str]], str | None]


@dataclass(frozen=True, slots=True)
class Mistake:
    """A mistake in an expression: its problem code and the text that shows it."""

    code: str
    found: str = ""
    better: str = ""


class TooDeep(Exception):
    """The expression has more nested brackets than any real form needs."""


def straighten(text: str) -> str:
    """Replace the curly quotes that word processors type, as pyxform does."""
    return RE_SMART_QUOTES.sub(lambda match: SMART_QUOTES[match.group(0)], text)


def references(text: str) -> list[str]:
    """The names inside every well-formed ${...}, in order."""
    return [match["name"] for match in _REFERENCE.finditer(text)]


def answers_needed(text: str) -> Iterator[str]:
    """The questions whose answers the expression needs; "." is the question's own answer."""
    inside = 0
    previous = ""
    for match in _TOKEN.finditer(straighten(text)):
        token = match[0]
        inside += {"[": 1, "]": -1}.get(token, 0)
        if match["reference"]:
            reference = _REFERENCE.fullmatch(token)
            # An answer from the last saved form is there from the start.
            if reference and not reference["last"]:
                yield reference["name"]
        elif token == "." and inside == 0 and previous != "/":
            # Inside [ ] it stands for an item of a list.
            yield "."
        previous = token


def broken_reference(text: str) -> str | None:
    """The first ${...} that is not closed or holds something that cannot be a name."""
    for match in _ANY_REFERENCE.finditer(text):
        if not match[2] or not _REFERENCE.fullmatch(match[0]):
            return match[0][:40]
    return None


def function_names(text: str) -> Iterator[str]:
    """The name of every function the expression calls."""
    for match in _TOKEN.finditer(straighten(text)):
        if match["call"] and match["call"] not in _NOT_FUNCTIONS:
            yield match["call"]


def bare_names(text: str) -> Iterator[str]:
    """
    Words that stand alone where a value is expected, such as age in "age > 5".

    To XPath they are paths, so no engine complains; they just never find anything. Words inside
    [ ] are left out, because there they name the columns of a list.
    """
    tokens = [m for m in _TOKEN.finditer(straighten(text)) if m.lastgroup != "space"]
    depth = 0
    for index, match in enumerate(tokens):
        depth += {"[": 1, "]": -1}.get(match[0], 0)
        if not match["name"] or depth > 0:
            continue
        before = tokens[index - 1][0] if index else ""
        after = tokens[index + 1][0] if index + 1 < len(tokens) else ""
        # "and", "div" and the like are names only where no value came before them.
        if match["name"] in _NOT_FUNCTIONS or before in ("/", "//", "::", "@", "$") or after in ("/", "//", "::"):
            continue
        yield match["name"]


def unquoted_date(text: str) -> str | None:
    """A date without quotes, which an engine would read as a subtraction."""
    for match in _QUOTED_OR_DATE.finditer(straighten(text)):
        if match["date"]:
            return match["date"]
    return None


def mistakes(text: str) -> list[Mistake]:
    """Mistakes that would make a form engine refuse the expression."""
    found: list[Mistake] = []
    open_brackets: list[str] = []
    for match in _TOKEN.finditer(straighten(text)):
        kind, token = match.lastgroup, match[0]
        if kind == "open_text":
            return [*found, Mistake("expression_quote_open", token)]
        if kind == "foreign":
            found.append(Mistake("expression_operator", token, _FOREIGN.get(token, "")))
        elif kind == "stray":
            found.append(Mistake("expression_character", token))
        elif match["call"] or token in ("(", "["):
            open_brackets.append("[" if token == "[" else "(")
            if len(open_brackets) > MAX_EXPRESSION_DEPTH:
                return [*found, Mistake("expression_too_deep")]
        elif token in (")", "]"):
            if not open_brackets or open_brackets.pop() != {")": "(", "]": "["}[token]:
                return [*found, Mistake("expression_bracket_extra", token)]
    if open_brackets:
        found.append(Mistake("expression_bracket_open", open_brackets[-1]))
    return found


def rewrite(text: str, handler: Handler) -> str:
    """
    Offer every function call to the handler, the innermost first, and put back what it returns.

    The handler gets the function's name and its arguments, already rewritten; None leaves the call
    as it is.
    """
    tokens = list(_TOKEN.finditer(straighten(text)))
    out, position = "", 0
    while position < len(tokens):
        part, position = _rewrite_until(tokens, position, handler, "", 0)
        out += part
        if position < len(tokens):
            # A closing bracket without an opening one; mistakes() reports it.
            out += tokens[position][0]
            position += 1
    return out


def _rewrite_until(
    tokens: list[re.Match[str]], position: int, handler: Handler, stops: str, depth: int
) -> tuple[str, int]:
    if depth > MAX_EXPRESSION_DEPTH:
        raise TooDeep
    out = ""
    while position < len(tokens):
        match = tokens[position]
        token = match[0]
        if token in (")", "]") or (token == "," and "," in stops):
            return out, position
        position += 1
        if match["call"] and match["call"] not in _NOT_FUNCTIONS:
            arguments, position, closed = _arguments(tokens, position, handler, depth + 1)
            written = f"{match['call']}{match['gap']}({','.join(arguments)}{')' if closed else ''}"
            out += (handler(match["call"], arguments) if closed else None) or written
        elif match["call"] or token in ("(", "["):
            inner, position = _rewrite_until(tokens, position, handler, "", depth + 1)
            out += token + inner
            if position < len(tokens):
                out += tokens[position][0]
                position += 1
        else:
            out += token
    return out, position


def _arguments(
    tokens: list[re.Match[str]], position: int, handler: Handler, depth: int
) -> tuple[list[str], int, bool]:
    arguments: list[str] = []
    while True:
        argument, position = _rewrite_until(tokens, position, handler, ",", depth)
        arguments.append(argument)
        if position >= len(tokens):
            return arguments, position, False
        token = tokens[position][0]
        position += 1
        if token != ",":
            break
    if arguments == [""] or (len(arguments) == 1 and not arguments[0].strip()):
        arguments = []
    return arguments, position, token == ")"


def literal(argument: str) -> str | None:
    """The text inside a quoted argument, or None when the argument is not just a quoted text."""
    argument = argument.strip()
    if len(argument) >= 2 and argument[0] in "\"'" and argument[0] == argument[-1]:
        inner = argument[1:-1]
        return None if argument[0] in inner else inner
    return None


def only_reference(argument: str) -> str | None:
    """The name in an argument that is one ${reference} and nothing else."""
    match = _REFERENCE.fullmatch(argument.strip())
    return match["name"] if match and not match["last"] else None
