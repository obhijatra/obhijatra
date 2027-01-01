<!-- SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953) -->
<!-- SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial -->

# web/src/device

Everything below the screens of the collection app: who uses this device, their encrypted stores, and sending and receiving. The rules are in [`contracts/osp-v1.md`](../../../contracts/osp-v1.md), [`crypto-v1.md`](../../../contracts/crypto-v1.md) and [`stability-v1.md`](../../../contracts/stability-v1.md).

Screens import only from `@/device` and, for the words of an error or a reason, from `@/device/wording`.

```ts
const device = new Device({ version, language: () => 'bn' });
await device.start(); // once, when the app opens: everyone's finished records are sent

// Joining. A QR code: enrol(readLink(text)). A typed address and code: show found.fingerprint first.
const found = await device.findSite(readTyped(address, code));
const { id } = await device.enrol(found.link); // after the person has compared it
const engine = await device.createVault(id, pin);

// Every day.
const engine = await device.engine(person.id);
await engine.vault.unlock(pin);
const forms = await engine.vault.library.forms();
const { form, letGo } = await engine.vault.library.begin(forms[0].id); // fill in the version that is `ready`
const id = await engine.vault.records.create({ form, version, instance, xml, title });
await engine.vault.files.add(id, name, type, blob);
await engine.finalise(id, { answers: { xml, title }, files }); // sealed, signed, in the outbox; sent by itself
letGo(); // when the form is closed, finished or not
engine.subscribe((state) => …); // what to show about sending, and what the person should know
```

`begin` keeps the version here while the form is open: before the first answer is stored nothing else would, and a newer version may come. For a correction, `library.hold(record.version)` does the same, and keeps the record.

When `create` fails with `storage_unavailable`, nobody can tell whether the draft was stored. Give it an `id` of your own, the same at every try, and there is only one.

Until `finalise` has sealed a record the draft stays as it is, with all its files. Then the finished answers and the files that were named take its place in one step, and saving the draft once more throws `not_a_draft`. If a page saves a draft meanwhile, what was sealed counts.

## What screens have to deal with

Everything here is told by `subscribe` of the device, the engine or the vault. Nothing has to be asked for again and again.

**`SyncState`**, from `engine.subscribe`:

| Field            | What to do                                                                                                                                                                                                                                                                  |
| ---------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `attention`      | So many records need a person. `RecordSummary.reason` says why. `engine.retry(record)` sends one again                                                                                                                                                                      |
| `filesHeld`      | Files over 1 MiB wait for Wi-Fi now. That concerns a record in `progress` or a form only when its `largeOnly` is true, and the files of forms (`formFilesMissing`) when `formFilesLarge` is. `engine.sendNow({ overMobileData: true })` sends and fetches them all the same |
| `refused`        | This device or account was cut off. Finished records are still sent. A new code connects the person again                                                                                                                                                                   |
| `offlineTooLong` | The store does not open before there are news from the server: offer `engine.sendNow()`                                                                                                                                                                                     |
| `updateNeeded`   | This app is too old to begin new records                                                                                                                                                                                                                                    |
| `keysChanged`    | Forms whose keys changed, see below                                                                                                                                                                                                                                         |
| `movedTo`        | The office has a new address. This app cannot take its records along: once nothing is unsent and no draft is left, the person opens the app there and connects again. `""` while there is none                                                                              |

**End-to-end encrypted forms.** `FormSummary.sealing` says who can open the records that are finished now; show its `mode` on the form and at the start of every record. `sealingQuestion` says what the person has to be asked:

| Value         | Meaning                                                                                                                                                             |
| ------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `''`          | Nothing                                                                                                                                                             |
| `'first'`     | Nobody has accepted the keys yet. Until then `records.create` and `engine.finalise` throw `keys_not_accepted`                                                       |
| `'keys'`      | The server names other keys. Records go on being sealed for the accepted ones                                                                                       |
| `'opened'`    | The server says that it may read the records from now on. Records go on being sealed for the accepted keys. The person asks the key holder whether this is intended |
| `'none_left'` | The server names no key any more. The accepted ones stay in use. Nothing to accept, only to report                                                                  |

