<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# The console: the admin website

| Where    | What                                                                                                      |
| -------- | --------------------------------------------------------------------------------------------------------- |
| `*.ts`   | What every page can use: who is signed in, the project on screen, sending a form, titles, addresses       |
| `frame/` | What is around the pages: navigation, tabs of a project, notices, the question for the password           |
| `parts/` | Pieces that several areas share                                                                           |
| `areas/` | The pages, one folder for each area                                                                       |
| `../ui/` | Buttons, fields, tables, dialogues. See them all at `/gallery/` of the development server (`npm run dev`) |

## An area

An area is a folder in `areas/` with an `index.ts`. Nothing has to be registered anywhere else. This one adds a tab to every project:

```ts
// areas/lists/index.ts
import { defineArea } from '../../area';
import { t } from '../../words';
import { l } from './words';

export default defineArea({
    strings: l,
    tab: {
        path: 'lists', // /projects/<project>/lists
        label: () => t('lists'),
        needs: 'list.read',
        order: 30,
        routes: [
            { path: '', component: () => import('./ListsPage.vue') },
            {
                path: ':list',
                meta: { whole: true, title: () => l('list') },
                component: () => import('./ListPage.vue'),
            },
        ],
    },
});
```

```ts
// areas/lists/words.ts
import type en from '../../../../../strings/lists.en.json';
import { strings } from '@/lib/i18n';

export const l = strings<typeof en>('lists');
```

```vue
<!-- areas/lists/ListsPage.vue -->
<script setup lang="ts">
const { project, can, at } = useProject();
const lists = useAsync((signal) =>
    call('GET /api/v1/projects/{project}/lists', { path: { project: project.id }, signal }),
);
</script>

<template>
    <TabHeader :heading="t('lists')" :text="l('about')">
        <Button v-if="can('list.manage')" kind="filled" :to="at('lists', 'new')">{{ l('new') }}</Button>
    </TabHeader>
    <AsyncView v-slot="{ data }" :of="lists">…</AsyncView>
</template>
```

- **Pages load only when somebody opens them.** Write `() => import(...)` for each, and import nothing heavy in `index.ts`: that file is part of the first load.
- **`strings`** is the wording of the area. It has arrived before any of its pages is shown. Add the area to the table in [`strings/README.md`](../../../strings/README.md).
- **`needs`** is the right somebody must have: one, or several of which any one is enough. For a tab it is a right in that project, for `place` and `routes` a right for the whole site. Who lacks it does not see the entry, and gets a plain explanation at the address. The server checks every request in any case; this only spares people a refusal.
- **`place`** is an entry in the main navigation, **`routes`** are pages for the whole site. `areas/audit` is a short example.
- **`waiting`** gives the overview what waits for the signed-in person in one project, for example records to be approved.
- **`meta.whole`** is for a page inside a project that has a heading of its own: the tabs and the project's name are left out. Begin it with `<PageHeader :above="above('lists')">`.
- **`meta.strings`** on a route brings the wording of another area along; `areas/messages` uses it for the names of roles.
- **`order`** puts entries in their place. Navigation: overview 10, projects 20, people 30, devices 40, audit log 80, server 85, settings 90. Tabs: forms 10, data 20, lists 30, team 40, devices 50, messages 60, settings 70. Their names are already in `strings/console.*.json`.

## On a page

