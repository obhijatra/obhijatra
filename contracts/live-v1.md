<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# Live sessions, version 1

Polls, quizzes, word clouds, ideas and audience questions while people are together, in a room or online. This page fixes what the server, the page of a participant, the screen in the room and an app exchange. [Decision 0011](../docs/decisions/0011-live-sessions.md) says why it works this way, [decision 0013](../docs/decisions/0013-live-details.md) what was chosen while it was built.

Everything a participant or a screen sends or sees goes over `/live/v1`. Hosts use `/api/v1` with their normal sign-in; section 7 names the routes, and their types are those of the Go code. JSON in requests is read strictly: an unknown field is an error. In answers a receiver ignores fields it does not know. IDs are UUIDs in lower case. Times are milliseconds since 1970 by the server's clock, 0 for none. Errors are problem documents (RFC 9457) with a `code`.

## 1. Words

| Word | Meaning |
|---|---|
| Session | One event with a name, a code and a row of interactions. It belongs to a project |
| Interaction | One poll, quiz, survey, word cloud, idea board, or the questions of the audience |
| Part | One question of a quiz or a survey |
| Participant | Someone who joined. Known only by a random ID, and by a name if they gave one |
| Item | One entry that others can see: an answer in free text, an idea or a question |
| Screen | The page for the wall or the projector. It shows and controls nothing |

## 2. Session

| Field | Values |
|---|---|
| `state` | `draft` (only hosts), `open`, `ended` (what was shown can still be read, nothing new is taken) |
| `opens_at`, `closes_at` | Optional, at most ten years ahead. An open session is `soon` before the first and `ended` from the second on; a draft stays one until a host opens it. `closes_at` cannot be set to a time that has passed, since `keep_days` count from there |
| `code` | 6 digits made by the server, or 3 to 32 characters `a-z 0-9 -` chosen by the host. No two sessions that have not ended have the same. Capitals and spaces do not matter when joining |
| `passcode` | Optional, 6 to 64 characters |
| `names` | `off`: nobody can give a name. `optional`: without a name, unless the person gives one. `asked`: the page asks first, the person can skip it. `needed`: nobody joins without a name. A host who changes it to `off` deletes all names that are there. The settings of the server say what a new session starts with (`live_names`) and whether hosts can choose otherwise (`live_names_fixed`); if not, another value is refused with `live_names_fixed`, except the one that a session has already |
| `min_shown` | Participants and the screen see results only when this many people have answered: 1 to 50. 1; with `names` `off` it is 5 unless the host chooses otherwise. It does not hold back `questions`: those are there to be read |
| `language` | Language of the page before the participant chooses: `en`, `bn` |
| `theme` | Colours of the screen: `light`, `dark`, `light-hc`, `dark-hc` (schemes of `design-tokens/`) |
| `place` | Where it takes place, up to 120 characters |
| `links` | Up to 10 links for the menu of the participants, each with a `text` and a `url`, `https` only |
| `blocked` | Up to 500 words that hosts want to look at before others see them; section 4 |
| `keep_days` | So many days after the end single answers, entries and names are deleted, and only totals stay, without words that only one person wrote. Backups that were made before still hold them, and the page tells the participants. 1 to 3650; 90 |
| `ended_at`, `cleared_at` | When it ended, and when single answers were deleted |
| `spelled` | About the server, not the session: an address on a wall needs `https://` in front, because nothing sends a browser there without it. An address with a port needs it too |

**What the server never keeps about participants:** network addresses, names of browsers or devices, or anything that joins two sessions of the same person. Limits for an address are kept in memory only. The server does keep, until `keep_days` have passed: the random ID, the name if one was given, and what was answered under that ID. With an item, so with every text that others can see, a reply too, it keeps the time at which it was written, since hosts read them in that order; with any other answer it keeps none. The page says so before anybody answers.

- With `names` `off`, or for a participant without a name, an export has a new random number for each participant, which appears nowhere else, and no time of an answer.
- Whoever had a name and has none any more, because they or a host took it away or `names` is `off` now: their texts, and their points and answers in quizzes, beside which hosts have read that name, stand in an export without a number, so that nothing joins them to the other answers of that person.
- With a name, hosts can see which answers are whose, and the page says that too.

The link and the QR code are `https://<server>/live/#<code>`. The code stands after `#` so that it does not reach logs; it is no secret.

