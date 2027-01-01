<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Progress

Newest first. Facts only: what was built, how it was checked, what is still open. Counts per platform come from `python3 tracker/check.py`.

## 1 January 2027: work that starts from a row of a shared list

Somebody who visits the same households again begins with the household, not with the form ([0021](decisions/0021-work-from-a-row.md)).

**New**

- On the page of a household, or of any other entry of a list, the collection app in the browser offers the forms that ask for an entry of this list. A press starts the form with the household already chosen; it can still be changed. Nobody has to set anything up: the app reads it from the form. A column "forms" in the list can say which forms go with which entry.
- If the form would not offer the household at the start, for example because its choices wait for an earlier answer, the app says so in a sentence and does not start a form in which the choice is missing. If the office has taken the household away meanwhile, it says that.
- The drafts and finished records about the entry that are on the device stand on the same page.
- The page of a list shows up to three columns beside the name (two on a phone), in the order of the name, of a column or of the last change, with a filter for one value and with groups. The choice is kept on the device for each list. With 20,000 entries on a processor six times slower, opening the list took about half a second, a search up to 0.3 and another order 1.0.
- A list can give an entry to the person it is assigned to and, at the same time, to everybody whose team or area stands in a column. That column can hold several values with spaces between them. A change reaches the devices, and an entry that is no longer for somebody leaves theirs.
- The guide for forms explains how this is used.

**Corrected on the way**

- With keyboards that put words together, as those of most phones do, a press right after typing in a search was lost. All searches of the website and the collection app now count such letters at once, and those of the collection app answer to every letter.
- For a team or village whose name begins with a common word, the server read the whole list for every page that it sent to a phone. Such a page now takes about 10 thousandths of a second instead of 300 to 400 (100,000 entries).
- The collection app tells two records apart by their form and their ID wherever it looks for what the office has said: forms that make the ID from an answer can give two records the same one.

**Open**

- The Android app gets the right entries, but has neither the forms on the page of an entry nor the columns, order, filter and groups of a list.
- A list can be grouped by one column, not by one inside another.
- Somebody who belongs to two teams needs a value of their own in the list, or has to be given the entries by name. The page of the rules says so.
- Several values in the column make an import slower: for 100,000 entries 27 to 29 seconds instead of 14 to 16 on SQLite, and 12 instead of 8 on PostgreSQL.
- The Bangla wording is a draft. The speed was measured with a slowed-down browser on a computer, and nobody has tried the search with the keyboard of a real phone.

## 1 January 2027: e-mail from the server, for whoever wants it

The server works without e-mail as before. Whoever has a mail server can now let the links for passwords go by e-mail.

**New**

- **E-mail, if you want it:** under *Settings*, *E-mail*, a server can be given a mail server. A trial message shows whether it works and says in plain words what is wrong: a wrong name or password, a mail server that wants a sign-in, or a certificate for another name, out of date, or from an authority this computer does not know. Everything works without e-mail, too.
- **Only somebody with every right on the server**, such as an owner, chooses the mail server and the address of the server, because password links go through the one and begin with the other. Others who may change settings see both and can send the trial message.
- **Invitations by e-mail:** the link with which somebody chooses a password can be sent in that person's language. It stays on the page to be copied, also when the mail server says no.
- **Forgotten password:** people get a link by themselves, at most three messages an hour. The page never says who has an account, the second step stays on, and the old password works until a new one is chosen.
- **Word of every changed password** goes to the person by e-mail.
- **An old password can be ended at once** when a link for a new one is made. The person is signed out of the website everywhere and their keys for programs end; their devices stay connected. The letter says so, and the link works for 7 days.
- Why it is as it is: [0020](decisions/0020-e-mail.md).

**Open**

- E-mail has been tried only with a made-up mail server in tests, not with a real provider.
- The Bangla wording of the pages and letters is a draft.
- Messages that wait for another try are lost when the server restarts, and the server does not notice a message that comes back later.
- Links are sent to one person at a time.
- Signing in at the mail server through a provider's web page (OAuth) is not offered.

## 1 January 2027: forms by link, other survey apps, and other programs

**Built**

- **Forms by link.** A form can be answered without an account, by a link or a QR code: by anyone, once from each browser, or with a link of their own for each person in a shared list. A link can have a beginning and an end, a highest number of records, a limit for each network address, and a small sum that keeps simple programs out without asking another company. First answers and the language can stand in the address. After sending there is a text of one's own and a page to go on to. The page fits into a frame on another website.
- **Without a connection.** A form that was opened once opens again, unfinished answers wait in the browser, and finished ones are encrypted and sent as soon as the page is open and the server can be reached. For sensitive questions and shared computers the office can switch that off.
- **Links in the office**: give out, change, pause and end them; see how many records came; make links for a whole list of people and take them along as a spreadsheet; see who has answered.
- **Other survey apps.** ODK Collect and others that speak OpenRosa can fetch the forms of a project and send records, each phone with a password of its own. Nobody gets in that way until an administrator allows it. What is weaker is in [`security/limits.md`](security/limits.md).
- **Keys for other programs**, with an end and with only the rights that somebody ticks, and a description of every request in the format OpenAPI, which the server makes from its own code ([`api.md`](api.md)).
- **Webhooks**: a project tells another program when a record comes in, is corrected, reviewed, deleted or brought back. Messages are signed, wait when the other side cannot be reached, and are tried again with growing pauses. The website shows each message and what was answered. Addresses inside the office's own network are refused unless an administrator has named them. After a backup was put back, webhooks wait until somebody has looked at them.

**How it is checked**

- The server's tests run on SQLite and on PostgreSQL. Among them: a stand-in for ODK Collect, written from what that app is known to send; every request that the description names, compared with what the server really answers; and names that lead to another address between two looks.
- 39 tests open public forms in a browser, and 48 use the pages of the office, in Chromium, Firefox and WebKit. They cut the connection in the middle of a file, lose the answer of the server, open two tabs, and change the same link from two places. Every page is looked at in light, dark and high contrast, English and Bangla, on desktop, tablet and phone, and with letters of twice the size.

**Found by separate automatic reviews, and corrected**

No human being has reviewed this yet. The reviews were made by separate sessions of Claude, the AI that also wrote the code; none of them had taken part in writing it, and another session checked each finding.

