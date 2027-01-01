<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# strings/

All wording that people see, in English and Bangla, for the website and the Android app. No code holds wording of its own.

## Files

Each area of the product has two files with the same keys: `<area>.en.json` and `<area>.bn.json`.

| Area               | What it holds                                                                                                                          |
| ------------------ | -------------------------------------------------------------------------------------------------------------------------------------- |
| `common`           | Words every part shares: buttons, field messages, tables, dates, record states                                                         |
| `errors`           | One text for every error code the server can answer with, and for some that only the Android app has: what happened and what to do     |
| `changes`          | What changed between two versions of a form, one text for each code in `server/internal/xform/compare.go`                              |
| `converter`        | What is wrong with a spreadsheet and how to put it right                                                                               |
| `console`          | The frame of the admin website, the names of all places in it, signing in, the overview, projects and the account                      |
| `people`           | People, teams, roles, rights, settings of the site and the audit log                                                                   |
| `server`           | The Server page: backups and what opens them, room, unfinished work, the program, licences                                             |
| `office`           | The page that explains a server's own certificate, in an office without internet                                                       |
| `email`            | The messages that the server sends by e-mail                                                                                           |
| `lists`            | Shared lists: their rows, columns and rules, importing, and what a person has to decide                                                |
| `forms`            | The Forms area: adding, trying, publishing, versions, who may use a form, encryption, deleting                                         |
| `forms_guide`      | The guide "Your first form" with an example of every type of question                                                                  |
| `builder`          | The form builder: the page, the outline, adding and moving questions                                                                   |
| `builder_question` | The form builder: the panel of one question, the names of all types, looks and parameters                                              |
| `builder_choices`  | The form builder: lists of choices, languages, settings of the form, lists a form makes                                                |
| `builder_rules`    | The form builder: conditions and calculations                                                                                          |
| `builder_saving`   | The form builder: saving, two people at one form, mistakes                                                                             |
| `links`            | The links by which people without an account answer a form: making them, handing them out, one for each person                         |
| `keys`             | Making, saving and checking the keys of end-to-end encrypted forms                                                                     |
| `fill`             | The screens for filling in a form: moving, mistakes, dates, places, photos, the end                                                    |
| `device`           | What the collection app says about joining a server, locking, sending and corrections                                                  |
| `collect`          | The collection app itself: its pages, warnings, joining a server, PIN, outbox, settings                                                |
| `devices`          | The page about connected phones and browsers: problems, revoking, commands                                                             |
| `messages`         | Messages from the office to the people of a project, and who has received them                                                         |
| `data`             | The records of a form: table, one record, review, charts, map, checks, export, and opening encrypted ones                              |
| `live`             | What participants of a live session and the screen in the room see: joining, polls, quizzes, results, questions                        |
| `hosting`          | The Live tab of the admin website: preparing and running live sessions, moderation, results                                            |
| `public`           | What people without an account see who open a form by its link: before the first question, after sending, and why a link does not open |
| `programs`         | Phones with other survey apps, keys for programs, webhooks, and the switches for them in the settings                                  |

The website loads an area only when a page needs it, and only in the language on screen.

The Android app carries `common`, `errors`, `fill`, `device` and `collect` too, and an area of its own, `android`, which holds what only the app says or says differently from a browser. After a change to one of these six, also for the website alone, write the app's resources anew and commit them, or the check on GitHub fails:

```
python3 android/core/strings/tools/generate.py
```

The server carries a copy of `email`, for the website never shows it. After a change to it, in `server/`:

```
go test ./internal/mail -run TestWords -update
```

## Format

One flat JSON object. Keys are `snake_case`, because Android uses them as resource names. Values are a small part of the ICU message format:

| Write                                                     | For                                                                                  |
| --------------------------------------------------------- | ------------------------------------------------------------------------------------ |
| `Hello {name}`                                            | A value. A number gets the digits and commas of the language: 1,234,567 or ১২,৩৪,৫৬৭ |
| `{n, plural, =0 {No forms} one {# form} other {# forms}}` | Words that depend on a number; `#` is the number. `other` is always needed           |
| `{n, number}`                                             | The same as `{n}`, when it helps the translator to know that it is a number          |

