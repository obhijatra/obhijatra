# SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
# SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

"""Sample forms that follow ODK's own rules. Together they use every question type."""

import datetime

from .sample import Sample

FORMS = [
    Sample(
        "text_types",
        {
            "survey": """
type | name | label | hint | required
text | full_name | What is your name? | As on the card | yes
integer | age | How old are you? | ${full_name}, in whole years |
decimal | weight | Weight in kilograms | |
date | born | Date of birth | |
time | wakes | When do you get up? | |
dateTime | met | When did we meet? | |
barcode | tag | Scan the tag | |
note | thanks | Thank you, ${full_name}. | |
acknowledge | agrees | I have read this | |
trigger | seen | Tap to go on | |
"""
        },
    ),
    Sample(
        "select_types",
        {
            "survey": """
type | name | label
select_one yes_no | water | Is there clean water?
select_multiple crops | grows | Which crops do you grow?
select_one crops or_other | main_crop | Which crop matters most?
rank crops | order | Put the crops in order
""",
            "choices": """
list_name | name | label
yes_no | yes | Yes
yes_no | no | No
crops | rice | Rice
crops | jute | Jute
crops | lentil | Lentils
""",
        },
    ),
    Sample(
        "media_types",
        {
            "survey": """
type | name | label | parameters
image | house | Photo of the house | max-pixels=1024
image | field | Photo of the field | max-pixels=800 app=org.example.camera
audio | voice | Record an answer | quality=voice-only
video | clip | Film the well |
file | paper | Add a document |
background-audio | room | | quality=low
"""
        },
    ),
    Sample(
        "geo_types",
        {
            "survey": """
type | name | label | parameters | trigger
start-geopoint | began | | |
geopoint | well | Where is the well? | capture-accuracy=10 warning-accuracy=50 allow-mock-accuracy=false |
geotrace | path | Walk along the path | |
geoshape | plot | Walk around the plot | incremental=true |
integer | cows | How many cows? | |
background-geopoint | counted_at | | | ${cows}
"""
        },
    ),
    Sample(
        "metadata_types",
        {
            "survey": """
type | name | label | parameters
start | start | |
end | end | |
today | today | |
deviceid | deviceid | |
username | username | |
phonenumber | phonenumber | |
email | email | |
audit | audit | | location-priority=balanced location-min-interval=60 location-max-age=120 track-changes=true
text | remark | Remarks |
"""
        },
    ),
    Sample(
        "range_types",
        {
            "survey": """
type | name | label | parameters | appearance
range | pain | How much does it hurt? | start=0 end=10 step=1 |
range | depth | Depth in metres | start=0.5 end=5 step=0.5 | vertical
range | mood | How do you feel? | start=1 end=5 step=1 | rating
range | hours | Hours of work | start=0 end=12 step=1 | picker
range | noise | How loud is the street? | |
range | trust | How much do you trust the well? | start=1 end=5 step=1 tick_labelset=trust | no-ticks
""",
            "choices": """
list_name | name | label
trust | 1 | Not at all
trust | 5 | Fully
""",
        },
    ),
    Sample(
        "calculations",
        {
            "survey": """
type | name | label | calculation | relevant | default | read_only | trigger
decimal | price | Price per kilogram | | | 50 | |
decimal | amount | Kilograms sold | | | | |
calculate | total | | ${price} * ${amount} | | | |
note | show_total | Total: ${total} | | ${total} > 0 | | |
date | day | Day of the sale | | | today() | |
hidden | source | | | | market | |
text | place | Place | | | | yes |
dateTime | changed | | now() | | | | ${amount}
calculate | stamp | | uuid() | | | | ${price}
"""
        },
    ),
    Sample(
        "appearances_text",
        {
            "survey": """
type | name | label | appearance | parameters
text | phone | Phone number | numbers |
text | abroad | Phone number abroad | numbers numbers-phone |
text | weight | Weight | numbers numbers-decimal |
text | story | Tell us more | multiline | rows=5
integer | income | Income | thousands-sep |
integer | taps | Tap to count | counter |
text | link | Our page | url |
text | secret | Code word | masked |
integer | pulse | Heart rate | ex:org.example.pulse(kind='heart') |
"""
        },
    ),
    Sample(
        "appearances_select",
        {
            "survey": """
type | name | label | appearance
select_one size | a | List that opens | minimal
select_one size | b | List with search | autocomplete
select_one size | c | Three columns | columns-3
select_multiple size | d | As many as fit | columns-pack no-buttons
select_one size | e | Goes on by itself | quick
select_one size | f | On a scale | likert
select_one size | g | Quick columns | columns-2 quick
begin_group | table | Table | field-list
select_one size | heading | Size | label
select_one size | shoes | Shoes | list-nolabel
select_one size | hat | Hat | list-nolabel
end_group | | |
""",
            "choices": """
list_name | name | label
size | s | Small
size | m | Medium
size | l | Large
""",
        },
    ),
    Sample(
        "appearances_date",
        {
            "survey": """
type | name | label | appearance
date | a | Without a calendar | no-calendar
date | b | Month and year | month-year
date | c | Only the year | year
date | d | Nepali calendar | bikram-sambat
date | e | Islamic calendar | islamic
date | f | Ethiopian calendar | ethiopian
date | g | Bangla calendar | bangla
"""
        },
    ),
    Sample(
        "appearances_media",
        {
            "survey": """
type | name | label | appearance | parameters
image | a | Sign here | signature | max-pixels=600
image | b | Draw the yard | draw | max-pixels=600
image | c | Mark the leak | annotate | max-pixels=600
image | d | Take a new photo | new | max-pixels=600
image | e | Photo of yourself | new-front | max-pixels=600
video | f | Film yourself | new-front |
geopoint | g | Point on the map | maps |
geopoint | h | Point anywhere | placement-map |
image | i | Photo that keeps its place | keep-location | max-pixels=600
geopoint | j | A look that nobody knows | placement-maps |
"""
        },
        warnings=("appearance_unknown@survey!D11",),
    ),
    Sample(
        "groups",
        {
            "survey": """
type | name | label | relevant | appearance
text | village | Village | |
begin_group | home | The home | |
integer | rooms | Rooms | |
begin_group | roof | The roof | ${rooms} > 0 | field-list
text | material | Made of | |
integer | roof_age | Years since repair | |
end_group | | | |
end_group | | | |
begin group | last | | |
note | bye | Goodbye | |
end group | last | | |
"""
        },
    ),
    Sample(
        "table_list",
        {
            "survey": """
type | name | label | hint | appearance
begin_group | habits | How often do you … | One answer on each line | table-list
select_one often | wash | wash your hands? | |
select_one often | boil | boil the water? | |
end_group | | | |
""",
            "choices": """
list_name | name | label
often | never | Never
often | some | Sometimes
often | always | Always
""",
        },
    ),
    Sample(
        "repeats",
        {
            "survey": """
type | name | label | constraint | constraint_message
begin_repeat | member | A person in the home | |
text | member_name | Name | |
integer | member_age | Age of ${member_name} | . >= 0 and . < 130 | Between 0 and 129
end_repeat | | | |
"""
        },
    ),
    Sample(
        "repeats_counted",
        {
            "survey": """
type | name | label | repeat_count | calculation
integer | visits | How many visits? | |
begin_repeat | visit | Visit | ${visits} |
date | on | On which day? | |
end_repeat | | | |
begin_repeat | twice | Every measurement is done twice | 2 |
decimal | length | Length in centimetres | |
end_repeat | | | |
begin_repeat | extra | One more than the visits | ${visits} + 1 |
text | reason | Reason | |
end_repeat | | | |
calculate | mean_length | | | sum(${length}) div count(${twice})
"""
        },
    ),
    Sample(
        "repeats_nested",
        {
            "survey": """
type | name | label | calculation
begin_repeat | house | House |
text | road | Road |
begin_repeat | person | Person in the house |
text | who | Name |
integer | years | Age |
calculate | line | | position(..)
calculate | house_line | | position(../..)
end_repeat | | |
calculate | people | | count(${person})
calculate | oldest | | max(${years})
end_repeat | | |
calculate | houses | | count(${house})
calculate | names | | join(', ', ${who})
calculate | first_road | | indexed-repeat(${road}, ${house}, 1)
note | end_note | ${houses} houses, first on ${first_road}. ${names} |
"""
        },
    ),
    Sample(
        "select_from_repeat",
        {
            "survey": """
type | name | label | choice_filter
begin_repeat | child | Child |
text | child_name | Name of the child |
integer | child_age | Age of the child |
end_repeat | | |
select_one ${child_name} | eldest | Who is the eldest? | ${child_age} > 0
"""
        },
    ),
    Sample(
        "cascade",
        {
            "survey": """
type | name | label | choice_filter
select_one district | district | District |
select_one upazila | upazila | Upazila | district = ${district}
select_one village | village | Village | district = ${district} and upazila = ${upazila}
""",
            "choices": """
list_name | name | label | district | upazila
district | north | North district | |
district | south | South district | |
upazila | river | River upazila | north |
upazila | hill | Hill upazila | south |
village | old | Old village | north | river
village | new | New village | north | river
village | far | Far village | south | hill
""",
        },
    ),
    Sample(
        "cascade_external",
        {
            "survey": """
type | name | label | choice_filter
select_one district | district | District |
select_one_external village | village | Village | district=${district}
""",
            "choices": """
list_name | name | label
district | north | North district
district | south | South district
""",
            "external_choices": """
list_name | name | label | district
village | old | Old village | north
village | far | Far village | south
""",
        },
    ),
    Sample(
        "choices_from_files",
        {
            "survey": """
type | name | label | parameters | choice_filter | appearance
select_one_from_file shops.csv | shop | Which shop? | value=code label=title | |
select_multiple_from_file goods.xml | goods | Which goods? | | |
select_one_from_file wells.geojson | well | Which well? | | | map
select_one_from_file staff.csv | staff | Who came? | randomize=true | team = 'a' | minimal
"""
        },
        files=("shops.csv", "goods.xml", "Wells.geojson", "notes.csv"),
        warnings=(
            "media_file_missing@survey!A5",
            "media_file_case@survey!A4",
            "media_file_unused",
        ),
    ),
    Sample(
        "external_data",
        {
            "survey": """
type | name | label | calculation
csv-external | prices | |
xml-external | rules | |
text | item | Item |
calculate | price | | pulldata('prices', 'price', 'item', ${item})
calculate | rule | | instance('rules')/root/item[name = ${item}]/text
calculate | total | | sum(instance('prices')/root/item[group = 'food']/price)
note | shows | ${price} ${rule} ${total} |
"""
        },
    ),
    Sample(
        "entities_create",
        {
            "survey": """
type | name | label | save_to
text | tree_name | Name of the tree | species
geopoint | place | Where is it? | geometry
integer | height | Height in metres | height
""",
            "entities": """
list_name | label | create_if
trees | concat(${tree_name}, ' ', ${height}) | ${height} > 0
""",
        },
    ),
    Sample(
        "entities_update",
        {
            "survey": """
type | name | label | save_to
select_one_from_file trees.csv | tree | Which tree? |
integer | height | Height now | height
""",
            "entities": """
list_name | label | entity_id
trees | | ${tree}
""",
        },
    ),
    Sample(
        "entities_upsert",
        {
            "survey": """
type | name | label | calculation | trigger | save_to
select_one_from_file trees.csv | tree | Which tree? Leave it out for a new one. | | |
text | tree_name | Name of the tree | instance('trees')/root/item[name = ${tree}]/label | ${tree} | species
integer | height | Height now | | | height
""",
            "entities": """
list_name | label | entity_id | create_if | update_if
trees | ${tree_name} | coalesce(${tree}, uuid()) | ${tree} = '' | ${tree} != '' and ${height} > 0
""",
        },
    ),
    Sample(
        "entities_repeat",
        {
            "survey": """
type | name | label | save_to
text | farm | Farm |
begin_repeat | animal | Animal |
text | animal_name | Name | animals#title
integer | animal_age | Age | animals#age
end_repeat | | |
""",
            "entities": """
list_name | label
animals | ${animal_name}
""",
        },
    ),
    Sample(
        "languages",
        {
            "survey": """
type | name | label::English (en) | label::বাংলা (bn) | hint::English (en) | hint::বাংলা (bn) | constraint | constraint_message::English (en) | constraint_message::বাংলা (bn) | required | required_message::English (en) | required_message::বাংলা (bn) | media::image::English (en) | media::image::বাংলা (bn) | guidance_hint::English (en) | guidance_hint::বাংলা (bn) | big-image::English (en) | big-image::বাংলা (bn) | audio::English (en) | audio::বাংলা (bn) | video::English (en) | video::বাংলা (bn)
text | name | Name | নাম | Full name | পুরো নাম | string-length(.) > 1 | Too short | খুব ছোট | yes | Please write a name | নাম লিখুন | name_en.png | name_bn.png | Ask politely | ভদ্রভাবে জিজ্ঞাসা করুন | name_large_en.png | name_large_bn.png | name_en.mp3 | name_bn.mp3 | name_en.mp4 | name_bn.mp4
select_one yes_no | pond | Do you have a pond? | আপনার কি পুকুর আছে? | Any size | যেকোনো আকার | | | | | | | pond_en.png | pond_bn.png | Also a shared one | যৌথ হলেও | | | | | |
""",
            "choices": """
list_name | name | label::English (en) | label::বাংলা (bn)
yes_no | yes | Yes | হ্যাঁ
yes_no | no | No | না
""",
            "settings": """
form_title | form_id | version | default_language
Languages | languages | 2026010101 | বাংলা (bn)
""",
        },
    ),
    Sample(
        "languages_with_gaps",
        {
            "survey": """
type | name | label::English (en) | label::Bangla (bn) | hint::English (en)
text | name | Name | নাম | Full name
integer | age | Age | |
""",
        },
        warnings=(
            "translation_missing@survey!D3",
            "translation_column_missing@survey!E1",
        ),
    ),
    Sample(
        "bangla_names",
        {
            "survey": """
type | name | label | relevant
text | নাম | আপনার নাম কী? |
integer | বয়স | আপনার বয়স কত? | ${নাম} != ''
note | শেষ | ধন্যবাদ, ${নাম}। আপনার বয়স ${বয়স}। |
"""
        },
        title="বাংলা ফর্ম",
    ),
    Sample(
        "constraints",
        {
            "survey": """
type | name | label | constraint | constraint_message | required | relevant
text | card | Card number | regex(., '^[A-Z]{2}[0-9]{4}$') | Two letters and four digits | yes |
integer | sons | Sons | . >= 0 and . <= 20 | From 0 to 20 | true() |
integer | girls | Daughters | . >= 0 | Not below 0 | ${sons} > 0 |
date | since | Since when? | . <= today() | Not after today | no | selected('a b', 'a') or not(${sons} = 1)
"""
        },
    ),
    Sample(
        "random_choices",
        {
            "survey": """
type | name | label | parameters
integer | draw | Any number |
select_one card | first | Choose a card | randomize=true
select_multiple card | more | Choose more cards | randomize=true seed=42
select_one card | same | Same order as before | randomize=true seed=${draw}
""",
            "choices": """
list_name | name | label
card | red | Red
card | blue | Blue
""",
        },
    ),
    Sample(
        "all_settings",
        {
            "survey": """
type | name | label | bind::odk:length | body::accuracyThreshold
text | plot | Plot number | 10 | 5
""",
            "settings": """
form_title | form_id | version | instance_name | submission_url | auto_send | auto_delete | style | client_editable | allow_choice_duplicates | namespaces | attribute::ex:kind
All settings | all_settings | v7 | concat('Plot ', ${plot}) | https://forms.example.org/submit | true | false | pages theme-grid | yes | yes | ex="https://example.org/ns" | test
""",
        },
    ),
    Sample(
        "encrypted",
        {
            "survey": "type | name | label\ntext | secret | A secret",
            "settings": """
form_title | form_id | version | public_key | submission_url
Encrypted | encrypted | 1 | TUlJQklqQU5CZ2txaGtpRzl3MEJBUUVGQUFPQ0FROEE | https://forms.example.org/submit
""",
        },
    ),
    Sample(
        "last_saved",
        {
            "survey": """
type | name | label | default
text | team | Which team? | ${last-saved#team}
integer | number | Number | ${last-saved#number} + 1
"""
        },
    ),
    Sample(
        "pictures",
        {
            "survey": """
type | name | label | image | big-image | audio | video | autoplay
select_one animal | seen | Which animal did you see? | yard.png | yard_large.png | question.mp3 | | audio
note | film | Watch this | | | | how_to.mp4 |
""",
            "choices": """
list_name | name | label | image | big-image | audio | video
animal | cow | Cow | cow.png | cow_large.png | cow.mp3 | cow.mp4
animal | goat | | goat.png | | |
""",
        },
    ),
    Sample(
        "excel_cells",
        {
            "survey": """
type | name | label | default | constraint | relevant
integer | rooms | How many rooms? | | |
decimal | share | Which share? | | |
text | code | “Code” of the house | | . != ‘none’ |


select_one floor | floor | Which floor? | | |
note | last |   Thank\u00a0you   for \u00a0 everything  | | |
""",
            "choices": """
list_name | name | label
floor | | Ground
floor | | First
floor | | Yes, the roof
""",
        },
        cells={
            "survey!D2": 3.0,
            "survey!D3": (0.45, "0%"),
            "survey!D4": (7, "000"),
            "choices!B2": 0,
            "choices!B3": 1.0,
            "choices!B4": True,
        },
        warnings=(
            "cell_shown_differently@survey!D3",
            "cell_shown_differently@survey!D4",
        ),
    ),
    Sample(
        "excel_dates",
        {"survey": "type | name | label | default\ndate | day | Which day? |\ntime | hour | What time? |"},
        cells={"survey!D2": datetime.date(2026, 12, 6), "survey!D3": datetime.time(8, 30)},
        warnings=("cell_is_date@survey!D2", "cell_is_date@survey!D3"),
    ),
    Sample(
        "old_names",
        {
            "Survey": """
Type | Name | Caption | Read Only | Relevance | Constraint Message | Constraint | media:image
begin group | main | Main | | | | |
text | one | First | | | | | one.png
add integer prompt | two | Second | no | ${one} != '' | Too large | . < 9 |
select one from colour | three | Third | | | | |
select all that apply from colour | four | Fourth | | | | |
q geopoint | five | Fifth | | | | |
end group | | | | | | |
""",
            "Choices": """
list name | value | caption
colour | r | Red
colour | g | Green
""",
        },
    ),
    Sample(
        "functions",
        {
            "survey": """
type | name | label | calculation
date | born | Date of birth |
select_multiple pet | pets | Pets |
geopoint | home | Home |
geoshape | land | Land |
calculate | years | | int((today() - ${born}) div 365.25)
calculate | how_many | | count-selected(${pets})
calculate | first_pet | | jr:choice-name(selected-at(${pets}, 0), '${pets}')
calculate | nice_date | | format-date(${born}, '%e %b %Y')
calculate | letters | | concat(substr('abcdef', 1, 3), translate('x', 'x', 'y'), string-length('four'))
calculate | numbers | | round(pow(2, 3) + sqrt(16) + abs(-1) + pi(), 2) mod 5
calculate | choice | | if(selected(${pets}, 'cat') and not(false()), 'cat', coalesce('', 'none'))
calculate | far | | distance(${home}, '23.8 90.4 0 0')
calculate | size | | area(${land})
calculate | same | | once(random())
calculate | print | | digest('text', 'SHA-256', 'hex')
calculate | list | | checklist(1, 2, 'yes', 'no')
calculate | clean | | normalize-space('  a  b ')
calculate | parts | | substring-before('2026-12', '-') * 1 + number(substring-after('2026-12', '-'))
calculate | clock | | format-date-time(now(), '%H:%M')
calculate | day | | decimal-date-time(date('2026-01-01'))
calculate | tests | | boolean-from-string('1') or contains('abc', 'b') or starts-with('abc', 'a') or ends-with('abc', 'c')
""",
            "choices": "list_name | name | label\npet | cat | Cat\npet | dog | Dog",
        },
    ),
    Sample(
        "more_old_type_names",
        {
            "survey": """
type | name | label
start time | s |
end time | e |
get today | t |
device id | d |
int | one | A number
string | two | A text
gps | three | A place
photo | four | A picture
date time | five | A day and time
percentage | six | A share
q picture | seven | Another picture
add note prompt | eight | A note
select one from colour | nine | One
select all that apply colour | ten | More
""",
            "choices": "list_name | name | label\ncolour | r | Red\ncolour | g | Green",
        },
    ),
    Sample(
        "more_appearances",
        {
            "survey": """
type | name | label | appearance
barcode | code | A code | front
image | me | A picture | new-front
text | silent | A secret word | hidden-answer
date | d1 | Date | coptic
date | d2 | Date | persian
date | d3 | Date | myanmar
date | d4 | Date | buddhist
date | d5 | Date | gregorian
integer | n1 | A number | spinner
decimal | n2 | A direction | bearing
select_one abc | s1 | One | horizontal
select_one abc | s2 | Two | horizontal-compact
select_one abc | s3 | Three | compact
select_one abc | s4 | Four | quickcompact
select_one abc | s5 | Five | columns
select_one abc | s6 | Six | list
select_one abc | s7 | Seven | image-map
select_one abc | s8 | Eight | columns-3 no-buttons
select_one abc | s9 | Nine | minimal search
begin_group | wide | Side by side | w4 field-list
text | left | Left | w1
text | middle | Middle | w2
text | right | Right | w1
end_group | | |
""",
            "choices": "list_name | name | label\nabc | a | A\nabc | b | B",
        },
    ),
    Sample(
        "more_functions",
        {
            "survey": """
type | name | label::English (en) | calculation
decimal | x | A number |
calculate | round_trip | | sin(${x}) + cos(${x}) + tan(${x}) + asin(1) + acos(1) + atan(1) + atan2(1, 2)
calculate | powers | | exp(1) + exp10(2) + log(3) + log10(100)
calculate | smallest | | min(1, 2, ${x}) + max(1, 2, ${x})
calculate | as_text | | string(${x})
calculate | as_truth | | if(boolean(${x}), 'yes', 'no')
calculate | weights | | weighted-checklist(1, 3, 'yes', 1, 'no', 2)
calculate | moment | | date-time('2026-12-26T10:00:00')
calculate | time_only | | decimal-time('06:00:00')
calculate | decoded | | base64-decode('aGVsbG8=')
calculate | filled | | count-non-empty(${x})
select_one colour | paint | Paint |
calculate | mixed | | count(randomize(instance('colour')/root/item))
calculate | same_place | | current()/../x
calculate | words | | jr:itext('/data/paint:label')
""",
            "choices": "list_name | name | label::English (en)\ncolour | r | Red\ncolour | g | Green",
        },
    ),
    Sample(
        "comments_and_gaps",
        {
            "survey": """
type | name | label | disabled | my notes
text | a | First | | ask the team
text | b | Never shown | yes |

 | | | | a line with only a remark
text | c | Third | no |
""",
            "Read me": "This sheet is only for people\nand is left out of the form",
        },
        warnings=("row_skipped@survey", "column_ignored@survey!E1"),
    ),
    Sample(
        "unused_and_unclear",
        {
            "survey": """
type | name | label | relevant | default | apearance | label_bn
text | status | Status | | Dhaka - North | minimal | অবস্থা
integer | b | Number | status = 1 | | |
date | c | Day | ${b} > 1 and today() > 2026-01-01 | | |
text | A | One | | | |
text | a | Two | | | |
""",
            "choices": "list_name | name | label\nnever | 1 | One\n | 2 | Two",
        },
        title="Unused",
        warnings=(
            "name_used_by_export@survey!B2",
            "default_read_as_formula@survey!E2",
            "name_without_braces@survey!D3",
            "date_without_quotes@survey!D4",
            "name_differs_by_case@survey!B6",
            "column_misspelt@survey!F1",
            "column_language_style@survey!G1",
            "choice_list_unused@choices!A2",
            "choice_without_list@choices!A3",
        ),
    ),
    Sample(
        "formula_on_many_lines",
        {
            "survey": """
type | name | label | calculation | relevant
begin_repeat | house | House | |
text | road | Road | |
integer | rooms | Rooms | |
end_repeat | | | |
calculate | first | | indexed-repeat(\\n  ${road},\\n  ${house},\\n  1) | indexed-repeat(${rooms},\\n${house}, 1) > 0\\nand count(${house}) > 0
"""
        },
        # pyxform fails over a line break inside indexed-repeat(), so the twin has none there.
        twin={
            "survey": """
type | name | label | calculation | relevant
begin_repeat | house | House | |
text | road | Road | |
integer | rooms | Rooms | |
end_repeat | | | |
calculate | first | | indexed-repeat( ${road}, ${house}, 1) | indexed-repeat(${rooms}, ${house}, 1) > 0\\nand count(${house}) > 0
"""
        },
        changes=("line_break@survey!D6", "line_break@survey!E6"),
    ),
    # With a trigger a calculation is an action and not a standing rule, so these are no circles.
    Sample(
        "triggers",
        {
            "survey": """
type | name | label | calculation | trigger | default | relevant
integer | kg | Kilograms | ${lb} * 0.5 | ${lb} | |
integer | lb | Pounds | ${kg} * 2 | ${kg} | |
text | visitor | Who came? | | | |
integer | visits | Visits so far | ${visits} + 1 | ${visitor} | 0 | ${visitor} != ''
dateTime | changed | Last change | now() | ${visitor} | |
"""
        },
    ),
]