- The first reviews confirmed 58 faults, about 20 of them serious. Among them: on a phone without free space the page could not open a form or lost answers; a limit for each network address shut out a whole school behind one address; files that were sent without a record could fill the server's disk; a form made for another server sent its records there; a deleted row of a list still opened its personal link; and "Delete" did not stop what was on its way.
- A second look at the corrected version confirmed 17 smaller ones. Among them: answers that only the open page still held counted as sent when the page was closed too early; two shared lists under one file name got mixed up in ODK Collect; and a webhook that somebody had put right still waited for up to a day.
- While these were corrected, one more was found in the pages of the office: a date that nobody can read, such as "the day after", was saved as no date at all. Now it has to be corrected first. The form builder saves by itself, so there the field only says what is wrong.
- A last look at these corrections confirmed 7 more, none of them serious. Among them: files without a record could fill the disk over several days, because one that was sent again was not counted again; and a look at the link that came late could take an open form from the screen.
- After the first round of tests in Firefox and WebKit one more look confirmed 6, half of them of medium weight. Among them: the bound on files without a record could itself be used by a single stranger to block the files of a link; and such a file that was sent again stayed longer on the disk than it was counted.
- A look at those corrections confirmed 7 again, one of them serious: with the new bound, many people behind one address who sent photographs at the same moment could have blocked one another for a day on a small disk. The first correction was too weak: whoever began and never finished could still hold up the others, and one stranger a whole class. The division was made anew. Now one address never takes the room of another one, the page says how much a record still brings, and files of which nothing more comes for two hours make way where there is no room. A made-up crowd with people who leave half-way and strangers who fill everything gets through in each of 300 rounds.
- A look at the new division confirmed 4 more, none of them serious: behind a slow line people who were still sending could push out one another's files; the page gave up when that happened three times; an address could keep more than its share when the disk filled up meanwhile; and on a nearly full disk old files made way only after a day. The page now says to which record a file belongs, and its files stay for as long as more of it comes. Sixty made-up people with ten photographs each on one slow line get through in little more than the time that the line needs, though that is four to eight hours. A check of this confirmed 4 rarer cases, all on a disk that other things fill up within hours: one address could then still take or keep more than half of what was left, and a record could push out its own files. Now the room of the moment counts as well, and what an address has beyond its share makes way for others. The two looks after that found 7 small things, all about a disk that is already full, three of them sentences that promised too much; they are corrected as well.
- When this part was joined with the core features below, a look at how the two meet found 2 more faults. A list that a program saved with its key told it the names of people whom it may not see. And where a form makes the ID of a record from an answer, the server refused what came by a link. By a link the form's own rule about the ID is now left out, and every record has a random one. The first correction kept the form's own ID, and another look showed why that is no good: a stranger could have taken the ID of somebody who had not answered yet.
- A round of checks on GitHub found an older fault by chance. Windows lets nobody open a file in the moment in which the server removes it, and a backup that met such a file called it damaged. It now looks once more at the end.
- WebKit, the engine of Safari, showed three faults of the pages: a long choice in a list made the page wider than a phone when letters are large; a label that the keyboard had opened covered the button above it; and the rows of a short list moved a little just after a jump to them, so that a quick press hit the row beside it.

**Open**

- **Not tried with the real ODK Collect app**, nor with any other app that speaks OpenRosa.
- No webhook has been sent to a program on the internet yet, only to programs that the tests start.
- Choices that come from a file or a shared list cannot be sent along with an address yet, such as the village where a poster hangs.
- After sending, people press a button to go on to the page that the office has named; nobody is sent there by itself.
- Webhooks cannot put their own text around the record, and the server sends no e-mail when one fails; the website shows it.
- Programs read records through the API or through files; there is no ready connection for spreadsheets and dashboards that want OData.
- A closed page sends nothing. Answers that wait go out when somebody opens the link again.
- The Bangla wording is a draft.

## 1 January 2027: the core features of the browser app and the server, gone through one by one

Each of the 176 core features that had no proof on the website, in the browser app or on the server was looked up in the code and its tests. Where it worked, a test now shows it; what was small and missing was built. What is large and missing stands at the end.

**New in the collection app in the browser**

- It looks for news by itself, every hour or as often as the person chooses (every 5 or 15 minutes, 1, 6 or 24 hours), as long as it is open. Before, an app that stayed open with nothing to send never asked.
- Changes of a draft can be undone until the draft is closed, and the app remembers the order in which drafts are shown.
- Copies of sent records can be deleted by hand, one or all; never a record that the office does not have yet, nor one whose correction is unfinished or unsent. A copy takes its corrections along.
- If the office asks for a correction of a record whose copy was deleted, the page Forms shows the form, the day, the office's note and what to do.
- A guide names the oldest browsers that can be used ([browsers.md](guides/browsers.md)), and a browser that is too old says so in both languages instead of showing an empty page.
- Corrected: in browsers older than Chrome 110 and Firefox 115 finished records did not arrive after the server had been set up again, and in the oldest of them the chosen colour of a project could not be seen.
- Corrected: a photo could be lost when it was removed while the device was full and the app was then closed.

**New in the questions**

- A choice can have a sound, a larger picture and a video, each with its own button; pressing one does not choose. The buttons stand in their own place also in columns, on a scale and in a ranking on a narrow phone, and with letters twice as large.
- A question for a telephone number or a decimal number asks the phone for the right keys, also in forms written for other tools.
- A form in Arabic, Urdu or another language from right to left turns the whole page round. Questions, pictures, lists that open, tables, rankings and the list of what is wrong all follow. Our own words keep their direction, and the words of the form are marked with its language, so that a screen reader can use the right voice.
- Corrected: the larger picture of a question is the one of the chosen language, not always that of the last one.
- The guide to the first form says what scripts and fonts need: Unicode, and old fonts such as Bijoy.

**New in the rules of forms**

