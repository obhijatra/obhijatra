# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Sample forms in the dialects of KoboToolbox and SurveyCTO, each with its twin written for ODK."""

from .sample import Sample

_ABC = """
list_name | name | label
abc | a | Never
abc | b | Sometimes
abc | c | Always
"""

FORMS = [
    Sample(
        "kobo_rating",
        {
            "survey": """
type | name | label | kobo--score-choices | required | relevant | kuid | $kuid | tags
text | town | Town | | yes | | k1 | k1 |
begin_score | often | How often do you … | abc | | ${town} != '' | k2 | k2 | hxl:#a
score__row | wash | wash your hands? | | yes | | k3 | k3 |
score__row | boil | boil the water? | | | | k4 | k4 |
end_score | | | | | | k5 | k5 |
""",
            "choices": _ABC,
        },
        dialect="kobo",
        changes=("kobo_score", "kobo_column"),
        twin={
            "survey": """
type | name | label | required | relevant | appearance
text | town | Town | yes | |
begin_group | often | How often do you … | | ${town} != '' | field-list
select_one abc | often_header | How often do you … | | | label
select_one abc | wash | wash your hands? | yes | | list-nolabel
select_one abc | boil | boil the water? | | | list-nolabel
end_group | | | | |
""",
            "choices": _ABC,
        },
    ),
    Sample(
        "kobo_ranking",
        {
            "survey": """
type | name | label | kobo--rank-items | kobo--rank-constraint-message | required
begin_rank | wishes | What matters most? | wish | Choose each one once | true
rank__level | first | First | | | true
rank__level | second | Second | | | true
rank__level | third | Third | | |
end_rank | | | | |
""",
            "choices": """
list_name | name | label
wish | road | A road
wish | school | A school
wish | clinic | A clinic
""",
        },
        dialect="kobo",
        changes=("kobo_rank",),
        twin={
            "survey": """
type | name | label | required | appearance | constraint | constraint_message
begin_group | wishes | What matters most? | | field-list | |
note | wishes_label | What matters most? | | | |
select_one wish | first | First | true | minimal | . != ${second} and . != ${third} | Choose each one once
select_one wish | second | Second | true | minimal | . != ${first} and . != ${third} | Choose each one once
select_one wish | third | Third | | minimal | . != ${first} and . != ${second} | Choose each one once
end_group | | | | | |
""",
            "choices": """
list_name | name | label
wish | road | A road
wish | school | A school
wish | clinic | A clinic
""",
        },
    ),
    Sample(
        "kobo_matrix",
        {
            "survey": """
type | name | label::English (en) | label::Bangla (bn) | kobo--matrix_list | relevant
begin_kobomatrix | stock | Your animals | আপনার পশু | animal |
integer | number | How many? | কতটি? | |
integer | sold | How many sold? | কতটি বিক্রি হয়েছে? | | ${number} > 0
end_kobomatrix | | | | |
""",
            "choices": """
list_name | name | label::English (en) | label::Bangla (bn)
animal | cow | Cows | গরু
animal | goat | Goats | ছাগল
""",
        },
        dialect="kobo",
        changes=("kobo_matrix",),
        twin={
            "survey": """
type | name | label::English (en) | label::Bangla (bn) | relevant | appearance
begin_group | stock | Your animals | আপনার পশু | | field-list
begin_group | stock_cow | Cows | গরু | |
integer | cow_number | How many? | কতটি? | |
integer | cow_sold | How many sold? | কতটি বিক্রি হয়েছে? | ${cow_number} > 0 |
end_group | | | | |
begin_group | stock_goat | Goats | ছাগল | |
integer | goat_number | How many? | কতটি? | |
integer | goat_sold | How many sold? | কতটি বিক্রি হয়েছে? | ${goat_number} > 0 |
end_group | | | | |
end_group | | | | |
""",
            "choices": """
list_name | name | label::English (en) | label::Bangla (bn)
animal | cow | Cows | গরু
animal | goat | Goats | ছাগল
""",
        },
    ),
    Sample(
        "kobo_export",
        {
            "survey": """
type | name | label:: | media:image | $autoname | $xpath | kuid | hint::
start | start | | | start | start | a1 |
text | who | Who are you? | who.png | who | who | a2 | First name
begin_group | more | More | | more | more | a3 |
select_multiple abc | what | What? | | what | more/what | a4 |
end_group | | | | | | a5 |
""",
            "choices": """
list_name | name | label:: | kuid | $autovalue
abc | a | Never | b1 | a
abc | b | Sometimes | b2 | b
""",
            "settings": """
form_title | id_string | version | style | default_language
Export | kobo_export | 3 (2026-01-01 10:00:00) | theme-grid |
""",
        },
        dialect="kobo",
        changes=("language_left_out@survey!C1", "single_colon@survey!D1", "kobo_column"),
        twin={
            "survey": """
type | name | label | image | hint
start | start | | |
text | who | Who are you? | who.png | First name
begin_group | more | More | |
select_multiple abc | what | What? | |
end_group | | | |
""",
            "choices": "list_name | name | label\nabc | a | Never\nabc | b | Sometimes",
            "settings": """
form_title | form_id | version | style
Export | kobo_export | 3 (2026-01-01 10:00:00) | theme-grid
""",
        },
    ),
    Sample(
        "scto_fields",
        {
            "survey": """
type | name | label | appearance | calculation | publishable | minimum_seconds | relevance | accuracy_threshold
start | starttime | | | | | | |
text audit | text_audit | | p=100 | | | | |
speed violations count | speeders | | | | | | |
audio audit | recording | | p=10;s=0-60;d=60 | | | | |
geopoint | here | Where are you? | background | | | | | 10
text | phone | Phone | numbers_phone | | yes | 5 | |
text | price | Price | numbers_decimal | | yes | | |
integer | income | Income | show_formatted | | yes | | ${phone} != '' |
calculate_here | half | | | ${income} div 2 | | | |
select_one abc | often | How often? | quickcompact-3 | | | | |
select_one abc | scale | On a scale | likert-min | | | | |
select_one abc | any | In any order | minimal randomized(7) | | | | |
select_one abc | fixed | Other stays last | randomized(0, 1) | | | | |
date | month | Which month? | month | | | | |
geopoint | well | Where is the well? | | | | | | 5
comments | notes | | | | | | |
""",
            "choices": _ABC.replace("name", "value", 2).replace("list_value", "list_name"),
        },
        dialect="surveycto",
        changes=(
            "scto_text_audit@survey!A3",
            "scto_type_left_out@survey!A4",
            "scto_type_left_out@survey!A5",
            "scto_background_geopoint@survey!D6",
            "scto_column@survey!F1",
            "scto_column@survey!G1",
            "scto_calculate_here@survey!A10",
            "scto_appearance@survey!D11",
            "scto_accuracy@survey!I16",
        ),
        warnings=("type_left_out@survey!A4", "randomize_fixed_choices@survey!D14"),
        twin={
            "survey": """
type | name | label | appearance | calculation | relevance | parameters
start | starttime | | | | |
audit | audit | | | | |
start-geopoint | here | | | | |
text | phone | Phone | numbers numbers-phone | | |
text | price | Price | numbers numbers-decimal | | |
integer | income | Income | thousands-sep | | ${phone} != '' |
calculate | half | | | ${income} div 2 | |
select_one abc | often | How often? | columns-3 no-buttons quick | | |
select_one abc | scale | On a scale | likert | | |
select_one abc | any | In any order | minimal | | | randomize=true seed=7
select_one abc | fixed | Other stays last | | | |
date | month | Which month? | month-year | | |
geopoint | well | Where is the well? | | | | capture-accuracy=5
""",
            "choices": _ABC,
        },
    ),
    Sample(
        "scto_functions",
        {
            "survey": """
type | name | label | calculation
username | collector | |
select_multiple abc | pets | Which ones? |
geopoint | home | Home |
text | town | Town |
integer | limit | Adults are at least |
begin repeat | person | Person |
text | who | Name |
begin group | details | Details |
integer | age | Age |
calculate | line | | index()
end group | | |
calculate | line_too | | concat('Person ', index())
end repeat | | |
calculate | adults | | count-if(${person}, ${age} >= ${limit})
calculate | adult_names | | join-if(', ', ${who}, ${age} >= ${limit})
calculate | adult_years | | sum-if(${age}, ${age} >= 18 and ${who} != '')
calculate | youngest | | min-if(${age}, ${age} > 0)
calculate | eldest | | max-if(${age}, ${age} > 0)
calculate | first_label | | choice-label(${pets}, selected-at(${pets}, 0))
calculate | how_many | | count-items(' ', ${pets})
calculate | second | | item-at(' ', ${pets}, 1)
calculate | has_a | | if(item-present(' ', ${pets}, 'a'), 1, 0)
calculate | no_town | | if(empty(${town}), 'none', upper(${town}))
calculate | small | | lower(${town})
calculate | far | | distance-between(${home}, '23.8 90.4 0 0')
calculate | short | | short-geopoint(${home})
calculate | lines | | concat(${town}, linebreak(), username())
""",
            "choices": _ABC,
        },
        dialect="surveycto",
        changes=("scto_function@survey!D11", "scto_function@survey!D15"),
        twin={
            "survey": """
type | name | label | calculation
username | collector | |
select_multiple abc | pets | Which ones? |
geopoint | home | Home |
text | town | Town |
integer | limit | Adults are at least |
begin repeat | person | Person |
text | who | Name |
begin group | details | Details |
integer | age | Age |
calculate | line | | position(../..)
end group | | |
calculate | line_too | | concat('Person ', position(..))
end repeat | | |
calculate | adults | | count(${person}[./details/age >= ${limit}])
calculate | adult_names | | join(', ', ${person}[./details/age >= ${limit}]/who)
calculate | adult_years | | sum(${person}[./details/age >= 18 and ./who != '']/details/age)
calculate | youngest | | min(${person}[./details/age > 0]/details/age)
calculate | eldest | | max(${person}[./details/age > 0]/details/age)
calculate | first_label | | jr:choice-name(selected-at(${pets}, 0), '${pets}')
calculate | how_many | | count-selected(${pets})
calculate | second | | selected-at(${pets}, 1)
calculate | has_a | | if(selected(${pets}, 'a'), 1, 0)
calculate | no_town | | if((${town} = ''), 'none', translate(${town}, 'abcdefghijklmnopqrstuvwxyzàáâãäåæçèéêëìíîïðñòóôõöøùúûüýþ', 'ABCDEFGHIJKLMNOPQRSTUVWXYZÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖØÙÚÛÜÝÞ'))
calculate | small | | translate(${town}, 'ABCDEFGHIJKLMNOPQRSTUVWXYZÀÁÂÃÄÅÆÇÈÉÊËÌÍÎÏÐÑÒÓÔÕÖØÙÚÛÜÝÞ', 'abcdefghijklmnopqrstuvwxyzàáâãäåæçèéêëìíîïðñòóôõöøùúûüýþ')
calculate | far | | distance(${home}, '23.8 90.4 0 0')
calculate | short | | concat(selected-at(${home}, 0), ' ', selected-at(${home}, 1))
calculate | lines | | concat(${town}, '\\n', ${collector})
""",
            "choices": _ABC,
        },
    ),
    Sample(
        "scto_lists",
        {
            "survey": """
type | name | label | appearance | choice_filter | response_note
select_one wards | ward | Ward | search('wards', 'matches', 'town', 'north') minimal | | Ask twice
select_one abc | often | How often? | compact-2 table-row | filter = 'x' |
""",
            "choices": """
list_name | value | label | filter
wards | ward_key | ward_name |
abc | a | Never | x
abc | b | Always | y
""",
        },
        dialect="surveycto",
        changes=("scto_search@survey!D2", "scto_appearance@survey!D3", "scto_column@survey!F1"),
        warnings=("search_app_only@survey!D2", "appearance_left_out@survey!D3"),
        twin={
            "survey": """
type | name | label | appearance | choice_filter
select_one wards | ward | Ward | search('wards', 'matches', 'town', 'north') minimal |
select_one abc | often | How often? | columns-2 no-buttons | filter = 'x'
""",
            "choices": """
list_name | value | label | filter
wards | ward_key | ward_name |
abc | a | Never | x
abc | b | Always | y
""",
        },
    ),
]
