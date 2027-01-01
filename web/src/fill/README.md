<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# web/src/fill

The screens for filling in a form: the same ones in the collection app, on a public form and in the preview of the console. They show what `src/engine` says and know no rules of their own. They store and send nothing either: that is the caller's part.

## Use

```vue
<script setup lang="ts">
import { OpenForm } from '@/fill';
</script>

<template>
    <OpenForm
        :source="{ xform, files }"
        :options="{ mode: 'new' }"
        :on-save="(draft) => drafts.put(draft)"
        :on-finalise="(record) => outbox.put(record)"
        @leave="router.back()"
    />
</template>
```

`<OpenForm>` fetches the form engine, which is large, only now; it opens the form and shows `<FormFiller>`, or `<RecordView>` when `options.mode` is `view`. A form that does not open says why in plain words. All props, events and slots of those two can be put on it.

| `<FormFiller>`       |                                                                                                                                                                                                                                                                   |
| -------------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `onSave(draft)`      | Awaited. Called shortly after each answer, when the page goes out of sight, and before leaving. The menu says "saved" only once it has succeeded; when it rejects, the person is told and the form stays open. Without it nothing is kept, and leaving asks first |
| `onFinalise(record)` | Awaited. The form ends only when it has succeeded, so it is the place to seal and store, or to send. Until then the form takes no more answers. Rejecting with an `AbortError` goes back to the form without a message                                            |
| `onDiscard()`        | Deletes the draft. Without it the form cannot be discarded                                                                                                                                                                                                        |
| `onRevert()`         | Makes the draft what it was when it was opened. Give it only for one that was there before; the menu then offers to undo the changes                                                                                                                              |
| `@leave`             | The person is done here, finalised or not. Everything has been saved                                                                                                                                                                                              |
| `purpose`            | `collect` (the default), `public` (people answering for themselves: progress, "Send"), `preview` (nothing is kept) or `office` (correcting a record that has arrived)                                                                                             |
| `note`               | Whose record it is, under the title                                                                                                                                                                                                                               |
| `correction`         | `{ note, by, questions }` of the reviewer who sent the record back. Use it with `mode: 'edit'`                                                                                                                                                                    |
| `progress`           | Shows or hides the progress bar, whatever the purpose                                                                                                                                                                                                             |
| `maxFileBytes`       | The largest file that is taken; 100 MB when not given. The server takes no more than 500 MiB                                                                                                                                                                      |
| `tiles`              | The ground of the maps: a `TileSource` that reads an offline map file. Maps also work without                                                                                                                                                                     |
| `swipe`              | Swiping goes to the next or previous question. Off when not given                                                                                                                                                                                                 |
| `embedded`           | Stays inside the box it is put in, instead of filling the window, and leaves the keyboard where it is when it opens                                                                                                                                               |
| slot `finished`      | Shown after finalising, with `{ record }`. Put `tabindex="-1" data-fill-focus` on its heading: the focus goes there                                                                                                                                               |
| slot `help`          | Whom to ask, above our own help                                                                                                                                                                                                                                   |

A ref to `<OpenForm>` has `keep()`: it saves also what is only half typed. Await it before locking the app.

An error of the server that `onSave` or `onFinalise` rejects with (an `ApiError`) is shown in the words of `strings/errors`; any other as "do not close this page".

`<RecordView>` shows every answer of a record to read: a `level` for its first headings, `files` for photos and sound (give the session `attachments`), and the slot `beside` with `{ question }` for a remark or a button next to each answer. It brings no page around it.

A rule of the form that cannot be worked out holds nobody up: the end of the form names the question and says whom to tell. `session.errors` has the reasons. In the console such a rule, once seen while trying a draft or opening it, stops the draft from being published, and so does a form that the browser cannot open, unless the Android app can; the server does not check this, because it never evaluates form logic.

## How it is made