- A number or an ID drawn by chance stays when a draft is opened again or a record is corrected. A correction always has an ID of its own, and so has the correction of a correction: before, the second one could get the ID of the first record again, which the server refuses.
- Corrected in the browser app and on Android: where a form works out the ID of a record from an answer, the record was sent under the ID that it had when it was first saved, and the server put it aside for somebody to look at.
- `person[if(${n} > 1, ${n}, 1)]`, the entry whose number a field says, is the same one on phones and in the browser.
- Two equal places are 0 metres apart, so a line with the same point twice keeps its length; the lines and areas of all entries of a repeat add up. On phones too.
- A record with entries that the form fixes can be corrected, also when their group did not apply before.
- Both apps refuse the same ways through a form with a clear message, instead of opening a form that would leave fields empty on the other.
- 52 more small stories in `conformance/`, 333 in all, and four more forms that both apps must refuse.

**New for the office**

- The audit log can be saved as a CSV file, with the filters of the page, by everybody who may read it. Each download stands in the log itself.
- The CSV file of a shared list says who made each row.
- `obhijatra add-person`, typed on the server's own computer, adds a person with a role, or makes somebody who is there an owner, and prints the link for choosing a password.
- Passwords do not run out, and earlier ones are not checked: [decision 0016](decisions/0016-passwords.md) says why, and where the server asks for less than the guideline of NIST.
- The rules for passwords hold for Bangla as well: ten Bangla digits, or one's own name in Bangla with two digits, are refused. Before, the server counted bytes, and a Bangla letter has three.
- Whoever was signed out while a page stood open and then saves a file (the audit log, a backup, a form or its files) is asked to sign in again, and then the file comes. Before, some of these pages said nothing, or that the server was broken.
- A search in a shared list takes 200 letters in Bangla too; before, it stopped at about 66.
- When a form is refused, the page says why in plain words in many more cases.
- The tests of five parts of the server also run on a computer with an ARM processor at GitHub: backups, encryption, installing, the database and the program itself.

**In the list of features:** of the core features, 94 of 109 on the server and 294 of 316 on the website and in the browser app now have a test by name. They were 74 and 163 before.

**Decided**

- A list of the project takes the place of a file of a form only after one press, "Use the list", and not by itself: whoever may fill in the form then sees the rows of this list on the device.
- Rules are not worked out once more when a record is finished ([differences.md](../conformance/differences.md)), so "on saving" stays open in the list of features.

**Open**

- Missing, and large: a link between an office server and a cloud server, answers sent before their photos, and limits for what a public link may see.
- Missing, and small: "everything only over Wi-Fi", settings for the end page of a form, other ways of updating the forms on a device, the operator `|` between two sets of fields, and a test whether a line crosses itself.
- Nobody has tried a real screen reader, a real iPhone, a really old browser, a Raspberry Pi, or a phone with the certificate of an office server.
- The form builder does not offer the two new kinds of number keys; choices shown as a table have no buttons for sound and video; and three or four columns on a phone leave so little room that long words break in the middle.
- The server's list of weak passwords has no words in Bangla script.
- The new Bangla wording is a draft.

## 1 January 2027: faults of the browser app, corrected

A close comparison of the browser app with the form engine of the phone, and of what it says about sending with what really happens, found faults that no test had shown. They are corrected, each with a test.

**Filling in forms**

- Codes and identity numbers are compared letter by letter, as on the phone: `007` is no longer the same as `7`, and two long numbers that differ in the last digit are no longer equal.
- Where a list offers the people of a household, or a condition reads an answer of it, both apps take the own household. Before, the browser could take the first one, or all, and the Android app refused forms in which people choose each other, such as the mother of a child, or offered no choices as soon as there was a second household. This holds too where the names stand in a group of their own.
- `indexed-repeat(${name}, ${person}, 1)`, the first person of a household, gave the browser the first person of the first household. It is that of the own one now, as on the phone.
- `0.7 + 0.2 + 0.1` is 1. Totals and shares are right after an entry was changed or taken out.
- An answer whose choice has left the list for a moment is not lost when its entry is taken out and put back.
- Words of the form in a calculation follow the language that is chosen. Numbers in labels with HTML or code stand there as they are.
- Choices in random order with a number of one's own (`seed=${number}`) have the order of the person that is asked, on both.
- The area or the length of a way over places that are walked one by one leaves out a place that is still empty. The Android app took it for a point in the Atlantic, and a field had hundreds of square kilometres. That app also understands now when a condition is only a path, such as `${job}[hours > 3]`: whoever has such a job. A number 0 says no there, on both.
- 37 more small stories in `conformance/`, 281 in all, say what both engines have to do; [differences.md](../conformance/differences.md) lists where they still differ and why.

**Sending**

- After a break the app looks at the connection as soon as the wait is over, and it keeps a wait that the server asked for. One press of "Send now" ends the waits once.
- News from the office and large files take turns, so neither holds up the other for good on a poor line.
- The app says what is true: whether only large files are left of a record, whether they wait for Wi-Fi, when it tries again, and that a device was cut off by the office. Nothing is green while something needs a person.
- A part of the app that the browser loses on the way is asked for again; before, its place on the screen stayed empty until the page was loaded anew.
- When somebody joins again with an earlier store on the phone, the office's last orders for it are heard before its records are brought over, and a record that had arrived does not stand as not sent.

**Forms from a spreadsheet**

- The converter names a shared list whose row pyxform would leave out without a word.
- The form builder names more formulas over repeated groups that find nothing, and says nothing where no other way is certain. It gives the right way for a common wish, a name that may stand there only once: `count(${person}[name = current()/.]) <= 1`.

**Open**

- Everything that `conformance/differences.md` lists under "Left as they are".
- When a person has put a calculation right by hand and an entry is added in the middle, the browser keeps what the person wrote and the Android app works it out anew. What is wanted has not been decided.
- In the choice filter of a list, `count(${person}[…])` counts the people of all households, in both apps, because the converter writes it so. And where the names stand in a group and the filter asks for something outside of this group, the converter takes the answer of the person who is asked and not of the one who is offered. Put what the filter needs into the same group.
- The new Bangla wording is a draft. Nothing was tried on a real phone.

## 31 December 2026: live sessions, second part

What was still missing around the event: before it, beside the host, and after it.

**Built**

