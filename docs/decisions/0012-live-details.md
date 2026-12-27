<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0012 How live sessions work inside

27 December 2026. Accepted. Adds to [0011](0011-live-sessions.md); [the contract](../../contracts/live-v1.md) has the details.

**A session in use is kept in memory, and the database has everything that must last.** One program serves one database, so every change to a session passes through one place, one after another. What a thousand phones ask for at the same moment is worked out and written as JSON once. After a restart the session is read again and nobody notices more than a pause. Turned down: asking the database for every phone (too slow on a small computer), and keeping answers in memory only until later (a power cut would lose them).

**Answers are saved together.** Those that arrive within 20 thousandths of a second go into one transaction, and each phone hears "sent" only after that. A thousand answers in two seconds are then about a hundred transactions, not a thousand.

**Pages get whole objects, never differences.** Each change of a session has a number that only grows. A page says which number it has and gets every object that changed later, in full, and puts it in place of the old one. Nothing is added up on a phone, so a lost or repeated message cannot make a wrong number. Turned down: sending "one more vote" (goes wrong the first time something is lost).

**Long lists are fetched, not pushed.** Questions and ideas can be thousands of texts. The stream only says that a list has changed; a page asks for the part it shows, at most every few seconds.

**The page numbers what a person does.** The highest number stays, so an answer that was changed offline and arrives in the wrong order still ends as the person left it. The random ID of an event shows that it was here before. A page keeps every event until the server has said what became of it.

**The time of a tap is the page's word, within limits.** In a quiz a slow network should not cost points, and nobody should gain by sending a made-up time. So the server takes the page's own measure but allows it to be at most 1.5 seconds less than what the server measured.

**Answers after the end count for 30 seconds,** if the person gave them while they saw the poll live. Phones that lost the connection for a moment are the normal case in the field. A quiz takes 2 seconds, and the right answer is not shown before that.

**Without a name nothing leads back to a person.** The ID of a participant is random and belongs to one session. No address, browser or time is kept with an answer, results of nameless sessions are shown from five answers on, and an export numbers the participants anew each time. After 90 days, or as many as the host chooses, only totals are left, without the words that a single person wrote. Turned down: a cookie across sessions (would join what one person said on two occasions).

**No door without encryption.** Joining over plain HTTP on an office network would be simpler to set up, but names, answers and passcodes could then be read by anybody on that network. An office without internet uses a certificate for a domain name that its own router answers for; `server/README.md` says how.

**Not in version 1:** add-ins for presentation programs, artificial intelligence, and one session on local Wi-Fi and the internet at the same time through two servers. No list of bad words comes with the server: words that hosts want to look at first are theirs to choose.