An apostrophe is an ordinary letter. Only for a real brace write `'{'`.

Write whole sentences. Never build a sentence from pieces in code: the order of words differs between the languages.

## English

UK spelling. Short, plain words. A button says what it does ("Delete form"). An error says what happened and what to do next, and does not blame the reader.

## Bangla

Simple Bangla as field staff in Bangladesh use it, polite (আপনি) and in standard colloquial form (চলিত). Translate the meaning, not the words. Keep the loan words people really use: ফর্ম, সার্ভার, ডিভাইস, পাসওয়ার্ড. Digits are Bangla digits.

One word for one thing, spelt one way, on the website, in the collection app and in the examples:

| English                                     | Bangla                    | Not                              |
| ------------------------------------------- | ------------------------- | -------------------------------- |
| form                                        | ফর্ম                       | ফরম                              |
| project                                     | প্রকল্প                     | প্রজেক্ট                           |
| overview, summary                           | সারাংশ                    | সারসংক্ষেপ                        |
| team                                        | দল                        | গ্রুপ                              |
| group of questions or of answers            | গ্রুপ                       | দল                               |
| person: somebody who has an account here    | ব্যক্তি                     | ব্যবহারকারী, মানুষ                 |
| people in general, such as those who answer | মানুষ                      | ব্যক্তি                            |
| administrator, supervisor, office           | অ্যাডমিন, সুপারভাইজার, অফিস | প্রশাসক, তত্ত্বাবধায়ক, কার্যালয়      |
| export, import                              | এক্সপোর্ট, ইমপোর্ট           | রপ্তানি, আমদানি                   |
| table, chart                                | টেবিল, চার্ট               | তালিকা (that is a list), লেখচিত্র |
| fingerprint of a key or a server            | ফিঙ্গারপ্রিন্ট               | আঙুলের ছাপ (that is a finger's)   |
| ask                                         | জিজ্ঞাসা করুন               | জিজ্ঞেস করুন                       |
| choose                                      | বেছে নিন                  | বাছুন, বাছা                       |
| version of a form                           | সংস্করণ                    | ভার্সন                            |
| audit log                                   | কাজের খাতা                | অডিট লগ                          |
| repeat: a group that is asked several times | রিপিট                     | বারবার করা গ্রুপ                   |
| form ID; main language of a form            | ফর্ম আইডি; প্রধান ভাষা      | ফর্মের আইডি, মূল ভাষা              |
| settings of a form or a question            | সেটিংস                    | সেটিং (that is one of them)      |
| sheet and row of a spreadsheet; Excel       | শিট, সারি; এক্সেল          | পাতা (that is a page), লাইন      |
| copy to paste it; make another one of it    | কপি করুন; অনুলিপি           | কপি for both                     |
| key of encryption; key for a program        | চাবি                      | কী                               |
| webhook                                     | ওয়েবহুক                    | ওয়েব হুক                          |
| reject a record; cancel, clear              | প্রত্যাখ্যান করুন; বাতিল      | বাতিল for both                   |
| undo changes; bring back what was deleted   | আগের মতো করুন; ফিরিয়ে আনুন  | বাতিল করুন (that is cancel)       |
| still, not yet                              | এখনো                      | এখনও                             |
| old, above                                  | পুরোনো, ওপরে               | পুরনো, উপরে                       |

Speak politely of everybody, also of somebody nobody knows and of nobody: কেউ দেখতে পারেন না, কেউ যাচাই করেননি, মানুষ যা দেখবেন, যাঁর কাছে কোড আছে তিনি. A device, a form and the server take the plain verb: সার্ভার পড়তে পারে না.

The tests hold the wording to this list.

**All Bangla here is a draft until a named person has approved it.** [`STATUS.json`](STATUS.json) lists what has been approved, by whom and when. Every key that is not listed there is a draft, and an approved text becomes a draft again when it changes.

## Checks

In `web/`:

```
node scripts/check-strings.mjs                              # both languages complete, placeholders equal, every error code and logged action worded
node scripts/check-strings.mjs --drafts                     # also lists the Bangla that nobody has approved yet
node scripts/check-strings.mjs --approve errors --by NAME   # records that NAME has read and approved an area
```

The first check also runs with the website's tests.