- **Before:** a sheet to print with the QR code, the code and the address, and the QR code as a file for one's own poster. A page that says whether the network of a room is good enough, at `/live/check/`: how long answers take, whether updates come at once, and whether the connection is encrypted. It cannot say how the network does with a full room.
- **Helpers:** the new role "Live session helper" (`live.lead`) starts polls, looks at texts first and answers questions, but cannot change polls or see the settings.
- **In between:** polls that stay open while others come and go; several polls made into one survey; the order of ideas and questions on the screen, also only those with a star; how many people are writing at the moment; a hint when a question was asked already; a hint to write one idea at a time; all questions put aside at once; a picture alone on the screen first; nearly equal words of a cloud counted as one.
- **After:** figures (who joined, who took part, answers, questions, votes); all results on paper or as PDF; a word cloud as a picture; and a link with which others read chosen results without signing in, for 1 to 90 days or until a host ends it. That page has no names, no own words from surveys, and only polls that nobody can answer any more. The figures of all sessions, of one project or of all, are one file.
- **For the whole organisation:** the settings of the server say whether new sessions ask for names, and whether hosts can choose otherwise.

**How it is checked**

- Server tests on SQLite and PostgreSQL for each of these, and 31 more tests in a real browser. The pictures of all new pages were looked at in English and Bangla, light and dark, on a phone and on a computer, and as PDF.

**Open**

- Not built, on purpose: joining only with an e-mail address or through another service, add-ins for presentation programs, and anything that needs artificial intelligence. Several rooms at once are several sessions.
- The Bangla wording is a draft.

## 31 December 2026: a form builder on the screen

A form can now be made on the website without Excel, and a form that came from Excel can be changed there.

**Built**

- **The outline and the question.** The questions of a form stand on one side, the chosen one beside it as people will see it. On a phone each question is a page of its own. Questions are added, moved, put into groups, copied, also into another form, and deleted, by mouse, touch or with the keyboard alone, with undo and redo.
- **Everything a question can say**: wording in every language, hints, pictures, sound and films, choices from a list of the form, of the project or of a file, choices that belong to an earlier answer, conditions as rows of "question, is, value" or as a formula with help while typing, checks, calculations, looks and limits.
- **Languages** side by side, or as a table that goes to a spreadsheet and comes back translated. **Settings** of the form, and which shared list its answers fill.
- **Changes that take care of each other.** Codes stay with their wording and with the records that hold them, rules follow a name or a code that changes, and conditions keep their meaning when a question changes between one and several choices. What the builder can tell does not follow is named. A piece of a spreadsheet that is pasted over the choices is taken as a whole or not at all.
- **Trying the form** at any moment, as on a phone, without saving it.
- **Saving by itself** as a draft. A form with mistakes is kept as well, but cannot be published; every mistake leads to its place. The builder looks at every formula itself after the converter, because some mistakes would show only on a phone. When somebody else has changed the same form, nothing is overwritten. Without a connection the work stays on the page and is saved later.
- **The rest of a spreadsheet stays**: the builder changes single cells of it. Cells, columns, sheets and formulas that it does not know stay as they were. Comments, drop-down lists, colours, column widths, pictures and charts of an Excel file are not kept (`docs/decisions/0015-form-builder.md`).

**How it is checked**

- About 3,200 small tests, among them round trips: whatever is done and undone, the spreadsheet is the same afterwards. Saving is tried in random orders of typing, undoing, files, lost connections, somebody else who saves too, and days in between: what the server holds is never older than what it had, nothing that was given up comes back, a form is called finished only when it can be published, and "Saved" is shown only when it is true.
- Twelve tests against the real server program, two of them for each of three sizes of screen, which GitHub runs in Chromium, Firefox and WebKit for every change: from an empty page to a published form that is filled in with the collection app, two people at once, a lost connection, the keyboard alone, a phone, and two languages with districts and villages. Every page is looked at in light, dark and high contrast, English and Bangla, on desktop, tablet and phone, and with letters of twice the size.

**Found by separate automatic reviews, and corrected**

No human being has reviewed this yet. The reviews were made by separate sessions of Claude, the AI that also wrote the code; none of them had taken part in writing it.

- They tried the joined version and found 57 faults. A second look at the corrections found 19 more, 5 of them serious: when the converter was slow, an older state could be saved over a newer one for a moment; a picture that could not be saved was not always named; a new photo with the same name could take the place of another question's picture; a file could be lost when the one meant to replace it did not arrive; and a group that repeats as long as the answer is yes was called a mistake.
- A third look found 23 more, among them one that could spoil a form without a word: changing the code of a choice also changed rules about other questions that only looked something up in the same list. Others were that a state which somebody had just given up for a colleague's was saved over it for some seconds, and that a table chosen for one question could take the place of another question's table with the same name.
- What was corrected after the third look was looked at once more. About saving that found nothing critical, one major point and seven small ones, all rare: nobody could keep their work as a copy when a colleague had taken a file out more than a day before, because the server had cleaned that file up. The copy is now made without it, and says that it is missing. About rules and codes it found nine points, four of them major: the page stood still for seconds when a code changed in a form that puts a text together step by step, and three kinds of formulas over repeated groups or several choices went through although the form would not open, or would stop, on a phone.
- A last look before the merge tried saving in 25,000 random rounds and compared some 1,200 formulas with what the engine of the phone makes of them. No usual formula was called a mistake without being one, and no work was lost. It found ten points in rare situations, four of them major: undoing a rule for a shared list could block choosing its rows; a form could count as finished although a table lacked a column; a repeat inside a repeat could be counted wrongly without a word; and a condition that kept a form from being published did not show what was wrong with it. The check of these corrections found that some of the new advice for repeats inside repeats was wrong; it was written anew, looked at again and written once more, because it still guessed where nobody can know which entry is meant. Now it shows both ways there, or says nothing. A further look found seven rare cases, one of them major, where two names in one condition belong to the same entry; they are corrected. The advice was compared with worked-out results in both engines in about 1,500 cases.
- All are corrected, most with a test of their own, except the many lines in the audit log, which are left on purpose (see below).

**Open**

