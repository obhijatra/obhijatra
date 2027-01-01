# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""The words an ODK form may use: question types, functions, appearances and columns."""

import re
from collections.abc import Collection
from os.path import commonprefix

from pyxform import aliases, constants
from pyxform.question import MultipleChoiceQuestion
from pyxform.question_type_dictionary import QUESTION_TYPE_DICT

# Functions of the ODK XForms specification that both of our form engines run.
FUNCTIONS = frozenset(
    """
    abs acos area asin atan atan2 base64-decode boolean boolean-from-string checklist coalesce concat
    contains cos count count-non-empty count-selected current date date-time decimal-date-time
    decimal-time digest distance ends-with exp exp10 false format-date format-date-time if
    indexed-repeat instance int join jr:choice-name jr:itext log log10 max min normalize-space not now
    number once pi position pow pulldata random randomize regex round selected selected-at sin sqrt
    starts-with string string-length substr substring-after substring-before sum tan today translate
    true uuid weighted-checklist
    """.split()
)
# In the specification, but one of the two engines does not run them.
APP_ONLY_FUNCTIONS = frozenset(
    "depend enclosed-area extract-signed geofence intersects is-selected property version".split()
)
# What people write by habit from Excel or other tools, and what to use instead.
FUNCTION_HABITS = {
    "and": "and",
    "average": "sum",
    "ceiling": "int",
    "choice-label": "jr:choice-name",
    "concatenate": "concat",
    "countif": "count",
    "countifs": "count",
    "date-format": "format-date",
    "find": "contains",
    "floor": "int",
    "iferror": "coalesce",
    "isblank": "string-length",
    "jr:choicename": "jr:choice-name",
    "left": "substr",
    "len": "string-length",
    "length": "string-length",
    "mid": "substr",
    "right": "substr",
    "roundup": "round",
    "rounddown": "int",
    "substring": "substr",
    "sumif": "sum",
    "text": "string",
    "value": "number",
    "vlookup": "pulldata",
}

# Ours are "bangla" (a date in the Bangla calendar), "keep-location" (a photo that keeps its place), and beside
# "numbers" the two that say which keys: "numbers-decimal" and "numbers-phone".
APPEARANCES = frozenset(
    """
    annotate autocomplete bangla bearing bikram-sambat buddhist columns columns-pack compact coptic counter
    draw ethiopian field-list front gregorian hidden-answer horizontal horizontal-compact image-map
    islamic keep-location label likert list list-nolabel map maps masked minimal month-year multiline
    myanmar new new-front no-buttons no-calendar no-ticks numbers numbers-decimal numbers-phone persian picker placement-map quick
    quickcompact rating search signature spinner table-list thousands-sep url vertical year
    """.split()
)
_APPEARANCE_PATTERNS = re.compile(
    r"(columns|compact|quickcompact|horizontal-compact)-\d+|w([1-9]|1[0-2])|printer:.*|ex:.*|search\(.*|intent:.*"
)

FILE_SELECTS = frozenset(aliases.select_from_file)
# The names people are most likely to mean; used to suggest a type for a misspelt one.
COMMON_TYPES = (
    "acknowledge audio audit background-audio barcode begin_group begin_repeat calculate csv-external date "
    "dateTime decimal deviceid email end end_group end_repeat file geopoint geoshape geotrace hidden image "
    "integer note phonenumber range rank select_multiple select_multiple_from_file select_one "
    "select_one_from_file start start-geopoint background-geopoint text time today username video "
    "xml-external"
).split()
SPECIAL_TYPES = frozenset(
    ["photo", "csv-external", "xml-external", "background-geopoint", *aliases.settings_header]
)
# Types the person filling in the form never sees.
INVISIBLE_TYPES = frozenset(
    """
    calculate hidden start end today deviceid username phonenumber email subscriberid simserial imei
    audit start-geopoint background-audio background-geopoint csv-external xml-external
    """.split()
)