## 3. Interactions

Common fields: `id`, `kind`, `title` (1 to 300 characters), `picture` (an ID; section 7), `state`, `results`, `position`, `content` (its own fields), `step`, `totals`.

| `state` | Meaning |
|---|---|
| `draft` | Only hosts see it |
| `live` | Takes answers |
| `locked` | Shown, takes no more answers |
| `closed` | Not shown to participants any more |

Several interactions can be live at once. `focus` of the session names the one on the screen; empty, the screen shows how to join. `results` is `hidden` or `shown`, for participants and the screen; hosts always see them. A participant's page shows results only after the participant has answered, or when no more answers are taken.

| `kind` | `content` |
|---|---|
| `choice` | `options` (2 to 100: `id`, `text` up to 200 characters, `picture`, `correct`), `min` and `max` choices, `other` (own words as well), `shuffle` (another order for each participant), `order` (`given`, `votes`), `figures` (`percent`, `count`) |
| `words` | Word cloud. `length` 1 to 50 characters for an entry (25), `entries` 1 to 10 for a participant (3), `similar` (nearly equal words count as one, see below) |
| `text` | `length` up to 2,000 (300), `entries` 1 to 20 (1), `moderated`, `reactions`, `show_names`, `sort` (`new`) |
| `rating` | `steps` 2 to 10, `look` (`stars`, `faces` with at most 5 steps, `numbers`), `low` and `high` (what the two ends mean, up to 60 characters) |
| `ranking` | `options` as in `choice`, without `correct`; `rank` (how many are to be ranked, all by default), `shuffle` |
| `quiz` | `parts` (1 to 100, each with `id`, `title`, `picture`, `options` with at least one `correct`, and `seconds` 5 to 300, 20 by default), `speed`, `board` (`end`, `each`, `off`) |
| `survey` | `intro` (up to 1,000 characters), `parts` (1 to 50, each with `id`, `kind` `choice`, `words`, `text`, `rating` or `ranking`, `title`, `picture`, `needed`, and the fields of that kind; a `text` there has only `length`) |
| `ideas` | `length` up to 1,000 (300), `entries` 1 to 50 (10), `moderated`, `reactions`, `show_names`, `sort`, `groups` (up to 20: `id`, `name` up to 60; hosts move ideas into them) |
| `questions` | Questions of the audience, at most one in a session. `length` up to 1,000 (300), `moderated`, `down` (votes against), `replies` (`off`, `hosts`, `all`), `labels` (up to 20: `id`, `name` up to 40), `own_labels` (participants choose one), `asking` and `voting` (each can be closed by itself), `sort` (`liked`) |

A `choice` whose correct options are known to hosts has `step.revealed` once a host shows them. That also locks it: nobody answers with the solution before their eyes.

`sort` is the order in which the screen shows entries: `new`, `old`, `liked`, or `star`, with which it shows only those that a host has marked with a star, the newest first. A phone begins with `liked` for `questions` and where `sort` says so, otherwise with `new`, and lets the person choose. Every kind but `quiz` and `questions` can have `picture_first`: when it starts, the screen shows its picture alone (`step.large`) until a host goes on; phones show all of it at once. They can also have `stays`: it then stays open when the next one starts, for example a survey that people fill in whenever they like; `questions` always stay.

In `content` a field that is off, empty or 0 is left out.

Once an interaction has started, `results`, `asking`, `voting` and `sort` change only by a step of `control` (section 7), and saving its wording leaves them as they are. They are not part of its `revision` either: a host who writes is not in the way of one who leads.

An interaction that has answers can still get other wording. Its options and parts can then not be removed, change kind or change what is `correct`, and no new option can be `correct`, until a host clears the answers.

### Course of a quiz

`step` is `{"n":3,"of":10,"phase":"ask","started_at":…,"ends_at":…}`. `n` is the question, from 1, and `of` how many there are.

`wait` → (`ask` → `stop` → `answer` → `board`) for every question → `final`

`ask` ends by itself at `ends_at`. A host can end it before, leave out `board`, and go to any question. A question that was asked can be asked again only after the answers were cleared. Participants and screens get only the question that is on, when it is asked, never before, and `correct` from `answer` on. Its `max` says how many options may be chosen: 1, or all if more than one is right.

