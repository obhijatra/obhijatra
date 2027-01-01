<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0021 Work starts from a row of a shared list

1 January 2027. Accepted.

A team that visits the same households again and again looks for the household first and then decides what to do there. So far it was the other way round: open a form, and look for the household in it.

## Which forms go with a row

**Decision.** The page of a row in the collection app offers every form on the device that asks for a row of this list: with a `select_one` question whose choices come from the file that is this list, and whose answer is the row's ID. The app reads that from the form. Nobody has to set up anything, and it cannot go out of step with the form.

- The question counts wherever it stands, except in a repeat. A form with such a repeat is about several rows, and nobody could say into which entry the row belongs. Of several such questions the first one counts.
- A form is not offered if it is closed, belongs to another project or has not arrived in full. The server does not send a device the forms that its person may not fill in.
- If the list has a column named `forms`, a row is offered only the forms whose form IDs stand there, with spaces between them. An ID that has a space in it works too. A row with nothing in it is offered none.

A press starts the form with the row chosen. It is an ordinary answer: the person can change it, and whoever goes back at once has begun nothing. A question that is asked only after another answer has the row chosen when its turn comes.

**If the question does not offer the row**, because its `choice_filter` waits for an earlier answer, or because a newer version of the form has no such question, the form does not start. The app says which question of which form does not offer the row, with a way back and a way to fill in the form without it. If the row has left the device meanwhile, it says that instead. Otherwise somebody would fill in a form in the belief that it is about this household.

**What was done already.** Below the forms stand the drafts and the finished records on this device that are about the row. The app knows them by the row's ID among their answers, and keeps those IDs, 200 at most, with the title of each record, encrypted like it. So a record also counts that was not begun from the row, and a draft in which somebody has chosen another row since does not count any more.

**Turned down.**
- *A setting that ties forms to lists.* One more thing to forget, and it would say the same as the form.
- *A form that opens with the row chosen although its filter leaves it out.* The form engine would take the answer away as soon as something before it is answered, or the office would get a record that the form does not allow.
- *Answering the earlier questions from the columns of the row*, so that the filter lets it through. What the filter compares can be a calculation; a guess that is sometimes wrong is worse than a plain sentence.
- *Tasks with a date and a state on the server.* That is a plan of work, not a list. The column `forms` gives an office that plans in a spreadsheet the most useful part of it.

## The list on the device

**Decision.** Beside the name the page of a list shows up to three columns that the person chooses, two on a phone. It orders by name, by a column or by the last change, shows only the rows with one value in one column, and puts rows into groups by a column, with their number, closed at first. The choice is kept for each list, encrypted on the device like everything else. A search looks at the name, at the columns that show and at the names of the groups, and not at anything else: otherwise a row would be found for a reason that nobody sees. While somebody searches, all groups are open. The search answers to every letter at once, also to one that the keyboard of a phone is still putting together into a word; with the short wait that other searches have, a row could move away from under the finger of somebody who pressed it just then.

Numbers are ordered by size, in either kind of digits; then come words, and last what is empty. A device has a list with up to 50,000 rows, so only the rows near the screen are drawn, and everything but the names is read when a column, an order, a filter or a group asks for it.

For the order by the last change, a row now brings the time of that change from the server (`at` in the pull item, [contracts/osp-v1.md](../../contracts/osp-v1.md)). A device that does not know the field passes it by, and one that gets a row without it takes the change as the oldest.

**Measured** in Chromium with a processor six times slower, 20,000 rows with four columns (`web/tests/collect/rows.spec.ts`): 0.4 s to the names for the first time, 0.4 to 0.5 s to open the list, 0.1 to 0.3 s for a search, 0.3 s for twelve letters typed one after another, 1.0 s for three columns in another order, 0.5 s for groups. While somebody scrolled the page never stood still for longer than 0.11 s.

**Turned down.**
- *The office decides the columns for everybody.* Whoever plans the day needs other columns than whoever knocks on doors. An office can still name its most useful columns first.
- *Several filters at once, and ranges of values.* A search and one filter find a row; who analyses data does it on the website.
- *An index for every column.* It would be written for each row that arrives, on a slow phone, for orders that hardly anybody uses.

## Who gets a row

**Decision.** A list can give its rows to everybody, to the person that each is given to, by a column that is compared with a detail of the person, or by **both**: then one of the two is enough. And the column can hold **several values** with spaces between them (`several` in the settings of the list), for example the teams that share a village, or the codes of two people.

- With `several`, the detail of the person has to stand in the column between spaces or at an end. So a detail that has a space in it, such as the name of a village, still works, and `north` is not found in `northern`. A detail is always one value: `north south` is not two teams. Somebody who belongs to both needs a value of their own in the rows, or is given the rows by name. The page of the rules says so. Only the first 1,000 characters of the column count.
- The limit of a role on the same column of the same list reads it in the same way, on the website and in exports. Everywhere else a value is compared as a whole, as before.
- A change of these rules, of the column or of who a row is given to reaches the devices with the next exchange. A row that is no longer for somebody leaves their device.
- The server decides all this. A device only keeps what it gets, so neither app had to learn anything.

**Kept quick.** For lists with `several` the server keeps the words of the column in a table of their own (`entity_words`). A value of several words, such as `Char Kalia`, is looked for by the word that the fewest rows have: the names of many villages begin with the same one. Limits of which one is enough are asked one by one and put together, because a database that gets them in one question reads the whole list. For a page of 500 rows for one phone, out of 100,000 rows for 500 people: on SQLite 0.4 ms for the rows given to somebody, 3.5 ms by a column, 3.1 ms for both, 7 to 8 ms with several values; before, the two that existed took 165 ms or more. On PostgreSQL 1 to 3 ms throughout. For a value of two words whose first word stands in every row it is 12 ms on SQLite and 7 ms on PostgreSQL (by the first word it was 300 ms and more on both). Importing 100,000 rows takes about twice as long into a list with several values (27 to 29 s instead of 14 to 16 s on SQLite, 12 s instead of 8 s on PostgreSQL) and as long as before into any other.

**Turned down.**
- *Several values in every list, without asking.* A column with "Char Kalia" would suddenly be two values, and every import would pay for it.
- *A search inside the column* (`LIKE '% north %'`) instead of the table. No index helps it, so each question of each phone would read the whole list.
- *A comma or a semicolon between values.* A form writes the answers of a `select_multiple` question with spaces between them, so a form can fill such a column as it is.
- *More indexes for SQLite.* Two of them were measured: they gained little and made every import take twice as long.