# Columns whose cells hold an expression.
EXPRESSION_KEYS = frozenset(
    "calculation relevant constraint required read_only choice_filter repeat_count".split()
)
ENTITY_EXPRESSION_KEYS = frozenset("entity_id create_if update_if repeat".split())
TEXT_KEYS = ("label", "hint", "guidance_hint", "constraint_message", "required_message")
MEDIA_KEYS = ("image", "big-image", "audio", "video")

SURVEY_COLUMNS = frozenset(
    """
    type name label hint guidance_hint appearance relevant constraint constraint_message required
    required_message default read_only calculation choice_filter repeat_count parameters trigger image
    big-image audio video autoplay save_to disabled body bind instance media intent rows
    no_app_error_string compact_tag sms_field query
    """.split()
)
SETTINGS_COLUMNS = frozenset(
    """
    form_title form_id version instance_name default_language public_key submission_url auto_send
    auto_delete allow_choice_duplicates client_editable style name namespaces clean_text_values
    instance_xmlns omit_instanceid prefix delimiter sms_keyword sms_separator sms_allow_media
    sms_date_format sms_datetime_format sms_response flat attribute compact_prefix compact_delimiter
    """.split()
)
SURVEY_SLOTS = frozenset(MultipleChoiceQuestion.get_slot_names())
SETTINGS_ALIASES = {
    constants.TITLE: "form_title",
    constants.ID_STRING: "form_id",
    "id": "form_id",
}

# Column names of our CSV and Excel exports and of common analysis tools. A question with such a name
# would give a file with two columns of the same name.
EXPORT_NAMES = frozenset(
    """
    key parent_key instanceid submissiondate submitterid submittername attachmentspresent
    attachmentsexpected status reviewstate deviceid edits formversion
    """.split()
)


def is_known_type(name: str) -> bool:
    """Can pyxform build this question type? Selects and groups are looked at separately."""
    return name in QUESTION_TYPE_DICT or name in SPECIAL_TYPES or name in aliases._type_alias_map


def is_known_appearance(word: str) -> bool:
    return word in APPEARANCES or bool(_APPEARANCE_PATTERNS.fullmatch(word))


def nearest(word: str, known: Collection[str]) -> str | None:
    """The known word a misspelt one was probably meant to be, or None when nothing is close."""
    plain = _plain(word)
    if not plain:
        return None
    # Longer words may have more mistakes in them.
    allowed = 1 if len(plain) < 5 else 2 if len(plain) < 9 else 3
    best: tuple[int, str] | None = None
    for candidate in known:
        other = _plain(candidate)
        if abs(len(other) - len(plain)) > allowed:
            continue
        distance = _distance(plain, other, allowed)
        if distance <= allowed and (best is None or (distance, candidate) < best):
            best = (distance, candidate)
    return best[1] if best else None


def _plain(word: str) -> str:
    return re.sub(r"[\s_-]+", "", word).casefold()[:64]


def _distance(one: str, other: str, limit: int) -> int:
    """How many letters must be added, dropped, changed or swapped; more than limit is not counted."""
    # Names in one form often begin and end alike, and equal ends change nothing.
    start = len(commonprefix((one, other)))
    one, other = one[start:], other[start:]
    while one and other and one[-1] == other[-1]:
        one, other = one[:-1], other[:-1]
    if not one or not other:
        return len(one) + len(other)
    before: list[int] = []
    previous = list(range(len(other) + 1))
    for i, letter in enumerate(one, 1):
        current = [i]
        for j, other_letter in enumerate(other, 1):
            cost = min(previous[j] + 1, current[-1] + 1, previous[j - 1] + (letter != other_letter))
            if i > 1 and j > 1 and letter == other[j - 2] and one[i - 2] == other_letter:
                cost = min(cost, before[j - 2] + 1)
            current.append(cost)
        if min(current) > limit:
            return limit + 1
        before, previous = previous, current
    return previous[-1]