**Points.** A question counts as right only if exactly the right options were chosen. With `speed` a right answer gives `1000 − 500 × used ÷ allowed`, rounded half up; without it 1000. A wrong answer gives 0. `used` is the time the participant's page measured from showing the question to the tap, but at least the server's own measure minus 1,500 ms, at most the server's own measure, never below 0 and never above the time allowed. So a slow network costs little, and nobody gains by sending a made-up time.

The first answer to a question counts; it cannot be changed. An answer that arrives more than 2 seconds after the end is `late`, whether the time ran out or a host stopped the question, locked or closed the quiz, or ended the session. So `answer`, `ask` and `final` take effect 2 seconds after the end at the earliest. When the session ends while a question is on, the quiz goes to `final`, and that question counts. A quiz that a host closes meanwhile ends in the same way, and stays so when it is put on the screen again. Equal points: the smaller sum of `used` for right answers is first; if that is equal too, both share the place. Who has answered nothing has no place.

### Totals

| Kind | `totals` |
|---|---|
| `choice` | `{"people":41,"votes":{"<option>":12},"other":3}` |
| `words` | `{"people":41,"words":[{"text":"water","n":12},{"text":"road","n":7}]}`: how many people wrote each, the 100 most frequent. The export has them all |
| `rating` | `{"people":41,"votes":{"1":0,"2":3},"mean":4.2}` |
| `ranking` | `{"people":41,"points":{"<option>":3.4}}`: with N options the first place gives N points, the next N − 1, one that was not ranked 0; the mean over all who answered |
| `text`, `ideas`, `questions` | `{"people":12,"items":17,"changed":<rev>}`; the entries come from the lists of section 5 |
| `quiz` | `{"people":41,"votes":{…}}` of the question `step.n`, and in `board` and `final` also `"board":[{"place":1,"name":"…","points":3150}]`, the first 5 places |
| `survey` | `{"people":41,"parts":{"<part>":{…}}}`, each as its kind; a `text` part has `people` and `changed` |

Numbers with a fraction are rounded to two places. While `results` is `hidden`, participants get no `totals` and a screen only `people`. When fewer than `min_shown` have answered, both get only `people` and `"few":true`, which says that this is why. Hosts get everything, also `changed` where people may answer a `choice` in their own words, `left_out` (words; `"blocked":true` for those that the settings of the session leave out), `waiting` and `dismissed` (items), and for a quiz `parts` with every question that was asked. For a `quiz` only the phase and `min_shown` count, and `board` is not held back by `min_shown`.

**Words** are joined without regard to capitals, spaces at the ends or in a row, punctuation at the ends, and signs that nobody sees, such as those that only say how letters are to be joined or that a sign is to be drawn in colour; letters are compared in Unicode NFC. Accents and the vowel signs of Bangla are part of the word: with another one it is another word. The spelling that most people used is shown; of two with as many, the one that comes first in the order of their code points. One participant counts once for a word. An emoji is a word like any other.

With `similar`, accents on Latin letters do not matter either, nor do small words in front (in English a, an, the, and, or, to; in Bangla ও, এবং, আর, বা), and an entry of nothing but these small words is left out until a host puts it back. What a host takes out while `similar` is on is out with everything that is nearly equal to it, also what somebody writes later, and also after `similar` is switched off, until a host puts it back. What was taken out before takes along what counts as one with it, but only while `similar` is on. An entry with a blocked word joins no other, so that it neither shows with them nor takes them along.

## 4. Texts that hosts look at first

Every item has a `state`:

| `state` | Who sees it |
|---|---|
| `waiting` | Hosts, and the person who wrote it |
| `shown` | Everybody |
| `answered` | Everybody, below the others (questions only) |
| `dismissed` | Hosts, and the person who wrote it, who is told that it was not put up |

An item that was removed is gone for everybody, and so are the replies to it.

An item starts as `waiting` when its interaction is `moderated`, and so does a reply to a question; otherwise as `shown`. An item that contains one of the `blocked` words of the session starts as `waiting` in any case. The texts of a survey are no items: without its results nobody but hosts sees them, and with them everybody sees all that have no blocked word. In a word cloud an entry with a blocked word is left out for participants and the screen, and so is every word that a host has taken out; hosts see what was left out. A blocked word counts wherever it stands as a word of its own, by the rules for words above, and has at least one letter or digit. A name that contains one is refused.