- **Asking the server**: `call('GET /api/v1/…')` in `useAsync` or `useKeyset`, shown with `<AsyncView>` or `<DataTable>`. They show waiting, errors and empty lists. When the connection is back, what failed is asked again by itself.
- **What no page has to deal with**, because `requests.ts` does it for all of them: a lost connection, a slow answer, a session that has ended, and a server that asks for the password again. After the password the same request is sent once more.
- **An answer that got lost** needs the `attempt` that `useSubmit` and `undo` give you: hand it on to `call`. TypeScript asks for it wherever a request makes something. All requests for one thing then have one name, however often the person presses, and the server does nothing twice under one name: it answers as it did the first time (`server/internal/httpapi/attempt.go`). The name is dropped after a success, when the person has seen what is there now, and when they want another thing: `sameFiles` tells whether a file that was chosen again is the same one. It belongs to the page and is gone with it, because a page opened anew shows what is there. A dialog that makes something takes its attempt from the page behind it: `useAttempt(shown, { open, read })` reads that page again when the dialog closes after a lost answer, and keeps the name until this has come, also when the dialog is opened again before. For a button on the page there is `useAttempt(shown)`. Where the same try could be there twice all the same, as an import of another file without IDs, say so before the second one. What only looks has no name; such a request is listed under `Harmless` in `lib/api/client.ts`.
- **Sending a form**: `useSubmit(fields, send, check)` shows refusals beside the fields and puts the keyboard at the first one. `useUnsaved(dirty)` asks before somebody leaves with changes.
- **The button that saves** something that exists already is `<SaveChanges :dirty :busy>` (`parts/SaveChanges.vue`), on every page: outlined until something has changed, then filled with “Not saved yet” beside it. It is never disabled. What is new gets `fresh`, and is filled from the beginning.
- **Saving a whole thing**, such as a person, a role or the settings of a project: `useWhole` in `meanwhile.ts`. The server gives a `revision` with it and takes it back with the save; when somebody else has saved meanwhile it refuses with `changed_meanwhile`. The page keeps what was typed, also while the save is on its way (so go to another page after saving only when it is not `dirty`), and `<ChangedMeanwhile>` shows what is different now and offers to take it over or to go on. Never fetch the thing again just before saving it to get past this.
- **Undo** in a snackbar: `undo(failed, work)` in `undo.ts`. When it does not work it says so and offers to try again, because the snackbar is gone by then.
- **Somebody else at the same computer**: every request says for whom the page was opened. When another person has signed in meanwhile, in another tab too, the server refuses it with `other_person` and the page is loaded anew.
- **The project on screen**: `useProject()`. Call `reload()` after changing something its frame shows, such as the number of forms.
- **The name in the browser's tab**: `meta.title`; a page about one thing calls `useTitle(() => person.name)` as well.
- **A new page for each address**: a page starts afresh when a name in its path changes, so it can read its address once. A change after the `?` keeps the page; `useQuery()` reads and changes it, for filters.
- **Several people at once**: `parts/PeopleChoice.vue` has a box for each and a search when they are many.
- **The keyboard's place**: when a button goes away because its work is done, or with its row, what stands nearest to its place takes the focus: the next row, the one before, the first row that "Show more" has added, or the group or heading that the button belonged to (`ui/use/keptFocus.ts`). Nothing has to be done for it; call `moveFocusTo` where there is a better place, as the filters do. Do not use `autofocus` outside a dialog: browsers heed it once for each page they load.
- **Afterwards**: `showSnack(...)` says that something was done, `confirm(...)` asks before something that cannot be undone.
- **Saving a file**: `saveFrom(address)` for one of any size: it asks the server first and throws what stands in the way, so the page has to say it. A link to one gets `@click="saveLinked"`, which does say it. `fetchAndSave(address)` for a small one that the server makes on request, `saveAs(content, name)` for one made on the page (`save.ts`).
- **Wording of another area** on one page of an area: `meta: { strings: k }` on a child route, as `/keys` does in `areas/forms/index.ts`.
- **Sending something by e-mail**: only while `person().site.mail` is true, for most servers send none; everything must work without. The server answers with `MailedOut`, also when the message did not go, and `parts/MailFailure.vue` says why.
- **What only somebody with every right may change**, such as the address of the server and the mail server: ask `person().whole`, show the others what is set, and say in one sentence who can change it.
- **Every page says what it is for** in one sentence below its heading, and an empty one says what to do first.

## Keys of end-to-end encrypted forms

`keyfile.ts` makes and reads them, `parts/KeyMaker.vue` leads through making one, and `parts/KeyInput.vue` takes one from its file or from paper. The secret part is never sent, never kept in the browser's storage and never written into a log: it lives in the variables of the page that needs it and is gone with that page. A page that opens encrypted records asks for the key again. `lib/fingerprint.ts` gives the text by which people compare a key, as [`contracts/osp-v1.md`](../../../contracts/osp-v1.md) section 4 says.

## Tests

`tests/console` runs the pages in a real browser against the real server. `site.ts` starts a server of its own for each worker and gives a test signed-in people:

```ts
test('A supervisor sees the lists but cannot add one', async ({ owner, open }) => {
    const project = await owner.project('Household survey');
    const rahima = await owner.colleague(
        { name: 'Rahima Khatun', roles: [{ role: 'supervisor', rows: { kind: 'all' } }] },
        project.id,
    );
    const page = await open(rahima, `/projects/${project.id}/lists`);
    await expect(page.getByRole('link', { name: 'New list' })).toHaveCount(0);
});
```

`npm run e2e` builds everything first. To run one file again and again without building, set `OBHIJATRA_E2E_SERVER` to the path of a built server. Put a page of a new area into `tests/console/looks.spec.ts` as well: it checks every page in several sizes, languages and colours, and takes pictures to look at. They are put into `test-results/pictures`, or into the folder that `E2E_PICTURES` names. An area with many pages can have a file of its own, as `forms-looks.spec.ts`; the checks themselves are in `looks.ts`.

`forms-kit.ts` puts forms and records onto the server for a test: `Desk` adds and publishes them, `collect` lets a device send records.

`postbox.ts` is a made-up mail server for what the server sends by e-mail: `sendThrough(owner, box)` sets it up, and `await box.next()` gives the letter that arrives.

Phones take part in these tests too: `collector.ts` gives collectors a real device that runs in Node, with a list of households and two forms. It sends when the test says so, and can be offline, have a wrong clock or hardly any space:

```ts
const village = await Village.found(owner, 'Household survey');
const rina = await village.collector('Rina Das');
await rina.registers('Salma, Uttar Char', { head: 'Salma', members: '4' });
await rina.sync();
```