- Not tried with a real screen reader, on a real phone or by touch dragging on one.
- The Bangla wording is a draft.
- Not built: ready-made forms to start from, a library of questions to use again, a view of all values while trying a form, and two people writing in one form letter by letter.
- Every automatic save of a draft stands in the audit log with up to three lines, one for each of its two files and one for the draft, and one more for each new picture, sound, film or table. This stays, because every change by a person belongs there.
- Hidden questions with which a form makes a new row of a shared list show as calculations.
- A formula that makes an ID with `uuid()` inside `coalesce()` gives another ID when a sent record is corrected; the builder writes `once(uuid())`, but nothing warns about the other way in a spreadsheet.
- Where the row of a shared list takes an answer from a repeat further inside, the builder advises `sum(${age})` in that same field. If no group holds the saved answers, the converter then still refuses the form, and says that the sum belongs in a calculation of its own.
- What the builder says about formulas that a phone cannot work out is not said when a spreadsheet is brought in from a file; it shows once the form is opened in the builder. Some rare formulas are not named: calculating with codes, `search()`, a number question as the first value of `selected()`, a name without `${…}` in the square brackets behind a question, and, outside of a repeat or in another one, comparing each of its entries with the highest or the sum of all, as in `count(${member}[age = max(${age})])`, which counts every entry; `max(../member/age)` is right there.
- Some formulas over repeated groups give one answer in the browser and another one on a phone, and nothing warns about them. `${member}[position() = count(${member})]/name`, the name of the last entry, gives the first one on a phone; `count(../member)` in the square brackets is right in both.
- From inside both of two nested repeats, a formula that begins with the outer one and goes on to the inner one, such as `count(${member}/illness[cost > 5])`, looks only at the illnesses of the same member, and nothing says so. `count(../../../member/illness[cost > 5])` takes those of all members when the question stands directly in the inner repeat.
- From a group or a repeat further inside, a formula that begins with one answer of the entry around it and names another one, such as `sum(${age}[${sex} = 'f'])`, finds nothing. The builder does not say so, because it cannot know whether that one answer is meant or those of all entries. The same holds from a repeat further inside for `count(${member}[age > max(${cost})])`: `max(illness/cost)` is the highest cost of the member that is looked at, `max(current()/../../illness/cost)` that of the member with the formula.
- From inside a repeat, `sum(${age})` and `sum(${member}/age)` take only the one age of the same entry, and the builder does not say so when no condition stands behind them. The sum of all is `sum(${member}[true()]/age)` there.
- When no answer at all is saved to a shared list, its row belongs to the repeat of the answers that name it. The builder still says there that the answer comes from a repeat, although it is right.

## 31 December 2026: installing, updating and going back

**Built**

- **`obhijatra install`** copies the program to its place and makes it a service that starts with the computer, on Linux, Windows and macOS. It asks who will use the server and where the backups go, and says what is wrong in plain words.
- **`obhijatra update`** fetches the newest release, says what is new, copies the database and puts the new version in place. If that version does not start, everything goes back by itself; only PostgreSQL needs a new, empty database for that. `obhijatra go-back` does the same days later.
- **An office without internet** gets encryption from the server's own certificate. A page explains for each kind of phone and computer how to install it, and the overview warns before it ends.
- **A container image** that holds the program and nothing else.
- **Releases**: GitHub builds, tries and signs the programs and leaves a draft; only the owner publishes it ([how](releasing.md)). With them come checksums, a list of every library inside, and the licence texts. No release has been made yet.

**How it is checked**

- On GitHub's own Linux (two kinds of processor), Windows and macOS computers, three versions are really installed one after the other, one of them broken on purpose: install, back up, refuse a damaged download, update, go back, survive the broken one, stop, start, serve an office with its own certificate, take away and install again, with the data still there each time. On Linux the same is done with the container.
- With a computer that is only pretended, every single step of installing, updating and going back goes wrong once, and the power is cut at each: a server must run again afterwards, by itself or with the one command that the message names. Ctrl-C and a closed window are tried with real programs.
- The way back with PostgreSQL, into a new database, is tried with real versions on Linux.

**Open**

- Nothing was tried on a real Raspberry Pi, an old laptop, or a rented server; GitHub's computers stand in for them.
- The program does not check by itself who made a release ([decision 0014](decisions/0014-installing.md)); that can be checked by hand.
- Windows and macOS warn before they open the program, because neither maker knows it.

## 31 December 2026: the Android app, from the invitation to the corrected record

The Android app is no longer an empty screen. A person joins a server with it, fills in forms without a connection, sends the records and corrects what the office sends back. **There is no release to install, and no real phone has been used yet.**

**What the app does**

- **Joining.** With a QR code, a photo of one, a link or a code that is typed. The app checks that it talks to the right server before it hands the code over. Several people can use one phone, each with a PIN and an encrypted store of their own. Nobody can leave a server while finished records wait.
- **Filling in.** Text, numbers, dates and times, one choice or several (also from long lists with a search), rankings, scales, places, photos, files, bar and QR codes, signatures, groups and repeats. Conditions, calculations and rules of the form, in every language that the form has. Drafts save themselves, and are there again after the app was closed or has died.
- **Sending.** By itself as soon as the connection is good, also in the background and while the app is locked, or at the press of a button. A large file goes on where it stopped, and can wait for Wi-Fi. A record counts as sent only when the server has confirmed it.
- **An office without internet.** The app also reaches a server that has made its certificate itself (`--office`), and nobody has to install a certificate on the phone for it: what the server says about itself is signed, and the QR code tells whose signature counts ([decision 07](../android/docs/decisions/07-a-server-with-its-own-certificate.md)). Whoever stands in between gets neither the code nor a record. When the server moves to an address that it has announced, the phones find it there, also with a new certificate.
- **A code from somebody else.** Anybody can make a code and say that his server is yours. When a server has another key than the one this phone knows, the app sends nothing and asks the person first. Without that question a false server could sign for records that never arrived, and the phone would delete them.
- **After that.** Corrections that the office asks for, finished records to look at, messages, shared lists, settings, and the office's orders to lock, to send again and to wipe.
- English and Bangla, light and dark, letters up to twice the size.

**What proves it**

- Every change runs the tests of the app on GitHub. Most of them use a made-up phone and a made-up server, whose connection breaks and whose clock turns as a test needs it.
- 251 small stories about filling in forms, the same as for the browser (`conformance/`), run with two versions of JavaRosa, the form engine, and on virtual phones with Android 10 and Android 17.
- On these two virtual phones, with the memory and the screen of a cheap one, the app also joins the real server program, sends a record, corrects it and sends a photo from the camera. The encrypted store and the reading of codes are tried there as well.
- `tracker/features.json` names the tests for each of the 182 features that count as passing on Android. The other 392 count as failing, also those that are only partly there or that no test shows, such as drawing on a photo.