**Hosts put up only what they have read.** For hosts each item and reply has a `version`, which is another one as soon as its text or the name beside it is. Whoever shows an item that others do not see yet sends the version they have read; if it has changed since, it stays where it is, and the answer says so (section 7).

**The name beside an item** is there only if its author wanted it (`named`), and hosts too see none otherwise. When a participant changes their name, it changes beside their items as well, except where hosts look at texts first: there an item that is up keeps the name with which it was put up. A name that a host has taken away does not come back beside older items when the participant gives a new one.

## 5. Joining and following

`GET /live/v1/find/{code}` → `{"session":"…","name":"…","place":"…","state":"open","opens_at":0,"closes_at":0,"passcode":false,"names":"optional","language":"bn","keep_days":90,"time":1798262400000}`, or `404` `not_found`. For a draft it answers `404`. Of an ended session it says so, unless another one has the code now. `time` is the clock of the server: with it a page that is early knows how long it still has to wait, whatever the clock of the phone says, and asks again at that moment and every half a minute until then.

`POST /live/v1/s/{session}/join` `{"key":"<UUIDv4 made by the page>","name":"…","passcode":"…"}` → `{"token":"<43 characters>"}`. The same `key` gives the same participant and the same token, so a lost answer does no harm. The page makes the key once for each session and keeps it, as a secret. Errors: `passcode_wrong`, `name_needed`, `name_refused`, `session_soon`, `session_ended`, `session_full`, `too_fast`, and `passcode_tries` when too many wrong passcodes came from this address: the page then waits until the person tries again.

The token is sent as `Authorization: Live <token>`. It opens nothing but this session as this participant. The server keeps only a MAC of it. `401` `join_again` means that it knows the token no longer.

`GET /live/v1/s/{session}/state` gives everything this participant, or screen, may see:

```json
{"rev":812,"time":1798262400000,"all":true,
 "session":{"id":"…","name":"…","place":"…","state":"open","code":"482913","passcode":false,"names":"optional","min_shown":1,"language":"bn","theme":"light","focus":"…","links":[],"opens_at":0,"closes_at":0,"ended_at":0,"keep_days":90,"cleared_at":0,"spelled":false},
 "interactions":[{"id":"…","kind":"choice","title":"…","state":"live","results":"shown","position":1,"content":{…},"totals":{…}}],
 "notice":{"text":"…","until":0},
 "counts":{"joined":41,"here":38,"writing":{"<interaction>":3}},
 "me":{…}}
```

`counts` is for screens and hosts, `me` for participants only. `writing` says how many people are writing an entry at the moment, for the interactions where somebody is. `me` holds what this participant did:

```json
{"name":"…",
 "answers":{"<interaction>":{"seq":3,"value":{…}},"<quiz>/<part>":{"seq":9,"value":{…}}},
 "votes":{"<item>":{"vote":1,"reaction":"heart"}},
 "items":[{"id":"…","interaction":"…","text":"…","state":"waiting","label":"…","name":"…","at":…,"editable_until":…,"replies":[…]}],
 "replies":[{"id":"…","interaction":"…","to":"<item>","text":"…","name":"…","state":"waiting","at":…}],
 "quiz":{"<interaction>":{"points":3150,"place":4,"of":41,"right":3,"n":4,"last":{"right":true,"points":870}}}}
```

`name` of an item is the one that stands beside it, if any. `replies` are those that this participant has written, to whatever question. `points`, `place` and `last` are those of the last question whose answer was shown. What this page has sent itself is not sent back to it: `me` comes with `all`, when a host has changed something about this participant or cleared answers, and with new standings in a quiz. A participant with two pages open sees on the second what the first has sent after loading it again.

**The stream.** `GET /live/v1/s/{session}/updates?after=<rev>&page=<UUIDv4>` is a stream of server-sent events, read with `fetch` so that the token stays in a header. The server counts the changes of a session in `rev`, a number that only grows while it runs; a page sends back the last one it has got and does not calculate with it. After a new start the server gives everything, with `all`, and `rev` may then be smaller. Each event has `id: <rev>` and as data the same object as above with only what changed since the last: `session`, `notice` and `counts` whole, in `interactions` each changed one whole, in `me` each changed field whole, and in `gone` the IDs of interactions that are not to be shown any more. The page puts an object in place of the one it has; it never adds up. The first event comes at once, also when nothing has changed. With `"all":true` it holds everything, and what is not in it is gone. A comment line comes every 25 seconds. `page` is a number that a page makes up each time it is loaded: when it connects again, the server ends the stream that this page had before and its connection, which may be dead without the server knowing.

