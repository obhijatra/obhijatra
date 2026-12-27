<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Differences between the two engines

What `@getodk/xforms-engine` 1.2.0 (browser) and JavaRosa (Android; its source was read on 26 December 2026) do differently by themselves, which of the two counts, and where it is put right. "Browser layer" is `web/src/engine/`, which rewrites the form before the engine sees it and replaces some of the engine's functions (`library.ts`: `number`, `today`, `now`, `date`, `format-date`, `format-date-time`, `decimal-date-time`, `decimal-time`, `regex`, `position` and `distance`; `date-time` is added). How rules read what is in a record is set in one place, where the engine follows a path (`reading.ts`). The layer also completes the rows that the engine finds for a question's list (`offers.ts`).

## Put right in the browser layer: JavaRosa's way counts

| What | Browser engine by itself | JavaRosa, and Obhijatra | Tested by |
|---|---|---|---|
| A calculation that says yes or no | writes `true` or `false` | writes `1` or `0` | `functions.json`, `legacy.json` |
| Yes or no in a branch of `if()`, or in `once()` and `coalesce()` | writes `true` or `false` | writes `1` or `0` | `functions-more.json` |
| Such a field compared with `'true'` or `true()` | never equal once it holds `1` | equal | `legacy.json` |
| A field on its own as a rule (`relevant="/data/x"`) | yes, even when it is empty | yes when it is filled in and not 0 | `legacy.json` |
| What does not apply, in a rule: the people of a household that refused, an income that is asked only of adults. | there, and empty: `count()` counts it, `join()` leaves a gap for it, `position()`, `checklist()` and a comparison with `true()` find it, so `sum() div count()` is wrong | not there, whatever the function or the operator. Only a condition in square brackets and the number in `indexed-repeat()` look at all entries, hidden ones too. | `applies.json`, `not-asked.json` |
| A path that leads to nothing, compared with something | never true, also `= ''` and `!=` | an empty text | `not-asked.json` |
| `indexed-repeat()` with a number that is empty, or below 1 | empty | the first entry | `not-asked.json` |
| `distance()` of one place, `position()` of an entry that is not there | empty | 0 | `not-asked.json` |
| A full path within an entry of a repeat (`/data/hh/age`) | the first entry, or all of them | this entry | `legacy.json`, `names.json` |
| A whole number in a question that takes decimals, in a label, a calculation or a rule | `5.0`, as in the record: "You said 5.0 taka" | `5`. The record itself has `5.0` in both. | `decimals.json` |
| Rounding a half: `round(-2.5)`, `round(1.005, 2)` | `-3`, `1` | `-2`, `1.01` | `functions-more.json` |
| `regex()` | yes when a part of the answer fits; `\p{L}`, `(?i)` and `\@` do not work | yes when the whole answer fits; letters, digits (`\d`) and spaces of every script, as on Android; a pattern that names the dot below a letter by itself takes ড়, ঢ় and য় too | `patterns.json` |
| A date in a calculation or a comparison | days and hours since 1970 in Greenwich, so 20850.75 instead of 20851 in Dhaka, and 6.96 days in a week when the clocks go forward | whole days by the calendar where the person is | `dates.json` |
| Two times: `. > ${start}`, `${end} - ${start}` | never true, and empty | parts of a day | `dates.json` |
| `date()` and `format-date()` of a number, also from another field; `date()` of a moment | `Invalid Date`, or empty; the time of day stays | the date | `dates.json` |
| A number that goes into a field of type date, such as the default `today() + 7` | stays empty | the date | `dates.json` |
| `format-date()` and `format-date-time()` of a time | empty | the time | `dates.json` |
| A question with triggers (`xforms-value-changed`) goes away and comes back | its triggers fire, and write over what a person has corrected | they fire when an answer is given: by a person, by another trigger, or by the form itself when the record or the entry begins (the browser layer takes them out of the form; `triggers.ts`) | `triggers.json` |
| A first answer (`setvalue` when the record or an entry begins, a default such as `today()`) for a question that does not apply yet, or for an attribute such as the ID of a row | never worked out, so the question is empty when it shows | worked out like all others, in the order of the form; in an entry that is added, those of the entry come before those of the entries within it. Nothing is hidden at that moment: such rules read questions that do not apply, and calculations that follow from earlier first answers. What applies and what a list offers does not follow from that: it is decided without what is hidden. | `first-answers.json`, `nested.json`, `refusal.json` |
| What the device puts in by itself (`jr:preload`), in a question that does not apply yet | there when the question shows, but no first answer can read it and a draft loses it | first answers read it, and a draft keeps it | `full-paths.json` |
| The same in an entry that is added to a repeat, hidden or not: the day in each entry | empty | there as in the first entry, and first answers read it | `nested.json` |
| A question that has to be answered loses its answer, because an earlier answer changes and the choice is no longer in the list. The answer was there when the question was made: a record or a draft that is opened, an answer filled in beforehand. | not asked again, so the record is finished without the answer; a rule that the answer broke goes on standing in the way | asked again; no rule is broken by an answer that is not there | `dropped.json` |
| A finished record is corrected and a group applies that did not before: a refusal becomes a 'yes' | the repeats in the group have no entry, so nobody is asked for the first person | each has its first entry, as in a new record, but without first answers | `corrected.json` |
| An answer in the words of a choice, in a repeat: "Child of ${name}" | the name in the first entry | the name in the entry in which the question stands, also when the question is named by its full path in quotation marks, `jr:choice-name(/data/plot/district, '/data/plot/district')` | `choice-names.json`, `full-paths.json` |
| A first answer in the words of a choice, whose list is narrowed down by an answer that does not apply yet | empty | the words of the choice | `refusal.json` |
| `is-selected`, `enclosed-area`, `version()`, `date-time()` | not known | known | `names.json`, `dates.json` |
| `search(…)` lists and `select_one_external` | no choices | choices from the file (ODK Collect does this, not JavaRosa) | `search.json`, `lists.json` |

