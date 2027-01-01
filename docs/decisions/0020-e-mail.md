<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# 0020 The server can send e-mail, and never needs to

1 January 2027. Accepted.

**Decision.** A server sends e-mail only if somebody has named a mail server in its settings, and everything works without. An office without internet loses nothing: links are copied and handed over as before. With e-mail the server sends three things and no others: a link to choose a password, word that a password was changed, and a trial message. They are plain text, short, and in the language that the receiver has chosen.

**The mail server.** Only somebody who has every right on the server, without an end date and without a limit, names it or switches it off, after typing their password again. That is an owner, or somebody whom an owner has made the same. The links go through this mail server, so whoever chooses it can read those of everybody, owners included, and [nobody may take for themselves what they were not given](0008-roles.md). The address of the server, with which each link begins, follows the same rule, also where there is no e-mail: a link that is copied, or a code for a phone, would otherwise lead to a computer that somebody else has chosen. Whoever has only the right to change settings sees the mail server without its password, and can send the trial message.

There are two kinds of encryption: TLS from the first byte, or STARTTLS, which begins after a few words and without which nothing is sent ([RFC 8314](https://www.rfc-editor.org/rfc/rfc8314), section 3.3, asks programs to know both). The certificate is checked, TLS 1.2 is the oldest version, and there is no switch to look away. What is wrong with it is said in words that name the cure: another name, a date that has passed, or an authority that this computer does not know. Without encryption the server talks only to a mail program on its own computer, and never tells that one a name or a password.

The password of the mail server is encrypted with the server's keys and never comes out again; the page learns only that there is one. It is kept for one name of a mail server. Whoever enters another name has to type the password again, or somebody at a page that was left open could have it sent to a computer of their own. The audit log says which settings were changed, and no value.

What the mail server says when it refuses a message stands on the page, in its own words, for they often name the cure. At the sign-in some repeat the name or the password. Where the answer holds any of the two, as it is or in the writing of the protocol, only its number is shown.

**Links stay out of the database.** It holds only a hash of each link, so that a thief of the database can open none. That decides how messages are sent:

- *Somebody waits.* A link that was made on the page of a person goes out at once, and the answer says after at most 20 seconds whether the mail server took it, and if not, why. The link stays on the page to be copied. The audit log gets its entry before the message goes, because a message cannot be taken back; if the mail server says no, a second entry says so.
- *Nobody waits.* Links for forgotten passwords and word of a changed one go through two queues in the memory, one for each kind: at most 100 messages in each, four at a time, each with three tries within ten minutes. What waits there is lost when the server stops, and whoever wanted a link asks again. There are two queues so that strangers, who can fill the first, never hold up the word that a password was changed. A request gets one of the 100 places only once it is clear that there is a message. Until then it has one of 1,000 others, so a flood of made-up addresses takes no place from anybody who waits for a message.

Before every try the server looks whether the link still works, and drops the message if not. Otherwise the person could find a dead link on top of a good one. For the same reason each message bears the time of its first try.

In a message no mail program finds a link in the name of a person or of the organisation: the server takes such names apart (`thief. example. com`). Somebody who may change only the name could otherwise put a link of their own above the real one.

A message that the mail server took just before the line broke can arrive twice. The link in it is the same and works once.

**A forgotten password.** Anybody can ask, so anybody will, also for others. Therefore:

- The answer is always the same, and comes before the server looks who has the address. It does that a moment later, at a time that cannot be guessed. Measured with 400 known and 400 unknown addresses on SQLite, half of the answers came within 0.61 and 0.60 thousandths of a second, and what was asked directly afterwards took 29.9 and 30.0. Without the moment in between it was 0.64 and 0.58, and 32.8 and 30.6.
- Nothing changes until the link is used: the old password works, and nobody is signed out.
- An account gets three messages an hour, whoever asks, and a network ten in a row and then one each half minute. A link works once and for one hour, and a newer one ends it as soon as the mail server has taken the message with it. So nobody can fill a mailbox, and nobody can keep a person from a new password by asking in their name: once the three are used up, the newest that went goes on working for as long as no other is made.
- A message that never went counts for five minutes only, and the link that came before it stays. Otherwise a mail server that is down for a quarter of an hour would shut the person out for the rest of the hour. If the line broke after the message was handed over, it may have arrived, so it counts in full, and both links work.
- Links that somebody who looks after people has made are not ended by this. The other way round they are: with such a link every earlier one ends, of whatever kind, and the page says so.
- No message goes to an account that is switched off, that never had a password, or whose password was ended. Whether those people may come in is for others to decide.
- The second step stays on. The link proves that somebody can read the mailbox, and no more.
- A link leads to the address that the server knows for itself (`--url`, `--domain` or the settings), never to the one that a request names: a stranger could write their own there and wait until the link is opened. As long as the server does not know its address, it sends no links.

Whoever looks after people can choose, with a link, to end the old password at once. That is for a password that somebody else knows: every browser is signed out, earlier links and codes stop working, and the keys that the person made for programs end, because the password was enough to make one. The message says that the old password has ended and that this link is the way in, and the page of the person says it, too, until they have chosen a new one. Then they get word of it like everybody. Such a link works for 7 days, like an invitation, not for 24 hours like one beside a password that still works: whoever reads the message on the third day would otherwise stand outside. Somebody who reads the mailbox for them would use it within the hour either way. Devices stay connected, because records may still wait on them; they are cut off on the page for devices. Nobody can do this to themselves, and the last owner keeps theirs. And when somebody's address is changed, the links for it end, for the earlier one may belong to a stranger.

**On the website.** Nothing about e-mail is shown where there is none: no button to send a link, and no page to ask for one, only whom to ask. With e-mail, *Send it by e-mail* stands below the link, which stays there to be copied. Somebody who makes a link for a person who has a password already is asked first whether the old one ends; that box is empty at first. The page for a forgotten password takes over the address that was typed for signing in, and does not put it into its own address, for those stand in logs. Afterwards it says the same to everybody: that a message is on its way *if* there is such an account. The page with the settings learns whether a password is saved, never which.

**Why.** To copy a link by hand is slow when forty people join a project, and a person who has forgotten the password on a Friday evening waits until somebody is in the office. The rules for forgotten passwords are those of the [OWASP cheat sheet](https://cheatsheetseries.owasp.org/cheatsheets/Forgot_Password_Cheat_Sheet.html): the same answer in the same time, a limit for each account, no use of the `Host` header, no change before the link is used, and word to the owner afterwards. NIST, the American institute for standards, allows 24 hours for a code that is sent to an e-mail address, and wants the person to be told when an account was recovered ([SP 800-63B-4, events](https://pages.nist.gov/800-63-4/sp800-63b/events/)). All three pages were read on 1 January 2027.

**What this does not do.** Whoever can read somebody's mailbox can choose their password, unless there is a second step. The company that carries the mail sees the links. The server does not learn of a message that comes back later, only of a mail server that says no at once. The counts of messages begin anew when the server starts. And whoever names the mail server can let the server knock at any computer that it reaches, and learns what answers there; only somebody who has every right already can do that.

**Turned down.**

- *Messages in a table until they are sent.* They would survive a restart, but each holds a link that opens an account, in the database and in every backup.
- *A limit for each day.* A stranger could use it up in the morning, and the person would get no link until the next day.
- *A question with letters in a picture* before the form: hard for people who read badly, and made by companies that want to know who comes.
- *Signing in with a link alone, without a password.* Everything would then hang on the mailbox, and an office without internet would need a second way.
- *A switch to accept any certificate.* It would be used wherever a name was typed wrongly, and then anybody on the way gets the password of the mail server.
- *Signing in at the mail server through a web page of the e-mail provider (OAuth).* Each provider wants the program to be registered with it. A password made for programs is enough for most; it can be added for those that take nothing else.
- *A library for e-mail.* Go's own package speaks the protocol, and three kinds of short messages do not need more.
- *Pages with colours and pictures instead of plain text.* More to go wrong, and harder to tell from the mail of a cheat.
- *News about records, messages or backups by e-mail.* Not decided here. Answers must never be in an e-mail.