What a host changes is sent at once. Totals and counts change at most once a second.

**Without a stream.** Where a network does not pass it on (nothing within 5 seconds after connecting), the page asks `GET …/changes?after=<rev>` every 3 seconds, with 20 % random spread, and gets the same object, or `204`.

**Lists.** `GET …/items/{interaction}?sort=new|liked|old&group=…&cursor=…` lists 50 items at a time (`group` is a group of ideas or a topic of questions; hosts can also ask for `state=waiting` or `dismissed` and for `star=1`; a screen for `sort=star` while that is the `sort` of the interaction), those with `state` `shown`, then the `answered` ones:

```json
{"changed":812,"items":[{"id":"…","text":"…","name":"…","at":…,"up":4,"down":0,"reactions":{"heart":2},"label":"…","group":"…","state":"shown","replies":[{"id":"…","from":"host","name":"","text":"…","at":…}]}],"next":"…"}
```

`at` is the time from which others could see it. `after=<changed>` asks only for news: `204` when there is none. A page asks when `totals.changed` is another one than that of its list: a screen at most every second, a phone at most every 5 seconds, and only while the list is on view. For a `text` part of a survey, `part=<id>` lists the answers without IDs and names. Their order is another one for each part and says nothing. While results are hidden or too few, the list is empty. For the own words in a `choice` only hosts get a list.

A question that a host points at is in the interaction itself, as `step.item`, an item like those in the lists.

**Who is writing.** While somebody writes an entry, the page of a participant sends `POST …/writing` `{"interaction":"…"}` every 4 seconds, and `204` comes back. The server counts the person for 6 seconds, or until the entry arrives, and stores nothing about it. If a request is lost, the page does not repeat it.

`GET /live/v1/pictures/{picture}` gives a picture without a token: its ID is random, and only who can see the interaction knows it.

**Results for people who were not there.** A host makes a link that ends after 1 to 90 days, or as soon as a host ends it. What stands after `/live/results/#` is `<session>.<token>`, as for a screen, and the server keeps only a MAC of the token. `GET /live/v1/s/{session}/results` with `Authorization: Live <token>` answers `{"name":"…","place":"…","language":"bn","min_shown":5,"opens_at":0,"ended_at":0,"joined":41,"ends_at":0,"polls":[…]}`, or `404` when the link has ended or never was one. Such a token opens nothing else. `polls` has the interactions that the host has chosen, or all, but only those that somebody has answered and that nobody can answer any more. Each is as in section 3 with its `totals`, also when `results` is `hidden`, since the host has decided it; `min_shown` counts here too. A quiz has the questions whose answer was shown, and no table of the best. `text`, `ideas` and `questions` have `items`, at most 200, the best liked first, and `more` when there are others: what everybody in the session could read, with the replies to all, without names and times. Texts and words in a survey and own words beside options are not among them; there is only how many wrote one. After single answers were deleted the totals stay.

**Trying out a network.** Before an event, the page at `/live/check/` finds out whether the network of a hall is good enough. `GET /live/v1/check` answers `204` at once; the page measures how long that takes, there and back. `GET /live/v1/check/updates` is a stream like the one above with five empty events, 0.4 seconds apart, and then ends; when they arrive together, something in the network collects them. Neither needs a session, and neither saves anything.

## 6. Sending

`POST /live/v1/s/{session}/events`, at most 50 events and 64 KB:

```json
{"events":[{"id":"<UUIDv4>","seq":2,"type":"answer","target":"<interaction>","part":"<part>","value":{"options":["…"]},"used":4180}]}
```

→ `{"results":[{"id":"…","result":"taken"}],"rev":813}`, one result for each event, in the same order. After an event about an item, `state` says whether it is `shown` or `waiting`.

`seq` counts the events of this participant from 1. The page counts, and never uses a number twice. It sends one request at a time, the events in their order.