- `FormFiller.vue` is the frame: moving, checking, saving, the end, corrections. `context.ts` holds what the parts share. One question is a `QuestionBox`; `controls/index.ts` says which control a type of question gets. Only the questions of the page exist in the document.
- What is typed stays exactly as typed. `typed.ts` reads it when the person moves on, never at each key, because Bangla keyboards build one letter with several. Text that cannot be read as an answer (a date such as "31/2") stays in the field and counts as a problem.
- `calendars.ts` reckons in other calendars. Records always hold the ordinary date.
- `map/` draws maps with points, lines and the choices of a list by itself: a grid and a scale without a map file, pictures of the ground with one.
- `pictures/` turns, shrinks and cleans photos in a worker: a photo loses its place, its time and the name of the phone unless the question has the word `keep-location` in its appearance.
- The camera, the reader of codes, maps, drawing and the less common controls are fetched when a form first needs them. `fetchParts()` fetches them ahead, for a page that must go on working when the connection breaks.

Four appearance words are ours: `bangla` for a date in the Bangla calendar, `keep-location` for a photo that keeps its place, and beside `numbers` the words `numbers-phone` and `numbers-decimal` for the keys that a phone shows.

A form in Arabic, Urdu or another script from right to left turns the whole page round, also where its name does not say the language: then the first words tell (`language.ts`). Our own words keep their direction (`parts/turned.css`). A box that holds words of the form and ours together gets `:dir="fill.dir"`, and around one question or title `fill.dirOf(node)`, which follows its own first letter where the form names no language: "auto" passes over the words of the form, which name their own direction.

## Where the browser differs from the Android app

| In a browser                                                                               | Why, and what happens instead                                                                               |
| ------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------- |
| No sound is recorded in the background                                                     | Browsers stop it when the page goes out of sight. A form that asks for it says so on its first page         |
| Walking a line stops when the screen goes dark or another app opens                        | The same. The screen is kept on where the browser allows it, and a gap in the line can be tapped in by hand |
| It cannot tell a made-up place from a real one                                             | Browsers give no sign of it                                                                                 |
| Nothing keeps others from taking a picture of the screen                                   | Browsers cannot forbid it                                                                                   |
| Videos come from the phone's own camera app or a file                                      | A long video would not fit into the memory of a cheap phone                                                 |
| Questions that another app on the phone answers can only be typed                          | A page cannot call another app and get its answer back                                                      |
| Printing a label from a question is not possible                                           | It says so                                                                                                  |
| Time is chosen with the browser's own clock, beside a field to type it                     | Bangla digits are read in the field                                                                         |
| The Back button of the browser goes to the previous question                               | As in the app. On the first question it saves and closes. In the preview it leaves the page as usual        |
| Numbers keep 15 digits                                                                     | The app keeps every digit as typed. Longer numbers are refused with a message, not rounded                  |
| Text with a pattern to match has no limit of 1,000 characters                              | The browser matches patterns itself. A badly made pattern can hold up the page for a long text              |
| Half a date or number that cannot be read is not in the draft                              | A draft is a record, which has no place for it. It stays on the screen until the form is closed             |
| Letters come in the typeface of the website, and colours of a form are ignored in the dark | A form cannot bring typefaces; its colours are made for white paper                                         |
| Taking an entry out of a repeat asks first when it holds answers, and can be undone        | On a computer a press goes wrong more easily                                                                |

## Tests

```bash
npx vitest run tests/fill                     # calendars, reading what is typed, distances, photos, words
npm run e2e:fill                              # the screens, in Chromium, Firefox and WebKit
npm run e2e:fill -- --project=chromium forms.spec.ts
```

`forms.spec.ts` fills in every form of `conformance/forms` and `converter/samples` by touch, mouse and keyboard, in English and Bangla, and compares the finished record with one that the engine made from the same answers. `screens.spec.ts` and `devices.spec.ts` test how the screens behave. `looks.spec.ts` shows every type of question in seven looks (one of them in Firefox and WebKit too) and checks each with axe; with `FILL_PICTURES=/some/folder` it also keeps a picture of each. `speed.spec.ts` measures a form with 500 questions on a processor made six times slower.

`NO_MEDIA=1` is for WebKit on a computer without its media libraries, where the first sound or the camera would end the browser. The test of the camera's code reader is then left out.
