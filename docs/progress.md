<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Progress

Newest first. Facts only: what was built, how it was checked, what is still open. Counts per platform come from `python3 tracker/check.py`.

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
- **After that.** Corrections that the office asks for, finished records to look at, messages, shared lists, settings, and the office's orders to lock, to send again and to wipe.
- English and Bangla, light and dark, letters up to twice the size.

**What proves it**

- Every change runs the tests of the app on GitHub. Most of them use a made-up phone and a made-up server, whose connection breaks and whose clock turns as a test needs it.
- 251 small stories about filling in forms, the same as for the browser (`conformance/`), run with two versions of JavaRosa, the form engine, and on virtual phones with Android 10 and Android 17.
- On these two virtual phones, with the memory and the screen of a cheap one, the app also joins the real server program, sends a record, corrects it and sends a photo from the camera. The encrypted store and the reading of codes are tried there as well.
- `tracker/features.json` names the tests for each of the 159 features that count as passing on Android. The other 415 count as failing, also those that are only partly there or that no test shows, such as drawing on a photo.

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
- *An office without internet whose server has made its certificate itself.* The app accepts only certificates that Android accepts by itself, also when somebody has installed another one on the phone. It cannot reach such a server yet.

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
- **Not built yet:** public forms in the browser, drawing a form on the screen instead of in a spreadsheet, passing data on to other systems, keys for other programs, an export of the audit log, links between an office server and a cloud server, and a connection for the app ODK Collect.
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