**Found by separate reviews, and corrected**

No human being has reviewed this yet. The reviews were made by separate sessions of Claude, the AI that also wrote the code; none of them had taken part in writing the part that it looked at, and another session checked each finding.

- Two reviews of the whole app found 67 faults. A third, after these were corrected, found 19 more. Each is corrected, with a test for nearly all of them that fails without the correction.
- The worst of the third: after an entry of a list was taken out, an average could be wrong; an entry could not be added where households and people both stand in groups; "7. How many people live here?" was shown without its number or as question 1; the phone's password manager was offered the PIN; and after joining again twice, a record that had arrived could stand as not sent for good.

**What is missing in the app**

- *Recording sound or film.* A file that is on the phone already can be chosen. When a form asks for a new recording, or for sound in the background, the app says that it cannot do this. A form that always insists on a new recording stays closed.
- *Lines and areas, and choosing a place on a map.* There is no map. A place comes from the phone or is typed as coordinates. A form that always insists on a line or an area stays closed as well.
- *Choosing by touching a picture.* The choices stand in a list instead. So do choices that a form wants as a table, in columns or along a line.
- *The Nepali and the Myanmar calendar.* The app asks for the ordinary date and says so. The Ethiopian, Coptic, Islamic, Persian and Buddhist calendars are there, but no test has chosen a day in them on the screen.
- *Starting other apps, reading the compass, printing, and videos that belong to a question.* The app says so at the question. Sounds of a question do not start by themselves.
- *The log of how a form was filled in* (`audit`), and following the way of a person in the background. **The app does not say so:** a form that asks for the log opens like any other, and the record comes without it.
- *Notifications.* Whoever does not open the app does not hear of a message or a correction.
- *A way without a server:* forms and records cannot be handed over as files. A finished record cannot be deleted by hand, nor used as the start of a new one.
- *Live sessions.* People take part in them with the browser of the phone.

**Not tried**

- No real phone, so no real camera, no satellites and no weak hardware. A virtual phone on a fast computer says little about speed.
- No real screen reader (TalkBack). Tests check what the app hands to one, not how it sounds.
- The Bangla wording is a draft that nobody has approved.
- No outside expert has audited the app. The limits of its design are in `docs/security/limits.md`.

## 27 to 31 December 2026: live sessions

Somebody with a computer and a screen asks a room, and people answer on their own phones, without an app and without an account.

**Built**

- **Joining** with a code of six digits, a word, a link or the QR code on the screen; if the host wants, with a passcode or a name. A page says before the first answer whether hosts will see the name. Once a host has opened a session, it can let people in and end by itself at set times.
- **What can be asked:** one or several choices, also with pictures and with one's own words; quizzes with time, points and a table of the best; word clouds; open answers; ratings; rankings; surveys of several questions; ideas with groups; and questions of the audience, with votes, replies and topics.
- **Moderating:** where it is switched on, for questions, open answers and ideas, others see a text only after a host has looked at it, and exactly as the host has read it. Hosts can also correct, hide, mark, answer and delete, many at once, and keep a list of words that wait for a look.
- **Three views:** the pages for hosts on the website, the page for the big screen, and the page for phones (86 kB for the first visit).
- **Results** stay on the server that asked. They can be exported as Excel and CSV files; an export of a session without names holds no names and no times. After 90 days, or as long as the host chose, single answers are deleted and totals stay.
- **Rights:** `live.host` prepares and leads, `live.results` sees results and exports. The ready-made role "Live host" has both.

**How it is checked**