## Better than both: the Android app has to do the same on top of JavaRosa

| What | Both engines by themselves | Obhijatra | Tested by |
|---|---|---|---|
| The number for a counted repeat goes down | the entries stay, and are sent | the last entries are taken out and kept aside, with the draft as well when it is closed; they return if the number goes up again, with the same IDs for the rows that they make | `counted.json`, `rows.json` |
| The number breaks its own rule, for example 200 people in a household | 200 entries are made at once | more than 20 new entries wait until the number is right, and there are never more than 1,000 | `counted.json` |
| A record or a draft holds a choice that has left the list since: a visited household, a colleague who has left | both take the answer out without a word | the answer stays. That question, and no other, still offers the choice after those of the list, marked as no longer in the list, with its code where the row is gone altogether. A record that is only looked at shows it too, and entries that were taken out or kept aside bring it back. An answer that leaves the list because the person changes an earlier answer is taken out, as in ODK Collect. A kept one is taken out only when an earlier answer rules it out for certain: the filter asks that the choice equals an answer (`village = ${village}`, alone or joined by `and`), and that answer becomes another one. With any other filter, such as "not chosen yet in another entry" or `selected(${villages}, village)`, it stays, marked, until the person takes another. | `kept.json`, `houses.json`, `taken.json` |
| A refusal is corrected to a 'yes', and the first entry that is then there makes a row of a list | the browser engine has no entry; in JavaRosa the row has an empty ID | the row has its ID | `corrected.json` |
| A ranking whose list changes: a choice drops out because an earlier answer changed, or a new one joins it | the browser engine takes out what is no longer in the list and puts what is new at the end, an order that nobody gave; JavaRosa keeps the old ranking, also of the other village | the ranking is empty, and a question that has to be answered is asked again. A list that only changes its order leaves it alone. A record that is only looked at shows the ranking as it was given. | `ranking.json` |
| `count-if`, `sum-if`, `min-if`, `max-if`, `join-if`, `index()`, `count-items`, `item-present`, `distance-between`, `choice-label`, `empty`, `linebreak` | not known | known, with the meaning they have in the tools that have them | `names.json` |
| `date(decimal-date-time(${day}) + 30)`, the way ODK's help writes it, where the clock is ahead of Greenwich | the browser engine gives the right day; JavaRosa the day before, 29 days on | the right day, 30 days on. Within `date()`, and in what goes into a field of type date, `decimal-date-time()` counts days as `number()` does. | `dates.json`, `functions.json` |
| A date in a calculation without a type: `${day}`, `today()`, `date()` | `2026-12-26` in the browser; `2026-12-26T00:00:00.000+06:00` in JavaRosa | `2026-12-26` | `dates.json`, `functions.json` |
| A pattern in `regex()` that is not a pattern | the browser engine leaves the rule out and takes every answer; JavaRosa stops when it comes to the question | the form is refused when it is opened, with the question and the pattern | `refused-pattern.json` |
| A function nobody knows | the browser engine leaves the field empty; JavaRosa stops when it comes to the question | the form is refused when it is opened, with the names of the functions | `refused-function.json` |
| Typed text | kept as typed | stored in one form (NFC, with য় and its like as one character), without characters XML cannot hold; forms, their files and the rows of shared lists come in the same form (`contracts/xform-profile.md`, section 3), so a comparison letter by letter and a range of letters in a pattern need nothing more | `types.json`, `household.json`, `search.json`, `patterns.json` |