`sealingChange` is what the server asks for, with the fingerprint of every key (`k7qd 2m4x p3ab 6wzt n5hc`, as the key holder's page shows it). After the person has compared them: `library.acceptSealing(form.id, form.sealingChange)`. The answer is remembered for the account on this device, also when the form is deleted and comes back.

**Corrections.** A record with `mayCorrect` can be corrected: `records.create({ …, corrects: id })`. Its other fields for this: `review` and `note` (what the office said), `correctedBy`, `lists` (`'waiting'` while its changes to shared lists have not been dealt with), `elsewhere` (a newer revision was sent from another device of this person) and `gone` (the server does not have it any more).

**A person who joined again.** The device keeps the store of an earlier enrolment until everything in it is dealt with. `Person.newer` is the ID of a newer store of the same person, or `""`: leave the old one out of the list of names. After `createVault`, and after `unlock`, ask for what is left:

```ts
const me = engine.vault.person; // the ID of the person whose store this is
for (const old of await device.earlier(me)) {
    if (old.agreed) continue; // answered before, only the PIN was missing: offer it in the settings
    // old.account === 'other': the server does not know the old device, and gave the person a new account.
    // Show old.name and ask "Is this you?". No: device.notSame(old.id, me).
    // old.canOpen: ask for the old PIN. Throws like unlock().
    await device.openEarlier(old.id, pin);
    // Brings over drafts, sent records and changes of lists; then the old store goes.
    await device.bringOver(old.id, me, { onProgress: (done, total) => … });
}
```

- Without a yes nothing moves, and nothing is lost by asking later.
- If the PIN is forgotten, or `canOpen` is false, show `waiting` and `finishedFrom` to `finishedTo` instead. After a yes: `bringOver(…, { withoutPin: true })`. Only finished records come along. Drafts stay in the old store, in case the PIN is found again; then `earlier()` goes on listing it, with `agreed`.
- `bringOver` first asks the server what it still orders for the old device, for at most ten seconds, and does that: send records once more, lock (then it throws `locked`, and the store has to be opened with the old PIN once more) or wipe (then it throws `wiped`, or `wiped_still_sent` when finished records of it still wait: they go on by themselves. Nothing can be brought over any more, and `earlier()` does not list the store again).
- `bringOver` throws `open_elsewhere` when a draft is open in another tab. Everything else has moved by then; call it again once that tab is closed. The same helps after any interruption.
- Finished records need none of this when the account is the same: they are sent in any case.

**A record of a form that the server does not know** (`reason` `unknown_form`), because the server was restored from a backup. When the form comes back in the same project, the record is sent by itself. Otherwise show `engine.formChoices(record)`, each with its project, and call `engine.sendAs(record, choice.form)` with the one the person chose. An empty list means that there is nothing to choose yet.

**A record of a person who has no role in its project** (`reason` `not_allowed`), as after such a restore: it is sent by itself when somebody has given a role again.

**A record that is damaged.** Storage can spoil a single thing, and that never stops the others. With `reason` `damaged` the sealed copy that was to be sent is lost: `engine.retry(record)` makes a new one from the answers. `RecordSummary.damaged` says that the record itself cannot be read here: it has no title, and `records.open` throws `damaged`. If it is finished it is sent all the same; a draft is lost, and the supervisor should hear of it before the person deletes it. The office sees such records only as unsent. What came from the server and is damaged comes again with the news (forms, lists, messages); until then `library.all` leaves it out, and a list lacks no row silently: it throws `damaged`. A person whose name is damaged has `name` "" and can still open the store.

**A device that is nearly full.** Files leave 20 MiB free, and what is sealed to be sent and news from the server leave 10 MiB, for answers and for what the app has to note. Without room for news or for the files of a form, `error` says `storage_full` and records are sent all the same, since that is what makes room. Orders to lock or to wipe are carried out without any room: a wipe then deletes first and makes its notes afterwards.

**A server that takes no records now**, for example because its disk is full: `error` says `busy` or `server_error`, `nextTry` says when they are tried again, and news and orders come all the same. With `reason` `too_many_open` only that one record waits, for others of this device that the server has in part.

**A check-in that fails** in the server holds up nothing and is not told as an `error`: it is made up for with a later exchange.

**After a break of the connection** the next look at the line comes as soon as the wait is over, once; while it is gone, every five minutes. What a server asked for with `Retry-After` holds also when the connection becomes better; only `sendNow()` asks it earlier, once: what fails during that run waits again.

**A slow line.** The server is told once an hour, and at "Send now", about records of which it lacks only files; in between their files simply go on. After every pull that was broken off half as many news are asked for first, down to one, and files up to 1 MiB and news take turns at being first, so that neither keeps the other from getting through. Within a pull the pages grow again as soon as some have got through (`PageSize` in `sync/pace.ts`). Larger files always go after the news, and make way for them in the middle when they are due again: an order to wipe may be among them. A line that loses the news keeps no file back for long: the news wait longer after each second loss, and meanwhile the files go on.

**Large files.** `vault.setWifiOnly(true)` lets files over 1 MiB wait for a network that is not metered; `vault.wifiOnly()` says what the person chose. The administrator can ask for the same: then it counts whatever the person chose, unless they press "Send now" with `overMobileData`. Both are asked before each piece, so a file also stops in the middle when the network or the rule changes.

**News.** They are fetched when the app is opened, unlocked or shown again, on another network, along with what is sent, and by themselves every hour for as long as the app stays open. `vault.setNewsEvery(ms)` changes the hour for one person; more often than every five minutes the server is not asked. A browser does nothing while the app is closed.

**Copies of sent records** go when the form says so, or with `records.forget(ids)`. A record goes with all its corrections, or not at all: `RecordSummary.group` is the same for them, and `mayForget` says whether they can go, which is when the server has each of them and nothing is to be corrected. So the older copy stays while its correction is a draft or waits to be sent; it is what is left if the person gives the correction up. Nothing else that is finished can be deleted by hand. `forget` throws `copies_in_use` if it had to leave some because a form of theirs is open in some tab.

**What is left of a deleted copy** is a note without answers (`past` in `vault/schema.ts`): that this device has sent it, and when. By these notes `corrected` and `elsewhere` tell a correction that was made here from one that came from another device, and what somebody may do does not depend on the copies that are left. The office can ask for a correction of a record that has no copy here: `records.farRequests()` names these, with the office's note, the form and the day. They cannot be corrected here, because the server hands out no answers, so the page says whom to tell.

**Records that nobody here can read.** Finished records from a store that was wiped, or whose PIN is lost, are in `SyncState.progress` and in `unsent`, but not in `records.list()`. Show how many there are, not what is in them.

**Orders from the office** need no screen of their own. After a lock the store is closed (`locked`). After a wipe `Person.leftover` is true and the name is gone; the store disappears once it has handed in its finished records.

| Folder       | What is in it                                                                    |
| ------------ | -------------------------------------------------------------------------------- |
| `crypto/`    | Signing, sealing, boxes, the PIN; slow work runs in a worker                     |
| `vault/`     | One person's store: records, files, forms, shared lists with this device's edits |
| `sync/`      | The messages, joining, pulling, packing, pushing, and orders from the server     |
| `stability/` | How good the connection is, and what may be sent over it                         |

## Tests

```bash
npx vitest run tests/unit/device                                              # in Node, with a made-up world
npx playwright test --config tests/unit/device/browser/playwright.config.ts   # keys and store in three browsers
npx playwright test --config tests/e2e/playwright.config.ts                   # with the real server
UPDATE_VECTORS=1 npx vitest run tests/unit/device/vectors.test.ts             # writes contracts/vectors/web.json
```

The last but one builds the server from `server/`, or uses the program that `OBHIJATRA_BIN` names. `BROWSERS=chromium` runs only one browser.