| `type` | `target`, `value` |
|---|---|
| `answer` | Interaction. `{"options":["…"],"other":"…"}`, `{"words":["…"]}`, `{"step":4}`, `{"order":["…"]}`; for a survey `{"parts":{"<part>":{…}}}`, there also `{"text":"…"}`. For a quiz `part` names the question, and `used` is in milliseconds |
| `clear` | Interaction. Takes the answer back. Not for a quiz |
| `item` | Interaction of the kind `text`, `ideas` or `questions`. `{"item":"<UUIDv4>","text":"…","label":"…","named":true}` |
| `edit` | Item or reply of one's own. `{"text":"…"}`. Until 5 minutes after others could first see it. It goes through section 4 again |
| `withdraw` | Item or reply of one's own. `{}`. Removes it for good |
| `vote` | Item of somebody else. `{"vote":1}`, `-1` or `0`; for questions |
| `react` | Item of somebody else. `{"reaction":"heart"}` or `{"reaction":""}`; one of `thumb`, `heart`, `laugh`, `wow`, `clap`; for texts and ideas |
| `reply` | Question. `{"item":"<UUIDv4>","text":"…","named":true}` |
| `name` | None. `{"name":"…"}`, up to 60 characters; section 4 says what becomes of earlier entries. Not after the end |

An answer, a vote, a reaction, an edit and a name replace the earlier one if their `seq` is higher (with equal `seq`, the higher `id`).

| `result` | The page then |
|---|---|
| `taken` | Shows it as sent |
| `same` | As `taken`: this event was here before |
| `old` | As `taken`: a newer one of this participant is here |
| `late` | Shows that it arrived too late and does not count |
| `refused` with `code` | Shows why: `not_open`, `too_long`, `too_many`, `value_invalid`, `answered` (a quiz question has its answer), `name_refused`, `gone`, `too_fast` (a question so soon after the last; the page can send it again after 10 seconds, as a new event) |

An event has a result only after it is stored for good. The page keeps every event until it has a result, also over a reload or a dropped connection, and sends it again with the same `id` and `seq`. Events of one participant take effect in the order in which they were sent, and that order may be another one after a break; `seq` decides.

**Late answers.** What was sent to an interaction that is `locked` or `closed` counts if it arrives within 30 seconds after it stopped being live; later it is `late`. A page only sends what the person did while they saw the interaction live. Once the correct options of a `choice` were shown, everything is `late`. For a quiz see section 3. Once the session has ended everything is `late`, 30 seconds after the end at the latest.

A page tells people honestly where an answer is: "sending", "sent", or "waiting for a connection".

## 7. Host

Three rights in the project say what somebody may do. `live.host` makes sessions, changes and deletes them. `live.lead`, which a host has too, is for those who help in the room: `control`, `items`, their `reply`, `words` and `screen`. `live.results` reads. Everything that is changed goes into the audit log, without answers.

| Route below `/api/v1` | For |
|---|---|
| `GET`, `POST projects/{project}/live` | List and make sessions |
| `GET`, `PUT`, `DELETE live/{session}` | One session. Deleting needs the password again |
| `POST live/{session}/copy` | A new draft with the same interactions and no answers |
| `POST live/{session}/pictures` | Stores a picture: PNG, JPEG, WebP or GIF up to 5 MB |
| `POST live/{session}/interactions`, `PUT`, `DELETE live/{session}/interactions/{interaction}` | Interactions |
| `PUT live/{session}/order` | Their order |
| `POST live/{session}/interactions/{interaction}/clear` | Deletes the answers, for example those of a rehearsal |
| `POST live/{session}/control` | `{"do":"start","interaction":"…"}`; see below |
| `POST live/{session}/items` | Up to 200 items at once: `{"ids":["…"],"seen":["<version>"],"do":"show"}` → `{"changed":["…"]}`. `seen` has the versions of the items, in the same order; it is needed for `show` and `answered` of what others do not see yet. `changed` names those that were left out, because they are not as the host has read them, or, among several, because somebody has taken theirs back meanwhile |
| `POST live/{session}/items/{item}/reply` | `{"text":"…","private":false}`. Only the author sees a private reply |
| `POST live/{session}/words` | Takes a word out of a word cloud, or puts it back |
| `POST live/{session}/screen` | Makes a link for the screen |
| `GET`, `POST live/{session}/shares`, `DELETE live/{session}/shares/{share}` | Links to results (section 5): `{"polls":["…"],"days":7}` → `{"share":{…},"secret":"<session>.<token>"}`; no `polls` means all of them, now and later. `secret` is not shown again. At most 20 at a time |
| `GET live/{session}/state`, `/updates`, `/changes`, `/interactions/{interaction}/items` | As in section 5, with drafts, hidden results and everything that waits |
| `GET live/{session}/figures` | The session in numbers: `joined`, `active` (who has given anything), `answers`, `entries`, `questions`, `replies`, `votes`, `reactions`. They stay when single answers are deleted |
| `GET live/figures` | The same for every session as a file, with `?format=csv` or `xlsx`: of all projects in which the person may see results, or of the one in `project`. Numbers only |
| `GET live/{session}/export/{what}` | `polls`, `answers`, `entries`, `quiz`, `people`, each with `?format=csv` or `xlsx`; `all` is one workbook. What somebody with a name wrote without it is in `entries` without a participant, and not in the count of `people` |

