<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# web/src/collect

The collection app for phones, tablets and computers in the browser, at `/collect/`. On an iPhone it is put on the Home Screen. It works without a connection from the second start on.

It is the screens and little more: keys, encrypted stores and sending are in [`../device`](../device/README.md), the form itself in [`../fill`](../fill/README.md), buttons and lists in `../ui`.

| Where            | What                                                                                             |
| ---------------- | ------------------------------------------------------------------------------------------------ |
| `main.ts`        | Starts the app; `App.vue` decides between the pages, the lock and "cannot start here"            |
| `router.ts`      | The addresses, and who may be where: nobody joined, no PIN yet, locked                           |
| `sw.ts`          | The service worker: a small program that the browser keeps, which hands out the files of the app |
| `state/`         | What several pages share, without anything to look at                                            |
| `pages/`         | One file for each page                                                                           |
| `parts/`         | Pieces of pages: the PIN field, a record in a list, the line about sending                       |
| `../../collect/` | The page that is loaded                                                                          |

## Rules that are easy to break

- **Say only what is known.** "Sent" means that the server has confirmed the record with its signature. `state/progress.ts` turns the state of a record into words, and it is the only place that does.
- **The browser may be closed at any moment.** An answer is stored as soon as its field is left. Whatever takes several steps is written so that it can stop between any two of them (`state/filling.ts`).
- **Several tabs.** One draft is open in one tab only; locking locks every tab; a new version waits until no form is open in any tab (`state/update.ts`).
- **A lock saves first.** A form that is open when the app locks keeps what was typed, and opens again at the same question.
- **A new version never waits inside the browser.** The service worker takes over as soon as it has all files and goes on handing out the version in use, until a page asks for the new one. A worker that waits gets lost when Firefox is closed meanwhile, and the app would then not open without a connection (seen in half of the test runs).
- **Nothing of the server's answers in the cache.** The service worker touches only the files of the app; `/api` and `/osp` pass it by.
- **A list can have 50,000 entries.** Its page (`pages/ListPage.vue`) goes through them once for each step (`state/lists.ts`) and draws only what is near the screen (`parts/LongList.vue`). A test measures it with 20,000 entries on a processor six times slower.
- **Work from an entry of a list** (`state/entry.ts`, docs/decisions/0021): which forms go with an entry is read from the forms. A form never begins without the choice that somebody came with: if the question does not offer the entry, the page says so.
- Pages load when they are opened. A module that watches `engine` may therefore arrive after somebody has unlocked: such a watch is always `immediate`.
- What a person should know, and what they can do about it, is a notice in `state/notices.ts`, the most pressing one first.

## The mark

A path between two points, which is what the name of the project means. `../ui/Mark.vue` shows it in the pages of the app and of the website; `node scripts/build-app-icons.mjs` draws the icons in `public/collect/icons/` and writes the manifest for installing.

## Tests

```bash
npm test                                # among others tests/unit/collect
npm run e2e:collect                     # tests/collect: Chromium, Firefox and WebKit, against the real server
BROWSERS=chromium npm run e2e:collect -- work.spec.ts
E2E_PICTURES=/some/folder npm run e2e:collect -- looks.spec.ts   # a picture of every page in seven looks
```

`tests/collect/app.ts` has a `Phone` whose browser can be closed and opened again, and `tests/e2e/office.ts` a real server and a connection to it that a test can cut, slow down or let answers get lost on.
