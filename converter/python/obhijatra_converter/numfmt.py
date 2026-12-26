# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""What a spreadsheet program shows for a number or a date, from the cell's number format.

Only used to tell the person that the form gets something else than the cell shows (45% is 0.45).
A format this module does not know gives None: better no answer than a wrong one.
"""

import datetime
import re
from decimal import ROUND_HALF_UP, Decimal, InvalidOperation

DAYS = ("Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday", "Sunday")
MONTHS = (
    "January",
    "February",
    "March",
    "April",
    "May",
    "June",
    "July",
    "August",
    "September",
    "October",
    "November",
    "December",
)
# These follow the computer's own date order, which the file does not record.
LOCALE_FORMATS = {"mm-dd-yy": "yyyy-mm-dd", "m/d/yy h:mm": "yyyy-mm-dd hh:mm"}

_TOKENS = re.compile(
    r'"(?P<quoted>[^"]*)"|\\(?P<escaped>.)|_(?P<space>.)|\*(?P<fill>.)'
    r"|\[\$(?P<currency>[^\]-]*)(?:-[^\]]*)?\]|\[(?P<bracket>[^\]]*)\]"
    r"|(?P<ampm>AM/PM|A/P)|(?P<date>y+|m+|d+|h+|s+)(?=(?P<fraction>\.0+)?)"
    r"|(?P<digits>[0#?.,]+)|(?P<percent>%)|(?P<exponent>E[+-])|(?P<other>.)",
    re.IGNORECASE | re.DOTALL,
)
_COLOURS = {"black", "blue", "cyan", "green", "magenta", "red", "white", "yellow"}


def shown_number(value: float, number_format: str) -> str | None:
    """How a number looks in the cell, or None when the format is not understood."""
    if number_format in ("General", "@", ""):
        return _general(value)
    sections = _sections(number_format)
    magnitude = value
    section = sections[0]
    if len(sections) > 1 and value < 0:
        section, magnitude = sections[1], -value
    elif len(sections) > 2 and value == 0:
        section = sections[2]
    if section.strip().lower() == "general":
        return _general(magnitude)
    if "general" in section.lower():
        return None
    return _pattern(magnitude, section)


def shown_date(value: object, number_format: str) -> str | None:
    """How a date or time looks in the cell, or None when the format is not understood."""
    if isinstance(value, datetime.time):
        value = datetime.datetime.combine(datetime.date(1900, 1, 1), value)
    if not isinstance(value, datetime.datetime):
        return None
    section = _sections(LOCALE_FORMATS.get(number_format.lower(), number_format))[0]
    parts = list(_TOKENS.finditer(section))
    half_day = any(p["ampm"] for p in parts)
    dates = [p["date"].lower() if p["date"] else None for p in parts]
    out: list[str] = []
    skip_digits = False
    for index, part in enumerate(parts):
        if part["date"]:
            code = dates[index] or ""
            text = _date_part(value, code, half_day, _is_minutes(dates, index))
            if text is None:
                return None
            if code[0] == "s" and part["fraction"]:
                places = len(part["fraction"]) - 1
                text += "." + f"{value.microsecond:06d}"[:places].ljust(places, "0")
                skip_digits = True
            out.append(text)
        elif part["ampm"]:
            out.append("PM" if value.hour >= 12 else "AM")
        elif part["digits"]:
            # The fraction of a second was written with the seconds; a full stop may also stand
            # between the parts of a date.
            if not skip_digits:
                if part["digits"].strip(".,"):
                    return None
                out.append(part["digits"])
            skip_digits = False
        elif part["bracket"] is not None:
            if part["bracket"].lower() not in _COLOURS:
                return None
        else:
            out.append(_literal(part))
    return "".join(out).strip()


def _sections(number_format: str) -> list[str]:
    parts = re.findall(r'(?:"[^"]*"|\\.|[^;"\\])+|(?<=;)(?=;|$)', number_format)
    return parts or ["General"]


def _literal(part: re.Match[str]) -> str:
    if part["space"] is not None:
        return " "
    if part["fill"] is not None:
        return ""
    for group in ("quoted", "escaped", "currency", "other"):
        if part[group] is not None:
            return part[group]
    return ""


def _general(value: float) -> str:
    size = abs(value)
    if size >= 1e11 or 0 < size < 1e-9:
        mantissa, exponent = f"{value:.5E}".split("E")
        return f"{mantissa.rstrip('0').rstrip('.')}E{exponent}"
    if float(value).is_integer():
        return str(int(value))
    whole = len(str(int(size)))
    return f"{value:.{max(0, 10 - whole)}f}".rstrip("0").rstrip(".")


def _pattern(value: float, section: str) -> str | None:
    before, digits, after = "", "", ""
    percents = 0
    for part in _TOKENS.finditer(section):
        if part["digits"]:
            if digits and after:
                return None
            digits += part["digits"]
        elif part["percent"]:
            percents += 1
            before, after = (before, after + "%") if digits else (before + "%", after)
        elif part["bracket"] is not None:
            if part["bracket"].lower() not in _COLOURS:
                return None
        elif part["date"] or part["ampm"] or part["exponent"] or part["other"] in ("/", "@"):
            return None
        elif digits:
            after += _literal(part)
        else:
            before += _literal(part)
    if not digits.strip(",."):
        return None if percents else (before + after).strip()
    return f"{before}{_digits(value, digits, percents)}{after}".strip()


def _digits(value: float, pattern: str, percents: int) -> str:
    whole, _, fraction = pattern.partition(".")
    thousands = len(whole) - len(whole.rstrip(","))
    grouped = "," in whole.rstrip(",")
    whole = whole.replace(",", "")
    fraction = fraction.replace(",", "")
    try:
        number = Decimal(repr(value)) * (100**percents) / (1000**thousands)
        number = number.quantize(Decimal(1).scaleb(-len(fraction)), ROUND_HALF_UP)
    except InvalidOperation:
        return str(value)
    sign, plain = ("-", str(-number)) if number < 0 else ("", format(abs(number), "f"))
    integer, _, decimals = plain.partition(".")
    integer = integer.lstrip("0").rjust(whole.count("0"), "0")
    if grouped:
        integer = re.sub(r"(?<=\d)(?=(?:\d{3})+$)", ",", integer)
    required = len(fraction.rstrip("#?"))
    while len(decimals) > required and decimals.endswith("0"):
        decimals = decimals[:-1]
    return sign + integer + ("." + decimals if decimals else "")


def _is_minutes(dates: list[str | None], index: int) -> bool:
    """An m next to hours or seconds means minutes, any other m means the month."""
    if not (dates[index] or "").startswith("m"):
        return False
    before = next((d for d in reversed(dates[:index]) if d), "")
    after = next((d for d in dates[index + 1 :] if d), "")
    return before.startswith("h") or after.startswith("s")


def _date_part(value: datetime.datetime, code: str, half_day: bool, minutes: bool) -> str | None:
    kind, length = code[0], len(code)
    if minutes:
        return str(value.minute).rjust(min(length, 2), "0")
    if kind == "y":
        return f"{value.year:04d}" if length > 2 else f"{value.year % 100:02d}"
    if kind == "m":
        name = MONTHS[value.month - 1]
        named = {3: name[:3], 4: name, 5: name[0]}
        return named.get(length, str(value.month).rjust(min(length, 2), "0"))
    if kind == "d":
        name = DAYS[value.weekday()]
        return str(value.day).rjust(length, "0") if length < 3 else name[:3] if length == 3 else name
    if kind == "h":
        hour = (value.hour % 12 or 12) if half_day else value.hour
        return str(hour).rjust(min(length, 2), "0")
    return str(value.second).rjust(min(length, 2), "0")