## Left as they are

- A first answer that comes from a calculation: the browser has the result. JavaRosa has it only where the calculation follows from an earlier first answer; one that does not, such as `concat('a', 1)`, is empty at that moment. Entries that are added later have it in both.
- Several entries that a number asks for at once: the browser makes them all and then fills them in, one after the other; on Android each is made when the person comes to it. A first answer that counts the entries, such as `count(${visit})`, therefore differs.
- `count(${person})` written within an entry of `person` itself: the browser counts all entries, which is what the author of "person 2 of 3" means. In JavaRosa the bare name of a repeat means the entry it stands in, so the result is 1. Nor does JavaRosa work out anew what an entry reads of the others when one of those changes. For the same result in both, count in a calculation outside the repeat and use that.
- A list that is narrowed down by an answer that does not apply, or no longer: in the browser as if that answer were empty. JavaRosa works a list out anew only when the answer itself becomes another one, so the list stays as it was when it was first needed; that can be when a first answer looks up the words of a choice, while nothing is hidden (`refusal.json`, in a test for the web only).
- A question with several choices that has to be answered, and all of whose choices drop out of the list: asked again in the browser. JavaRosa takes an answer with no choice in it for an answer (`dropped.json`, in a test for the web only).
- An answer that has dropped out of its list because an earlier answer changed: in the browser it is there again when the earlier answer is put right while the record is open. In JavaRosa it is gone (`ranking.json`, in a test for the web only).
- A repeat that has a condition of its own, not one of a group around it, has no entry when a correction makes it apply: in both. The person has to add the first.
- Triggers that set each other off without coming to rest: the browser stops after 100 in turn and names the question in the errors of the record; JavaRosa stops with an error.
- `uuid(12)` gives the beginning of a UUID in the browser, which can hold a dash, and letters and digits on Android. Both are random.
- Records made by JavaRosa before version 7 write a time as `06:30:00.000+06:00`; both engines now write `06:30:00`. Both forms must be read.
- A number with a time of day, or one that is written with hours (`%H`), counts from 1970 in Greenwich in both, as `decimal-date-time()` gives it, while `${moment} + 0.5` counts by the calendar where the person is. For a moment half a day later write `decimal-date-time(${moment}) + 0.5`.
- `format-date()` of a whole number, where the clock is behind Greenwich: that day in the browser, the day before in JavaRosa.
- A date or a time compared with a text in quotation marks by `<` or `>`: the browser reads the date in the text; in JavaRosa it is never true. Write `${day} > date('2026-01-31')`.
- `date()` of a text that has a time of day in it keeps that time in JavaRosa. In the browser it is the day.
- `int()`, `round()`, `max()`, `min()` and `sum()` of a time or a moment: JavaRosa drops the time of day (and makes 0 or a negative number of a time); the browser does not. The last digits of a difference between two times can differ. Round it.
- `%b` and `%a` in `format-date` give English names in the browser and names in the phone's language on Android. Use `%m` where the record must be the same.
- A path that leads to several entries, where a rule needs one value, such as `${name}` outside the repeat: the browser takes the first, and a comparison is true when it is true of any of them. JavaRosa stops with an error as soon as there is a second entry. Use `indexed-repeat()`, `join()` or a condition.
- A decimal of ten million or more, or below a thousandth: `12345678.5` and `0.0005` in the browser, `1.23456785E7` and `5.0E-4` in JavaRosa, in the record as in texts. A calculation in a field of type decimal that comes to a whole number is written `4.0` in the browser and `4` in JavaRosa. The numbers are the same.
- An entry by its bare number, `/data/person[2]/name`: that entry in the browser, nothing in JavaRosa. Write `[position() = 2]`. A condition that is only a field, `count(${person}[income])`: true in the browser when something is in it, never in JavaRosa. Write `[income != '']`.
- `distance()` between two places of which one is missing: empty in the browser. JavaRosa takes the missing one for 0, 0 in the Atlantic, 10,000 km away.
- `string(number(${x}))` of an empty field: empty in the browser, `NaN` in JavaRosa.
- A first answer that reads a question whose condition follows from a first answer before it: the browser still reads it, as nothing is hidden at that moment. In JavaRosa that condition has been worked out by then, and the answer is empty when it does not hold.
- The browser engine also knows XPath functions that JavaRosa does not (`ceiling`, `floor`, `last`, `lang`, `id`, `name`, `local-name`, `namespace-uri`, `substring`). A form for both must not use them.