| `do` of `control` | Effect |
|---|---|
| `open`, `end` | The session. `end` locks what is live. `open` also opens a session that is `soon` now, and one that has ended again, until its answers are deleted; it gets a new code if another session has its own by now |
| `notice` | Shows `text` to everybody for `minutes`; an empty text takes it away |
| `start` | The interaction is `live` and on the screen. With `alone` the others that are live or locked are closed, except `questions` and those that have `stays`. A quiz begins with `wait` |
| `lock`, `unlock`, `close` | Its `state` |
| `show`, `hide` | Its `results` |
| `take_questions`, `stop_questions`, `take_votes`, `stop_votes` | `asking` and `voting` of the `questions` |
| `sort` with `to` | `sort` of `text`, `ideas` or `questions` |
| `reveal`, `conceal` | The correct options of a `choice` |
| `focus` | Puts it on the screen; one that is closed is shown again, locked. Without `interaction` the screen shows how to join |
| `ask` with `n`, `stop`, `answer`, `board`, `final` | The course of a quiz. `answer` waits until 2 seconds after the end of the question. `final` is not possible while a question is on |
| `part` with `part` | Which part of a survey the screen shows |
| `enlarge`, `reduce` | Shows the picture alone on the screen, or beside the rest again (`step.large`). Results, right options and other questions end it as well |

`do` of `items` is `show`, `dismiss`, `answered`, `highlight`, `lower` (ends it), `star`, `unstar`, `label` and `group` (with `to`), `edit` (with `text`, one item), `delete`, `unname` (takes the name of the author away, everywhere in the session; only for an item with a name beside it). `highlight`, `edit` and `unname` take one item.

The **screen** is `/live/screen/#<session>.<token>`. Its token is valid until a day after the session has ended, and cannot be taken back before. It shows what the audience may see, the code and the QR code. In a browser in which a host is signed in, the page also takes keys: space goes on, arrows go to the next and the one before, `L` locks and unlocks, `R` shows and hides results, `J` shows how to join, `P` shows the picture alone or beside the rest, `F` fills the screen, `+` and `−` change the size. It never does so inside another website.

## 8. Without internet

A server in a field office runs sessions over local Wi-Fi without internet, and nothing on the pages comes from anywhere else. The connection is encrypted, as everywhere in Obhijatra: there is no way of its own to join over plain HTTP. With the certificate that a server makes itself (`--office`), each phone has to install it once, and until then its browser warns; the page of the hosts says where. So that phones of visitors trust the server without installing anything, it needs a certificate for a domain name, and a router that answers with the server's local address for that name. `server/README.md` explains both.

## 9. Limits

| Thing | Limit |
|---|---|
| Interactions in a session | 200 |
| Items in an interaction | 5,000, and 20,000 with those that were removed. One participant can remove 100 |
| Replies of one participant in an interaction | 100 |
| Pictures in a session | 500 |
| Finding and joining from one address | 1,000 at once, then 10 a second; finding a session that exists counts for a tenth. Wrong passcodes a tenth of the participants there may be, at least 20 (200 by default), then one a second |
| Requests of one participant | 60 at once, then 10 a second |
| Events of one participant | 100 at once, then 5 a second; questions one every 10 seconds after the first 3, at most 100 |
| Participants in a session | Set by the operator, 2,000 by default. At the limit those who joined more than a minute ago, are not there and have given nothing lose their place to whoever comes; if there are none, the page says so and tries again |

## 10. Shared tests

`vectors/live.json` holds the points of quiz answers (also late ones, equal points and made-up times), totals of choices, ratings, rankings and word clouds, joined words in English and Bangla, blocked words, and the events of one participant about one choice with their results, in every order in which three can arrive.
