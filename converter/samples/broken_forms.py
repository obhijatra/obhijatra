# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Sample forms with one kind of mistake each, and exactly the problems that must be reported."""

from .sample import Sample

_GOOD_SURVEY = "type | name | label\ntext | a | One"
_YES_NO = "list_name | name | label\nyes_no | 1 | Yes\nyes_no | 0 | No"

FORMS = [
    Sample(
        "circles",
        {
            "survey": """
type | name | label | relevant | calculation | required | constraint
integer | a | One | . > 1 | | | . > 1 and ${b} > ${a}
integer | b | Two | | | ${b} = 1 |
calculate | c | | | ${d} + 1 | |
calculate | d | | | ${e} + 1 | |
calculate | e | | | ${c} + ${a} | |
calculate | waits | | | ${e} | |
begin_group | g | Three | ${inside} = 1 | | |
integer | inside | Four | | | |
integer | far | Five | ${last-saved#far} > 1 | | |
end_group | | | | | |
begin_group | h | Six | ${deep} = 1 | | |
integer | six | Seven | | | |
end_group | | | | | |
integer | deep | Eight | ${six} = 1 | | |
""",
        },
        problems=(
            "reference_to_itself@survey!D2",
            "reference_to_itself@survey!F3",
            "reference_circle@survey!E4",
            "reference_circle@survey!E5",
            "reference_circle@survey!E6",
            "reference_circle@survey!D8",
            "reference_circle@survey!D12",
            "reference_circle@survey!D15",
        ),
    ),
    Sample(
        "circle_beside_a_trigger",
        {
            "survey": """
type | name | label | relevant | calculation | trigger
integer | a | One | | |
integer | b | Two | ${b} > 1 | ${b} + 1 | ${a}
integer | c | Three | ${d} = 1 | ${d} + 1 | ${a}
integer | d | Four | ${c} = 1 | ${c} + 1 | ${a}
""",
        },
        problems=(
            "reference_to_itself@survey!D3",
            "reference_circle@survey!D4",
            "reference_circle@survey!D5",
        ),
    ),
    Sample("no_survey_sheet", {"Survye": _GOOD_SURVEY, "choices": _YES_NO}, problems=("survey_sheet_missing",)),
    Sample("no_header_row", {"survey": "text | a | One\ntext | b | Two"}, problems=("header_row_missing@survey",)),
    Sample(
        "language_on_other_columns",
        {
            "survey": """
type | name::French | label::French | relevant::French | constraint::French | bind::odk:length::French
text | a | One | 1 = 1 | | 10
""",
            "choices": "list_name | name | label::French::Bangla\nyes_no | 1 | Yes",
            "settings": "form_id | version::French | default_language\nlanguages | 1 | French",
        },
        problems=(
            "column_not_translated@survey!B1",
            "column_not_translated@survey!D1",
            "column_not_translated@survey!F1",
            "column_two_languages@choices!C1",
            "column_not_translated@settings!B1",
        ),
    ),
    Sample(
        "external_list_without_filter",
        {
            "survey": """
type | name | label | choice_filter
select_one_external village | village | Village | |
""",
            "external_choices": "list_name | name | label | district\nvillage | far | Far village | south",
        },
        problems=("external_filter_missing@survey!D2",),
    ),
    Sample(
        "entity_list_name",
        {
            "survey": "type | name | label | save_to\ntext | a | One | species",
            "entities": "list_name | label\nmy trees | ${a}",
        },
        problems=("name_invalid@entities!A2",),
    ),
    Sample(
        "entity_label",
        {
            "survey": "type | name | label | save_to\ntext | a | One | species",
            "entities": "list_name | label\ntrees | ${&a}",
        },
        problems=("reference_broken@entities!B2",),
    ),
    Sample(
        "letters_in_names",
        {
            "survey": """
type | name | label
text | নাম | One
text | উৎস | Two
text | happy😀 | Three
text | a\u200cb | Four
""",
            "choices": "list_name | name | label | উৎস\nyes_no | 1 | Yes | a",
        },
        problems=(
            "name_letter@survey!B3",
            "name_letter@survey!B4",
            "name_letter@survey!B5",
            "choice_column_name@choices!D1",
        ),
    ),
    Sample(
        "table_from_a_file",
        {
            "survey": """
type | name | label | appearance
begin_group | habits | How often? | table-list
select_one_from_file often.csv | wash | Wash your hands? |
end_group | | |
"""
        },
        problems=("table_list_file@survey!A3",),
    ),
    Sample(
        "reserved_name",
        {"survey": "type | name | label\nbegin_group | g | One\ntext | meta | Two\nend_group | |"},
        problems=("name_reserved@survey!B3",),
    ),
    Sample(
        "prefix",
        {
            "survey": _GOOD_SURVEY,
            "settings": "form_id | version | attribute::ex:kind\nprefix | 1 | test",
        },
        problems=("prefix_not_declared",),
    ),
    Sample(
        "name_of_the_form",
        {"survey": _GOOD_SURVEY, "settings": "form_id | version | name\nnamed | 1 | my form"},
        problems=("name_invalid@settings!C2",),
    ),
    Sample("empty_survey", {"survey": "type | name | label"}, problems=("survey_sheet_empty@survey",)),
    Sample(
        "types",
        {
            "survey": """
type | name | label
 | a | One
txt | b | Two
number | c | Three
select_one | d | Four
select_one yes no | e | Five
Dropdown | f | Six
"""
        },
        problems=(
            "type_missing@survey!A2",
            "type_unknown@survey!A3",
            "type_unknown@survey!A4",
            "choice_list_not_named@survey!A5",
            "choice_list_with_space@survey!A6",
            "type_unknown@survey!A7",
        ),
    ),
    Sample(
        "names",
        {
            "survey": """
type | name | label
text | | One
text | first name | Two
text | 2nd | Three
text | same | Four
text | same | Five
begin_group | meta | Six
text | ok | Seven
end_group | |
begin_repeat | same2 | Eight
text | ok | Nine
end_repeat | |
begin_group | g | Ten
begin_repeat | same2 | Eleven
text | ok | Twelve
end_repeat | |
end_group | |
"""
        },
        problems=(
            "name_missing@survey!B2",
            "name_invalid@survey!B3",
            "name_invalid@survey!B4",
            "name_duplicate@survey!B6",
            "name_reserved@survey!B7",
            "repeat_name_duplicate@survey!B14",
        ),
    ),
    Sample(
        "group_not_closed",
        {"survey": "type | name | label\nbegin_group | g | Group\ntext | a | One"},
        problems=("begin_without_end@survey!A2",),
    ),
    Sample(
        "group_not_opened",
        {"survey": "type | name | label\ntext | a | One\nend_repeat | |"},
        problems=("end_without_begin@survey!A3",),
    ),
    Sample(
        "groups_crossed",
        {
            "survey": """
type | name | label
begin_group | g | Group
begin_repeat | r | Repeat
text | a | One
end_group | |
end_repeat | |
"""
        },
        problems=("end_of_other_kind@survey!A5", "end_of_other_kind@survey!A6"),
    ),
    Sample(
        "choice_lists",
        {
            "survey": """
type | name | label
select_one yes_noo | a | One
select_multiple towns | b | Two
""",
            "choices": _YES_NO,
        },
        problems=("choice_list_unknown@survey!A2", "choice_list_unknown@survey!A3"),
    ),
    Sample(
        "no_choices_sheet",
        {"survey": "type | name | label\nselect_one yes_no | a | One", "Choice": _YES_NO},
        problems=("choices_sheet_missing@survey!A2",),
        warnings=("sheet_name_similar",),
    ),
    Sample(
        "choices",
        {
            "survey": "type | name | label\nselect_multiple town | a | One",
            "choices": """
list_name | name | label
town | north | North
town | north | North again
town | far east | Far east
town | | No name
town | west |
town | ${a} | Answer
town | |
""",
        },
        problems=(
            "choice_duplicate@choices!B3",
            "choice_name_with_space@choices!B4",
            "choice_name_missing@choices!B5",
            "choice_label_missing@choices!C6",
            "choice_name_reference@choices!B7",
            "choice_empty@choices!B8",
        ),
    ),
    Sample(
        "choices_merged",
        {
            "survey": "type | name | label\nselect_one town | a | One",
            "choices": "list_name | name | label\ntown | n | North\n | s | South\n | e | #REF!",
        },
        cells={"choices!C4": "#REF!"},
        merged={"choices": "A2:A4"},
        problems=("cell_error@choices!C4",),
        warnings=(
            "cells_merged@choices",
            "choice_without_list@choices!A3",
            "choice_without_list@choices!A4",
        ),
    ),
    Sample(
        "references",
        {
            "survey": """
type | name | label | relevant
text | village | Village |
text | b | Living in ${vilage} |
text | c | Hello ${village | ${vil lage} = 1
begin_group | g | Group |
text | twice | One |
end_group | | |
text | twice | Two | ${twice} = 1
"""
        },
        problems=(
            "reference_unknown@survey!C3",
            "reference_broken@survey!C4",
            "reference_broken@survey!D4",
            "reference_ambiguous@survey!D8",
        ),
    ),
    Sample(
        "expressions",
        {
            "survey": """
type | name | label | relevant | constraint | calculation
integer | a | One | | . == 5 |
integer | b | Two | (${a} > 1 | . > 1) |
integer | c | Three | ${a} = 'x | . > 1 && . < 5 |
integer | d | Four | ${a} > 5 % 2 | . <> 4 |
calculate | e | | | | floor(${a}) + vlookup(${b})
calculate | f | | | | countif(${a}) + my-function()
"""
        },
        problems=(
            "expression_operator@survey!E2",
            "expression_bracket_open@survey!D3",
            "expression_bracket_extra@survey!E3",
            "expression_quote_open@survey!D4",
            "expression_operator@survey!E4",
            "expression_operator@survey!D5",
            "expression_operator@survey!E5",
            "function_unknown@survey!F6",
            "function_unknown@survey!F6",
            "function_unknown@survey!F7",
            "function_unknown@survey!F7",
        ),
    ),
    Sample(
        "calculation_missing",
        {"survey": "type | name | label | calculation\ntext | a | One |\ncalculate | b | |"},
        problems=("calculation_missing@survey!D3",),
    ),
    Sample(
        "labels_missing",
        {"survey": "type | name | label | hint\ntext | a | |\ninteger | b | | Only a hint\nnote | c | |"},
        problems=("label_missing@survey!C2", "label_missing@survey!C4"),
    ),
    Sample(
        "columns_twice",
        {"survey": "type | name | label | label\ntext | a | One | Two"},
        problems=("column_duplicate@survey!D1",),
    ),
    Sample(
        "columns_same_meaning",
        {"survey": "type | name | label | relevant | relevance\ntext | a | One | | 1 = 1"},
        problems=("column_same_meaning",),
    ),
    Sample(
        "choices_without_columns",
        {
            "survey": "type | name | label\nselect_one yes_no | a | One",
            "choices": "list | code | label\nyes_no | 1 | Yes",
        },
        problems=("column_missing@choices", "column_missing@choices"),
    ),
    Sample(
        "choice_column_name",
        {
            "survey": "type | name | label\nselect_one yes_no | a | One",
            "choices": "list_name | name | label | (note)\nyes_no | 1 | Yes | x",
        },
        problems=("choice_column_name@choices!D1",),
    ),
    Sample(
        "range_step",
        {"survey": "type | name | label | parameters\nrange | a | One | start=1 end=5 step=7"},
        problems=("range_step_too_large@survey!D2",),
    ),
    Sample(
        "parameters",
        {"survey": "type | name | label | parameters\ntext | a | One | row=5"},
        problems=("parameter_unknown@survey!D2",),
    ),
    Sample(
        "parameters_value",
        {"survey": "type | name | label | parameters\nimage | a | One | max-pixels=many"},
        problems=("parameter_value",),
    ),
    Sample(
        "audit_name",
        {"survey": "type | name | label\naudit | log |\ntext | a | One"},
        problems=("audit_name@survey!B2",),
    ),
    Sample(
        "or_other_filtered",
        {
            "survey": "type | name | label | choice_filter\nselect_one yes_no or_other | a | One | name = '1'",
            "choices": _YES_NO,
        },
        problems=("or_other_with_filter@survey!D2",),
    ),
    Sample(
        "trigger",
        {
            "survey": """
type | name | label | calculation | trigger
calculate | a | | 1 + 1 |
dateTime | b | | now() | ${a}
"""
        },
        problems=("trigger_not_visible@survey!E3",),
    ),
    Sample(
        "files_in_repeat",
        {
            "survey": """
type | name | label
begin_repeat | r | Repeat
csv-external | prices |
text | a | One
end_repeat | |
"""
        },
        problems=("file_list_in_repeat@survey!A3",),
    ),
    Sample(
        "file_not_named",
        {"survey": "type | name | label\nselect_one_from_file | a | One"},
        problems=("choice_file_not_named@survey!A2",),
    ),
    Sample(
        "file_with_space",
        {"survey": "type | name | label\nselect multiple from file my shops.csv | a | One"},
        problems=("choice_file_with_space@survey!A2",),
    ),
    Sample(
        "list_with_space",
        {"survey": "type | name | label\nselect_one yes no | a | One"},
        problems=("choice_list_with_space@survey!A2",),
    ),
    Sample(
        "list_with_apostrophe",
        {
            "survey": """
type | name | label | choice_filter | parameters
select_one men's | a | One | |
select_multiple men’s | b | Two | |
rank women’s | c | Three | name != 'x' |
select_one_from_file farmer's.csv | d | Four | |
select_one m"s | e | Five | |
range | f | Six | | start=1 end=2 step=1 tick_labelset=it's
""",
            "choices": """
list_name | name | label
men's | x | X
women’s | y | Y
m"s | z | Z
it's | 1 | Low
it's | 2 | High
""",
        },
        problems=(
            "choice_list_apostrophe@survey!A2",
            "choice_list_apostrophe@survey!A3",
            "choice_list_apostrophe@survey!A4",
            "choice_file_apostrophe@survey!A5",
            "choice_list_apostrophe@survey!E7",
        ),
    ),
    Sample(
        "file_ending",
        {"survey": "type | name | label\nselect_one_from_file shops.xlsx | a | One"},
        problems=("choice_file_extension@survey!A2",),
    ),
    Sample(
        "entity_property",
        {"survey": "type | name | label | save_to\ntext | a | One | name2"},
        problems=("entity_sheet_missing@survey!D2",),
    ),
    Sample(
        "entity_label",
        {
            "survey": "type | name | label | save_to\ntext | a | One | kind",
            "entities": "list_name | label\ntrees |",
        },
        problems=("entity_label_missing@entities!B2",),
    ),
    # pyxform leaves out both rows of the sheet "entities": each names an answer that has more groups and repeats
    # around it, up to its innermost repeat, than the question that is saved.
    Sample(
        "entity_inner_repeat",
        {
            "survey": """
type | name | label | save_to
select_one_from_file houses.csv | known | A house from last year? | places#house
begin_repeat | house | House |
text | head | Who is the head? | houses#head
begin_repeat | member | Member |
text | person | Name |
integer | age | Age |
end_repeat | | |
end_repeat | | |
""",
            "entities": """
list_name | label | entity_id | create_if | update_if
places | ${known} | | count(${member}) > 3 |
houses | concat(${head}, ', ', ${person}) | ${person} | ${age} = '' | ${age} > 3
""",
        },
        problems=(
            "entity_inner_repeat@entities!D2",
            "entity_inner_repeat@entities!B3",
            "entity_inner_repeat@entities!C3",
            "entity_inner_repeat@entities!D3",
            "entity_inner_repeat@entities!E3",
        ),
    ),
    Sample(
        "entity_reserved",
        {
            "survey": "type | name | label | save_to\ntext | a | One | name",
            "entities": "list_name | label\ntrees | ${a}",
        },
        problems=("entity_name_reserved@survey!D2",),
    ),
    Sample(
        "kobo_unfinished",
        {
            "survey": """
type | name | label | kobo--score-choices
begin_score | a | One |
score__row | b | Two |
end_score | | |
begin_rank | c | Three |
"""
        },
        dialect="kobo",
        problems=("kobo_list_missing@survey!A2", "begin_without_end@survey!A5"),
    ),
    Sample(
        "scto_refused",
        {
            "survey": """
type | name | label | calculation | appearance
enumerator | who | Who are you? | |
integer | a | One | |
calculate_here | when | | now() |
calculate | b | | hash(${a}) |
calculate | c | | index() |
geopoint | d | Where? | | background
speed violations count | speed | | |
note | e | Too fast: ${speed} | |
calculate | f | | item-at(',', ${a}, 0) |
"""
        },
        dialect="surveycto",
        problems=(
            "type_not_supported@survey!A2",
            "calculate_here_clock@survey!A4",
            "function_not_supported@survey!D5",
            "function_not_supported@survey!D6",
            "background_geopoint_late@survey!E7",
            "type_not_supported_but_used@survey!A8",
            "function_not_supported@survey!D10",
        ),
    ),
]