- The server's tests run on SQLite and on PostgreSQL. Every route is called by a stranger, by somebody without roles and by somebody from another project.
- 88 tests in a real browser against the real server program: a lost connection, an answer whose receipt was lost, two tabs of one person, a network that lets no continuous updates through, moderation, a quiz, two hosts at once, people who may only read, and what a host can do by mistake in front of a full room, such as pressing a button twice. axe-core checks each page in several sizes, colours and languages.
- `contracts/vectors/live.json` holds examples of points, totals and words that the server and the pages must work out alike.
- **A thousand people who all answer within two seconds** are played through on GitHub's computer for every change, with both databases. The job "Server with a lot of data" shows how long each step took and how much memory the program needed, and fails when it is too much.

  [Measured on 31 December 2026](https://github.com/obhijatra/obhijatra/actions/runs/52950503179/job/163938699987), all people on the same computer as the server:

  | | SQLite | PostgreSQL |
  |---|---|---|
  | Memory of the server program before anybody joins | 46 MB | 42 MB |
  | The most memory at any time | 169 MB | 166 MB |
  | A new poll has reached the last person after | 0.04 s | 0.08 s |
  | An answer is saved and confirmed: half of them, the slowest | 0.01 s, 0.06 s | 0.01 s, 0.08 s |
  | The complete result has reached the last person after | 0.5 s | 1.0 s |
  | The Wi-Fi fails and all come back within two seconds: the slowest | 0.03 s | 0.05 s |

**Found by separate reviews, and corrected**

No human being has reviewed this yet. The reviews were made by separate sessions of Claude, the AI that also wrote the code; none of them had taken part in writing it.

- Four of them looked at privacy and abuse, at simultaneous changes and lost data, at the pages for phones and the screen, and at the pages for hosts. Others checked each finding: 89 faults, 10 of them serious. The worst: one participant could stop the answers of everybody else from being saved; "without my name" was not kept where names were required; with moderation on, a changed name reached the screen unseen; twenty mistyped passcodes locked out everybody behind the same Wi-Fi; an end in the past deleted all answers minutes later; and pressing a button twice asked the next question of a quiz or showed a text that nobody had read.
- The new tests for these corrections found five more: for example, a second press on "Next" could finish the poll that had just begun, and a very long name made the page wider than a phone.
- Two more looked at the corrected version, and two others checked what they had found: 24 faults, six of them serious. In the export, the number beside a named text or the points of a quiz led to the other answers of the same person once the name had been taken away; hosts did not see new answers in a survey until they loaded the page again; a question that waited for its turn was sent under the name of the next person who used the phone; "Start" pressed twice showed the right answer; and "Show after all" pressed twice also showed the next text that was put aside. All are corrected, each with a test.
- When this work was joined with the backups, a new test showed that PostgreSQL could not have put back a session with more than about 75 entries and replies. That is corrected too.

**Open**

- In an office without internet the server makes its own certificate (`--office`, see `server/README.md`), because phones should not send names and answers over a connection that anybody nearby can read. Everybody who joins a session there has to install it on their phone first, or their browser warns them. There is no simpler way in yet.
- No list of unwanted words comes with the server.
- The Bangla wording is a draft that nobody has approved yet.
- Nothing was tried on a real phone, on a real projector, with a real screen reader or in a real room.
- The written answers in a survey cannot be looked at one by one first. They stay with the hosts until the results of the survey are shown; then everybody sees them, except those with an unwanted word.
- After a quiz question a person's own points can come about two seconds later than the right answer, because the server still waits for answers that were given in time.
- When two tabs of one browser are open, one of them learns of an answer in the other only after it is loaded again.
- Not built: joining with a list of e-mail addresses, several rooms in one session, a video above the questions, a link to results that expires, a look at how sessions went over time, and saving a word cloud as a picture. `tracker/features.json` lists every feature.

## 31 December 2026: a server that somebody without training can keep safe

**Built**

- **Backups.** The server copies everything into one encrypted file while people go on working, by itself every night or week, and again before a new version changes the database. It reads each file back from start to end and puts the rows into a new database once. A code that is shown once, or a key of the organisation, opens it.
- **Putting back.** `obhijatra restore` tests a backup or puts it back, on the same computer or a new one, also from the built-in database into PostgreSQL and the other way round. What was there is moved aside, not deleted.
- **The page "Server"** on the website: backups with their timetable, the room on the disk, work that is not finished, the version, and the licence texts of all libraries, which `obhijatra licences` shows too. The overview warns when nobody has set up backups, when the last one failed, and when the last good one is too old.

**How it is checked**

- On both databases: every table comes back as it was; a changed, cut or mixed-up file is refused; files that the server itself had lost are named, and older backups are then kept; nothing readable shows in a backup; people can send records while one is made.
- In a browser, against the real program: a server with a record and a photo is backed up and thrown away; a new one is made from the file and the code, and shows both. The phone then sends the record that was newer than the backup once more (tested without a browser).

**Found by separate automatic reviews, and corrected**

No human being has reviewed this yet. The reviews were made by separate sessions of Claude, the AI that also wrote the code; none of them had taken part in writing it.

- Four of them looked at the backups, the page, the commands and the documents; four others tried every fault again. 63 were confirmed, 14 of them serious. The worst: a wrong clock could make the server delete its newest backup; with the disk for backups pulled out, the server went on writing them to its own disk; a restore that broke off half-way left old and new data mixed; the page called a backup ready that had broken off; and the overview hid warnings about backups from the person who looks after them.
- Three more tried the corrected version, and three others tried their faults again. That brought 27, 3 of them serious: two servers with one folder for backups replaced each other's file; and a restore that was cut off at its last step, or could not write the new key file, could not be undone without damage. They are corrected too.
- A last look at those corrections found 7 more, none of them serious. For example, a server that was moved to another computer together with its backups took the disk for backups for missing, and the overview did not say that photos were missing in the last backup. All are corrected, each with a test.

**Open**

- The largest backup tried holds a few megabytes. How long one takes with many gigabytes of photos is not measured yet.
- A backup always holds everything. With much more than 100 GB of photos, a daily one takes much room and time.
- Backups on the same disk as the data do not help when that disk breaks. The website says so, and does not carry them anywhere by itself.

## 26 and 27 December 2026: from a spreadsheet to a checked record

The parts that were built side by side now work as one: a form goes from a spreadsheet to a browser without internet, the record comes back to the server, and somebody checks it on the website.

**Built**

- **Forms.** A spreadsheet in the XLSForm format becomes a form inside the browser. Mistakes are explained in plain words, with the cell. Files that belong to a form, versions, trying a form before it is published, and keys for end-to-end encryption.
- **Filling in.** A collection app in the browser that works without internet: joining with a code or a link, a PIN, forms with every type of question that the form engine supports, unfinished and waiting records, corrections that the office asks for, shared lists, messages.
- **Sync.** Records travel signed and encrypted a second time, and arrive once, also when the connection breaks in the middle.
- **Records.** A table, one record with its files and history, checking, corrections, two versions side by side, a bin, charts, a map, checks, and export as CSV, Excel, JSON, GeoJSON, SPSS and Stata.
- **Shared lists.** Made on the website or by a form; rows from a CSV file with a look at what the import would change; search, history, giving rows to people. When two people changed the same value of a row, one of the two counts, by the setting of the list; the website keeps both and marks the row until a person has looked. A change that arrives before the one it builds on waits for it, and after 5 days a person decides.
- **Devices.** Who has which phone or browser, when it was last in contact, what it has not sent yet, and what is wrong with it in plain words. Codes to connect devices, one by one or on a printed sheet. Lock, ask to send again, disconnect, and wipe.
- **Messages** to a team, to a role or to certain people, with who has received them.
- **Website for the people who manage it**: first set-up, signing in, people and roles, projects, settings, and the log of who did what. English and Bangla; light, dark and high contrast; letters up to twice the size; usable with the keyboard alone.
- The wording of the website (`strings/`). The Bangla is a draft that nobody has approved yet.

**How it is checked**

- The server's tests run on SQLite and on PostgreSQL.
- The website is tried in a real browser against the real server program: every flow with its errors, people without the right, a lost connection and two people at once. axe-core, a program that looks for barriers for people with disabilities, checks each page in several sizes, colours and languages.
- Small stories about filling in forms, and forms that must be refused (`conformance/`), say what the browser must do. They are told in Chromium, Firefox and WebKit; the Android app has to pass the same ones (first section of 31 December).
- GitHub makes the converter, the website and the server program once for every change, and tries them in Chromium, Firefox and WebKit, the browser engine of Safari. Pictures of what fails are kept for seven days.
- Everything that is passed on names its authors: `PROVENANCE.csv`, `THIRD-PARTY-NOTICES.txt`, and a licence check that now also covers the Python packages of the converter.

**Found by separate automatic reviews, and corrected**

- Separate sessions of Claude, which had not written the code, reviewed the server, the website and the checks themselves; no human being has done so yet. A second one confirmed 95 faults, 21 of them serious. The worst: a collector could fetch rows of a shared list outside their own area; an encrypted correction could blank a readable record; answers that depend on dates, times or patterns came out wrong in the browser; a record could be deleted after a wipe although it had never been sent; saving an old page could switch a switched-off account on again; no check stopped a red change to the website or the server.
- Another one then tried every correction on the joined version. That brought smaller faults, among them one where two corrections had met; they are corrected too.

**Open**

- **No outside expert has audited anything.** Do not use it for real data yet.
- **Not built yet:** public forms in the browser, passing data on to other systems, keys for other programs, links between an office server and a cloud server, and a connection for the app ODK Collect.
- Nothing was tried on a real phone, on a real iPhone, with a real screen reader or on a Raspberry Pi. WebKit in the tests is not Safari itself; its camera, sound and video were not tested.
- A spreadsheet can say for its form whether finished records go by themselves and whether people may correct sent ones (`auto_send`, `client_editable`). The server reads this but does not take it over yet; choose it in the settings of the form.
- What the browser cannot do in a form, and where it differs from the Android engine, is listed in `conformance/web-gaps.md` and `conformance/differences.md`.
- In the feature list "ios" means: proven in WebKit, Safari's engine, by a test. Nothing in it was proven on an iPhone.
- Shared lists, rare cases in which a row is marked although nobody has to look, or changed without a mark:
  - When a correction that was put aside, a new visit and a further correction meet in one row, the row can be marked for a person to look at although nobody would have to.
  - A row that was given up for a correction says so only in its own mark, not at the record.
  - If a record and its correction both wait for an earlier visit, and a person drops only what the record wants, the correction is passed over when the visit comes. If both wanted the same, nothing says so.
  - If a person lets one correction count and later another one that the phone had made from the record itself, only the first changes the list. The record says so if the two differ, but not if they say the same and a visit in between has changed the row.
  - When a person has carried out changes by hand although an earlier visit was missing, a last correction that only repeats an earlier one can count as newer than a visit between the two. The same happens when a person has put a further correction aside and the phone has got the row anew since. The correction then replaces what the visit has changed, and the row is not marked.
- In a slow or dead connection a single piece can take up to about 35 minutes before the app gives it up and tries again. After a break of the connection in the middle of a short exchange, the next try can come up to five minutes later.
- An order to a phone, such as a wipe, cannot be taken back once it is given.
- A ranking that nobody has to answer is emptied without a message when its list has got a new choice since (`conformance/web-gaps.md`).
- In a repeat with a number that another answer gives, bringing back about 200 entries at once can take a minute in a form with many formulas.
- A table on the website with more than 120 records: after the last "Show more" the keyboard goes back to the top of the table.
- PostgreSQL is accepted only with databases in UTF-8.
- **Open licence questions**, for the owner to decide: the two Python packages pyxform and openpyxl, which are inside the converter, hold a few short pieces that they credit to a forum answer, a blog, two published recipes and a program whose page is closed. Both packages are published under licences that are allowed here. The licence check names each piece in its report (`licensing/reviewed-libraries.yaml`, at the end).
- The limits of the design are in `docs/security/limits.md`.

## 26 December 2026: the server core and the plan for all platforms

**Built**

- Architecture, eleven decision records, and the contracts between devices and server (`docs/`, `contracts/`).
- Server core in Go: encrypted SQLite or PostgreSQL, key file, encrypted file store, 33 capabilities with ready-made and own roles, sign-in with an optional authenticator app, invitations, projects, tamper-evident audit log.
- Website project (Vue 3, strict TypeScript) with typed calls to the server; its types are generated from the Go code.
- Feature tracker: all 909 features, every one starting as failing.
- GitHub checks for the server (both databases, race detector, known weaknesses, four computer types, four packages also on Windows) and the website (types, tests, build, size of each page, licences).
- Licence check for the server and the website: it reads what is really built in, on every computer type and in the tests; a licence counts only when its text is one we know word for word (apart from its title and the names of the holders) or have reviewed; code packed inside other packages must be known, as far as the package shows what is in it; Google and Firebase libraries are refused by name.

**Found while testing, and fixed**

- A people manager could have made a password link for someone who can read data, and so read it. Links and device codes now need every right the person has, both when they are made and when they are used. They also need the right to read the shared lists of the projects where that person fills in forms, because a device of theirs receives them.
- Many wrong passwords sent at the same moment could have slipped past the lock. Each try is now checked against the lock again in the database transaction that decides it.
- A rule that managers must use an authenticator app was shown but not enforced. The server now enforces it. "Managers" are all people with a sensitive right, also in only one project.
- **A separate review** by four reviewers, each checked by a second one, confirmed 84 faults in the first version of this work before it reached `main`. The serious ones: a limit to certain rows could be escaped by changing a person's properties; on PostgreSQL two requests at the same moment could remove the last owner or slip past the lock; a network that opens HTTPS could have put its own keys in place of a new device's. All are fixed with a test each, or written into the contracts where the code does not exist yet.
- The feature tracker could not fail on GitHub, because its result was lost, and it took any text in any file as proof. Both are fixed. The workflow rules now refuse a check whose result is lost because it is piped into `tee`, `cat`, a loop, a group of commands or a file; they do not judge other pipes.
- The licence check took a well-known licence with an added limit ("not for commercial purposes") for the well-known one, and did not see libraries used only on Windows or only in tests.

- **A second review** of the corrected version, again with every point checked by someone else, confirmed 45 smaller faults and none that was serious. Examples: a visitor who asks for much and reads nothing could fill the server's memory; whoever could make a device code for a collector could read shared lists that they may not see; changes could wait for ever behind a dead connection to PostgreSQL; the contracts did not say what happens to waiting records after a device is connected again, or to a shared list when a record is edited. Each correction was checked by someone who had not written it, in up to four rounds. What is left on purpose is in `docs/security/limits.md`.

What was open then and still is stands in the section above.
