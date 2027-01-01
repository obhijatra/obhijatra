// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// A person who has to connect again: what goes along from the earlier store, with the old PIN and
// without it, and what happens to records whose form the server does not know any more.
import { describe, expect, it, vi } from 'vitest';
import type { Earlier } from '@/device';
import { readLink } from '@/device/sync/link';
import { vaultName } from '@/device/vault/schema';
import { Field, at, noNetwork } from './field';
import { FakeServer, respond } from './server';
import { forms, newTree, oak, palm, visit } from './shared/entities';
import { goodPin } from './shared/place';

// Two stores, two enrolments and a server: too much for five seconds on a busy machine.
vi.setConfig({ testTimeout: 30_000 });

const minute = 60_000;
const hour = 60 * minute;
const day = 24 * hour;

const databases = async () => (await indexedDB.databases()).map((d) => d.name).sort();

const summary = async (f: Field, id: string) => (await f.do(() => f.vault.records.open(id))).summary;

const earlier = (f: Field): Promise<Earlier[]> => f.do(() => f.device.earlier(f.person));

/** The person gives the old PIN and says that the store is theirs. */
async function bringOver(f: Field, old: string): Promise<void> {
    await f.do(async () => {
        await f.device.openEarlier(old, goodPin);
        await f.device.bringOver(old, f.person);
    });
    await f.world.quiet();
}

const accountOf = (f: Field) => [...f.server.devices.values()][0]?.account;

const packagesOf = (f: Field) =>
    f.do(() => f.vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll()));

const withTrees = () =>
    Field.ready((s) => {
        const properties = ['tree_name', 'height'];
        s.put('list', 'list-1', { project: 'project-1', name: 'trees', title: 'Trees', properties });
        const data = { tree_name: 'Oak', height: '12' };
        s.put('entity', `id-of-${oak}`, {
            list: 'list-1',
            uuid: oak,
            label: 'Oak',
            version: 1,
            owner: '',
            data,
        });
        s.addForm('new', { name: 'New tree' }, forms.new);
        s.addForm('visit', { name: 'Visit a tree' }, forms.change);
    });

describe('the same person, with a device that the server still knows', () => {
    it('sends its records with its old keys also after the same person has joined again', async () => {
        const f = await Field.ready();
        const [device] = f.server.devices.values();
        f.world.network = noNetwork;
        const old = [await f.record({ files: { 'a.jpg': 'photo' } }), await f.record()];
        const draft = await f.draft();
        const before = f.engine;
        f.direct();
        f.server.revoke();
        await f.join(device?.account);
        const own = await f.record();
        await f.world.pass(5 * minute);
        for (const r of old) expect(f.server.records.get(r.instance)?.device).toBe(device?.id);
        expect(f.server.records.get(old[0]?.instance ?? '')?.files[0]?.bytes.toString()).toBe('photo');
        expect(f.server.records.get(own.instance)?.device).not.toBe(device?.id);
        expect([before.state.unsent, f.state.unsent]).toEqual([0, 0]);
        // Whoever remembers the old PIN can finish the draft; it goes the same way.
        await f.do(() => before.finalise(draft.id));
        await f.world.pass(10 * minute);
        expect(f.server.records.get(draft.instance)?.device).toBe(device?.id);
        expect(f.server.stored.length).toBe(4);
        expect(await f.do(() => f.device.people())).toMatchObject([
            { leftover: false, refused: expect.any(String) },
            { leftover: false, refused: expect.any(String) },
        ]);
    });

    it('still knows which records it has sent, and when, also those whose copy was deleted', async () => {
        const f = await Field.ready();
        const r = await f.record();
        await f.sync();
        const { sentAt } = await summary(f, r.id);
        await f.do(() => f.vault.records.forget([r.id]));
        const old = f.person;
        f.world.now += day;
        await f.join(accountOf(f));
        await bringOver(f, old);
        await f.sync();
        f.server.review(r.instance, 'has_issues', { may_edit: true });
        await f.sync();
        expect(await f.do(() => f.vault.records.farRequests())).toMatchObject([{ sentAt }]);
        // Nothing of the earlier store is asked for again once the server has lost the record.
        f.server.delete('submission', f.server.itemOf(r.instance));
        await f.sync();
        expect(await f.do(() => f.vault.db.read(['past'], (tx) => tx.objectStore('past').count()))).toBe(0);
    });

    it('deletes a store whose PIN is lost once nothing is left to send', async () => {
        const f = await Field.ready();
        const [device] = f.server.devices.values();
        f.world.network = noNetwork;
        const { instance } = await f.record();
        await f.do(() => f.vault.lock());
        for (let i = 0; i < 10; i++) {
            f.world.now += hour;
            await f.do(() => f.vault.unlock('135790').catch(() => {}));
        }
        await expect(f.do(() => f.vault.unlock(goodPin))).rejects.toMatchObject({ code: 'pin_locked' });
        expect(await f.do(() => f.device.people())).toMatchObject([{ pinLocked: true, leftover: false }]);
        const lost = f.person;
        f.direct();
        f.between(at('POST', '/packages', () => noNetwork));
        await f.join(device?.account);
        const leftover = async () =>
            (await f.do(() => f.device.people())).filter((p) => p.leftover).map((p) => p.id);
        expect(await leftover()).toEqual([lost]);
        await f.reopen({ unlock: true });
        expect(await leftover()).toEqual([lost]);
        f.direct();
        await f.world.pass(10 * minute);
        expect(f.server.records.has(instance)).toBe(true);
        await f.reopen({ unlock: true });
        expect((await f.do(() => f.device.people())).map((p) => p.id)).toEqual([f.person]);
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
    });

    it('take drafts, sent records and changes of lists along, and the old device ends its own work', async () => {
        const f = await withTrees();
        const account = accountOf(f);
        const sent = await f.record({ form: 'visit', xml: visit(oak, '13'), files: { 'a.jpg': 'one' } });
        await f.sync();
        const draft = await f.draft({ form: 'new', files: { 'b.jpg': 'two' } });
        f.world.network = noNetwork;
        f.server.lists = () => 'waiting';
        const waiting = await f.record({ form: 'new', xml: newTree(palm, 'Palm', '3') });
        const old = f.person;
        f.direct();
        f.server.fail = () => 'busy';
        await f.join(account);
        expect(await f.do(() => f.device.people())).toMatchObject(
            expect.arrayContaining([
                expect.objectContaining({ id: old, newer: f.person }),
                expect.objectContaining({ id: f.person, newer: '' }),
            ]),
        );
        expect(await earlier(f)).toEqual([
            {
                id: old,
                name: 'Test Collector',
                siteName: 'Test Organisation',
                account: 'same',
                canOpen: true,
                waiting: 1,
                finishedFrom: expect.any(Number),
                finishedTo: expect.any(Number),
                drafts: 1,
                agreed: false,
            },
        ]);
        await f.do(async () => (await f.device.engine(old)).vault.lock());
        await expect(f.do(() => f.device.bringOver(old, f.person))).rejects.toMatchObject({ code: 'locked' });
        await expect(f.do(() => f.device.openEarlier(old, '999999'))).rejects.toMatchObject({
            code: 'wrong_pin',
        });
        f.world.now += minute;
        await bringOver(f, old);

        expect(await f.states()).toEqual(expect.arrayContaining(['draft', 'waiting', 'sent']));
        expect(f.state).toMatchObject({ unsent: 1, drafts: 1 });
        const rows = async () => (await f.do(() => f.vault.rows.list('list-1'))).find('');
        expect((await rows()).map((r) => r.uuid)).toContain(palm);
        const opened = await f.do(() => f.vault.records.open(draft.id));
        expect(opened).toMatchObject({ xml: expect.stringContaining('Rahima'), title: 'Rahima' });
        const [photo] = await f.do(() => f.vault.files.list(draft.id));
        expect(await (await f.do(() => f.vault.files.blob(photo?.id ?? ''))).text()).toBe('two');
        // Nothing readable is left of the old store, and it is still at work.
        expect((await f.do(() => f.device.people())).find((p) => p.id === old)).toMatchObject({
            name: '',
            leftover: true,
        });
        expect(await earlier(f)).toEqual([]);

        f.server.fail = () => undefined;
        await f.world.pass(10 * minute);
        const [first, second] = [...f.server.devices.values()].map((d) => d.id);
        expect(f.server.records.get(waiting.instance)?.device).toBe(first);
        expect(await summary(f, waiting.id)).toMatchObject({ state: 'sent', reason: '' });
        expect(f.state.unsent).toBe(0);
        await f.reopen({ unlock: true });
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
        // The draft goes under the new device ID, and an edit needs no file that the server has.
        await f.do(() => f.engine.finalise(draft.id));
        await f.record({ form: 'visit', corrects: sent.id });
        await f.world.pass(10 * minute);
        expect(f.server.records.get(draft.instance)?.device).toBe(second);
        expect([...f.server.packages.values()].at(-1)?.payload).toMatchObject({
            device: second,
            replaces: sent.instance,
            files: [],
        });
        // The changes go when the server has dealt with them, as in any store.
        expect((await rows()).map((r) => r.uuid)).toContain(palm);
        for (const r of [sent, waiting]) f.server.review(r.instance, 'received', { lists: 'done' });
        await f.sync();
        expect((await rows()).map((r) => r.uuid)).not.toContain(palm);
    });

    it('hear why a record was refused that the old device handed in, and can send it again', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        f.world.network = noNetwork;
        const { id, instance } = await f.record();
        const old = f.person;
        f.direct();
        f.server.fail = () => 'busy';
        await f.join(account);
        await bringOver(f, old);
        f.server.fail = () => undefined;
        f.server.reject = () => 'not_allowed';
        await f.world.pass(10 * minute);
        expect(await summary(f, id)).toMatchObject({ state: 'attention', reason: 'not_allowed' });
        expect(f.state).toMatchObject({ unsent: 1, attention: 1 });
        f.server.reject = () => undefined;
        await f.do(() => f.engine.retry(id));
        await f.world.pass(minute);
        expect(await summary(f, id)).toMatchObject({ state: 'sent', reason: '' });
        const [, now] = f.server.devices.values();
        expect(f.server.records.get(instance)?.device).toBe(now?.id);
        await f.reopen({ unlock: true });
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
    });

    it.each([
        ['arrived', undefined, { state: 'sent', reason: '' }],
        ['was refused', 'not_allowed' as const, { state: 'attention', reason: 'not_allowed' }],
    ])('hear that a record %s also after they had to join again twice', async (_, refusal, expected) => {
        const f = await Field.ready();
        const account = accountOf(f);
        f.world.network = noNetwork;
        const { id, instance } = await f.record();
        f.direct();
        f.server.fail = () => 'busy';
        for (let i = 0; i < 2; i++) {
            const old = f.person;
            f.world.now += minute;
            await f.join(account);
            await bringOver(f, old);
        }
        expect(await summary(f, id)).toMatchObject({ state: 'waiting' });
        f.server.fail = () => undefined;
        f.server.reject = () => refusal;
        await f.world.pass(10 * minute);
        expect(await summary(f, id)).toMatchObject(expected);
        expect(f.server.records.has(instance)).toBe(!refusal);
        await f.reopen({ unlock: true });
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
    });

    it('hear it as well when the server was set up again in between and knows none of their devices', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        f.world.network = noNetwork;
        const { id, instance } = await f.record();
        f.direct();
        f.server.fail = () => 'busy';
        const joinAgain = async () => {
            f.world.now += minute;
            await f.join(account);
        };
        for (let i = 0; i < 2; i++) {
            const old = f.person;
            await joinAgain();
            await bringOver(f, old);
        }
        // The package waits in the first store, and its record is in the third.
        const third = f.person;
        f.server.restore({ forms: true });
        await f.world.pass(20 * minute);
        await joinAgain();
        await f.world.pass(minute);
        expect(await packagesOf(f)).toHaveLength(1);
        f.server.fail = () => undefined;
        await f.sync();
        expect(f.server.records.has(instance)).toBe(true);
        await bringOver(f, third);
        await f.sync();
        expect(await summary(f, id)).toMatchObject({ state: 'sent', reason: '' });
        expect(f.state).toMatchObject({ unsent: 0, attention: 0 });
        await f.reopen({ unlock: true });
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
    });

    it('take a refused record along, and what a wiped store could not hand in for want of a form', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        f.server.reject = () => 'too_large';
        const refused = await f.record();
        await f.sync();
        const first = f.person;
        await f.join(account);
        await bringOver(f, first);
        expect(await summary(f, refused.id)).toMatchObject({ state: 'attention', reason: 'too_large' });
        await f.reopen({ unlock: true });
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);

        f.server.reject = () => 'unknown_form';
        f.world.network = noNetwork;
        const lost = await f.record();
        f.direct();
        const [, device] = f.server.devices.values();
        f.server.order('c-1', { type: 'wipe' }, device?.id);
        await f.sync();
        const second = f.person;
        expect(f.state).toMatchObject({ locked: true, unsent: 1, attention: 1 });
        f.server.reject = () => undefined;
        await f.join(account);
        await f.world.pass(10 * minute);
        const [, , third] = f.server.devices.values();
        expect(f.server.records.get(lost.instance)?.device).toBe(third?.id);
        await f.reopen({ unlock: true });
        expect((await f.do(() => f.device.people())).map((p) => p.id)).not.toContain(second);
    });

    it('send once more what the server asks for, also when only the old PIN makes that possible', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        const { id, instance } = await f.record();
        await f.sync();
        const old = f.person;
        const [first] = f.server.devices.values();
        await f.do(() => f.vault.lock());
        f.server.records.clear();
        f.server.order('c-1', { type: 'resend', since: 0 }, first?.id);
        await f.sync();
        await f.join(account);
        const reports = () =>
            [...f.server.devices.values()].flatMap((d) => d.checkins.map((c) => c.commands));
        expect(reports().flat()).toEqual([]);
        await bringOver(f, old);
        await f.world.pass(10 * minute);
        expect(reports().flat()).toEqual([{ id: 'c-1', result: 'done' }]);
        expect(f.server.records.has(instance)).toBe(true);
        expect(await summary(f, id)).toMatchObject({ state: 'sent' });
    });

    it('keep only what waits when the server has the old store wiped in that moment', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        const sent = await f.record();
        await f.sync();
        f.server.fail = () => 'busy';
        const waiting = await f.record();
        const old = f.person;
        const [first] = f.server.devices.values();
        await f.join(account);
        f.server.order('c-1', { type: 'wipe', records: 'send' }, first?.id);
        await expect(bringOver(f, old)).rejects.toMatchObject({ code: 'wiped_still_sent' });
        expect(await earlier(f)).toEqual([]);
        expect(await f.do(() => f.vault.records.list('sent', 'final', 'draft'))).toEqual([]);
        f.server.fail = () => undefined;
        await f.world.pass(10 * minute);
        expect([...f.server.records.keys()]).toEqual([sent.instance, waiting.instance]);
        expect(first?.checkins.flatMap((c) => c.commands)).toEqual([{ id: 'c-1', result: 'done' }]);
        await f.reopen({ unlock: true });
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
    });

    it('are told so as well when they have forgotten the old PIN', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        await f.draft();
        const old = f.person;
        const [first] = f.server.devices.values();
        await f.join(account);
        f.server.order('c-1', { type: 'wipe', records: 'send' }, first?.id);
        const bring = () => f.do(() => f.device.bringOver(old, f.person, { withoutPin: true }));
        await expect(bring()).rejects.toMatchObject({ code: 'wiped' });
    });

    it.each([
        ['send', 'wiped_still_sent', 1],
        ['drop', 'wiped', 0],
    ])('are told whether finished records still go: the order was to %s them', async (what, code, n) => {
        const f = await Field.ready();
        const account = accountOf(f);
        f.server.fail = () => 'busy';
        await f.record();
        await f.draft();
        const old = f.person;
        const [first] = f.server.devices.values();
        await f.join(account);
        f.server.order('c-1', { type: 'wipe', records: what }, first?.id);
        const bring = () => f.do(() => f.device.bringOver(old, f.person, { withoutPin: true }));
        await expect(bring()).rejects.toMatchObject({ code });
        f.server.fail = () => undefined;
        await f.world.pass(10 * minute);
        expect(f.server.records.size).toBe(n);
    });

    it('bring nothing over from a store that the server has locked in that moment, until it is open again', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        f.server.fail = () => 'busy';
        await f.record();
        const old = f.engine;
        const [first] = f.server.devices.values();
        await f.join(account);
        f.server.order('c-1', { type: 'lock' }, first?.id);
        await expect(bringOver(f, old.vault.person)).rejects.toMatchObject({ code: 'locked' });
        expect(await f.states()).toEqual([]);
        // Not even a note was made there that the record is somewhere else now.
        const outbox = () => old.vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll());
        expect(await f.do(outbox)).toMatchObject([{ state: 'waiting', recordIn: '' }]);
        await bringOver(f, old.vault.person);
        expect(await f.states()).toEqual(['waiting']);
        expect(await f.do(outbox)).toMatchObject([{ state: 'waiting', recordIn: f.person }]);
    });

    it('wait for the last orders of the server for ten seconds, and not longer', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        f.server.fail = () => 'busy';
        await f.record();
        await f.draft();
        const old = f.person;
        await f.join(account);
        f.world.network = (_tab, _url, init) => f.world.silence(init);
        const start = f.world.now;
        await f.do(async () => {
            await f.device.openEarlier(old, goodPin);
            await f.device.bringOver(old, f.person);
        });
        expect(f.world.now - start).toBeLessThan(11_000);
        expect((await f.states()).toSorted()).toEqual(['draft', 'waiting']);
    });

    it('leave an empty store behind without a word', async () => {
        const f = await Field.ready();
        await f.join(accountOf(f));
        expect(await earlier(f)).toEqual([]);
        await f.reopen({ unlock: true });
        expect((await f.do(() => f.device.people())).map((p) => p.id)).toEqual([f.person]);
    });
});

describe('a device that the server does not know any more', () => {
    it('hands its records over by itself once the same person has joined again', async () => {
        const f = await Field.ready();
        const [device] = f.server.devices.values();
        f.world.network = noNetwork;
        const old = [await f.record({ files: { 'a.jpg': 'photo' } }), await f.record()];
        const before = f.engine;
        f.direct();
        f.server.restore({ forms: true });
        await f.sync();
        expect(f.state).toMatchObject({ error: 'unknown_device', refused: 'unknown_device', unsent: 2 });
        await f.join(device?.account);
        await f.world.pass(5 * minute);
        await f.sync();
        for (const r of old) expect(f.server.records.get(r.instance)?.device).not.toBe(device?.id);
        expect(f.server.records.get(old[0]?.instance ?? '')?.files[0]?.bytes.toString()).toBe('photo');
        expect(f.server.stored.length).toBe(2);
        expect([before.state.unsent, f.state.unsent]).toEqual([0, 0]);
    });

    it('does not hand anything over by itself to another person, nor to another server', async () => {
        const f = await Field.ready();
        const [device] = f.server.devices.values();
        f.world.network = noNetwork;
        await f.record();
        const before = f.engine;
        f.direct();
        f.server.restore({ forms: true });
        await f.join('11111111-1111-4111-8111-111111111111');
        await f.world.pass(5 * minute);
        // The same person has joined another office with this device, where they have the same ID.
        const other = await FakeServer.start(f.world, 'https://other.example.org');
        f.between((next) => async (tab, url, init) => {
            if (!url.startsWith(other.url)) return next(tab, url, init);
            const body = Buffer.from((init.body as Uint8Array | null) ?? []);
            return respond(await other.handle(init.method ?? 'GET', url, new Headers(init.headers), body));
        });
        const link = readLink(other.link(other.newCode(device?.account)));
        await f.do(async () => f.device.createVault((await f.device.enrol(link)).id, goodPin));
        await f.world.pass(5 * minute);
        expect(before.state.unsent).toBe(1);
        expect([f.server.records.size, other.records.size]).toEqual([0, 0]);
    });

    it('hands over each record once although the app is closed at any step', async () => {
        for (let step = 1; ; step += 11) {
            const f = await Field.ready();
            const [device] = f.server.devices.values();
            f.world.network = noNetwork;
            const old = [await f.record({ files: { 'a.jpg': 'photo' } }), await f.record()];
            f.direct();
            f.server.restore({ forms: true });
            await f.sync();
            let left = 0;
            f.tab.killer = () => left > 0 && --left === 0;
            const code = f.server.newCode(device?.account);
            void f.tab.run(async () => {
                const { id } = await f.device.enrol(readLink(f.server.link(code)));
                left = step;
                await f.device.createVault(id, goodPin);
            });
            await f.world.pass(20_000);
            const alive = !f.tab.dead;
            f.tab.kill();
            f.tab = f.world.tab();
            f.device = f.open(f.tab);
            await f.do(() => f.device.start());
            const [begun] = await f.do(() => f.device.unfinished());
            if (begun) await f.do(() => f.device.createVault(begun.id, goodPin));
            await f.world.pass(5 * minute);
            expect(f.server.stored.sort()).toEqual(old.map((r) => r.instance).sort());
            f.tab.kill();
            if (alive) {
                expect(step).toBeGreaterThan(20);
                return;
            }
        }
    }, 120_000);

    it('brings sent records along, which may be lost, and an edit then takes every file with it', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        const sent = await f.record({ files: { 'a.jpg': 'one' } });
        await f.sync();
        f.world.network = noNetwork;
        const waiting = await f.record();
        const refusedLater = await f.record();
        const old = f.person;
        f.direct();
        f.server.restore({ forms: true });
        await f.sync();
        f.server.reject = (m) => (m.instance === refusedLater.instance ? 'cannot_open' : undefined);
        await f.join(account);
        await f.world.pass(minute);
        expect(f.server.records.has(waiting.instance)).toBe(true);
        expect(await earlier(f)).toMatchObject([{ account: 'same', canOpen: true, waiting: 0, drafts: 0 }]);
        // The order to send everything again came before she had given the old PIN.
        f.server.order('c-1', { type: 'resend', since: 0 });
        await f.sync();
        expect(f.server.records.has(sent.instance)).toBe(false);
        await bringOver(f, old);
        await f.world.pass(minute);
        expect(f.server.records.get(sent.instance)?.files[0]?.bytes.toString()).toBe('one');
        await f.sync();
        expect(await summary(f, sent.id)).toMatchObject({ state: 'sent', gone: false, mayCorrect: true });
        expect(await summary(f, waiting.id)).toMatchObject({
            state: 'sent',
            gone: false,
            review: 'received',
        });
        expect(await summary(f, refusedLater.id)).toMatchObject({
            state: 'attention',
            reason: 'cannot_open',
        });
        expect(f.state).toMatchObject({ unsent: 1, attention: 1 });
        // The office asks for everything that this device still has.
        f.server.reject = () => undefined;
        f.server.order('c-2', { type: 'resend', since: 0 });
        await f.sync();
        await f.sync();
        // For the same package the server has only its old answer.
        expect((await summary(f, refusedLater.id)).state).toBe('attention');
        await f.do(() => f.engine.retry(refusedLater.id));
        await f.world.pass(minute);
        expect(f.server.records.size).toBe(3);
        await f.reopen({ unlock: true });
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
    });

    it('is told so when its store is brought over, and then what it had sent goes once more', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        const { instance } = await f.record();
        await f.sync();
        const old = f.person;
        // The old store has not asked for anything since.
        f.server.restore({ forms: true });
        await f.join(account);
        await bringOver(f, old);
        await f.world.pass(minute);
        expect(f.server.records.has(instance)).toBe(true);
    });

    it('sends the sealed bytes it has under its new ID, also of records that only a key holder reads', async () => {
        const f = await Field.ready((s) => {
            s.addForm('secret', { encryption: { mode: 'e2ee', recipients: [s.recipient] } });
        });
        await f.accept('secret');
        const account = accountOf(f);
        const sent = await f.record({ form: 'secret', files: { 'a.jpg': 'one' } });
        await f.sync();
        f.world.network = noNetwork;
        const waiting = await f.record({ form: 'secret' });
        const old = f.person;
        const before = [...f.server.packages.values()].map((p) => p.payload.content);
        f.direct();
        f.server.restore({ forms: true });
        await f.sync();
        await f.join(account);
        await bringOver(f, old);
        await f.world.pass(minute);
        // The keys were accepted for this account, not for one store of it.
        expect((await f.do(() => f.vault.library.form('secret')))?.sealingQuestion).toBe('');
        // What the server had lost goes once more by itself, with the very same sealed content.
        expect([...f.server.records.keys()].sort()).toEqual([sent.instance, waiting.instance].sort());
        // What the server has received since then does not.
        const packages = [...f.server.packages.values()].map((p) => p.payload.instance);
        expect(packages.sort()).toEqual([sent.instance, waiting.instance].sort());
        const again = [...f.server.packages.values()].find((p) => p.payload.instance === sent.instance);
        expect(again?.payload.content).toEqual(before[0]);
        expect((await f.do(() => f.vault.records.list('sent'))).length).toBe(2);
    });

    it('goes on with a draft of an earlier version of the form', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        const draft = await f.draft();
        f.server.addForm('form-1', { version_id: 'form-1-v2', version: '2' }, '<h:html>the second</h:html>');
        await f.sync();
        const old = f.person;
        f.server.restore({ forms: true });
        await f.sync();
        await f.join(account);
        await bringOver(f, old);
        await f.sync();
        const { library } = f.vault;
        expect(await f.do(() => library.xform('form-1-v1'))).toBe('<h:html>made up</h:html>');
        expect((await f.do(() => library.form('form-1')))?.ready).toBe('form-1-v2');
        await f.do(() => f.engine.finalise(draft.id));
        await f.world.pass(minute);
        expect(f.server.records.has(draft.instance)).toBe(true);
    });

    it('lets the old store be opened when only its new ID has had news for a month', async () => {
        const f = await Field.ready();
        const account = accountOf(f);
        const draft = await f.draft();
        f.server.restore({ forms: true });
        await f.sync();
        const old = f.person;
        f.world.now += 40 * day;
        await f.reopen({ unlock: false });
        await expect(f.do(() => f.device.openEarlier(old, goodPin))).rejects.toMatchObject({
            code: 'offline_too_long',
        });
        await f.join(account);
        await bringOver(f, old);
        expect((await summary(f, draft.id)).state).toBe('draft');
    });
});

describe('a server that has lost the account as well', () => {
    /** The office makes the account again, and the person connects with a new code. */
    async function lost(o: { forms: boolean } = { forms: true }) {
        const f = await Field.ready();
        const sent = await f.record({ files: { 'a.jpg': 'one' } });
        await f.sync();
        const draft = await f.draft();
        f.world.network = noNetwork;
        const waiting = await f.record({ files: { 'b.jpg': 'two' } });
        const old = f.person;
        const finished = f.world.now;
        f.direct();
        f.server.restore(o);
        await f.sync();
        return { f, old, sent, draft, waiting, finished };
    }

    it('asks whose the earlier store is, and moves nothing without a yes', async () => {
        const { f, old, finished } = await lost();
        await f.join();
        await f.world.pass(minute);
        expect(f.server.records.size).toBe(0);
        expect(await earlier(f)).toMatchObject([
            {
                id: old,
                name: 'Test Collector',
                account: 'other',
                canOpen: true,
                waiting: 1,
                finishedFrom: finished,
                finishedTo: finished,
                drafts: 1,
                agreed: false,
            },
        ]);
        await f.do(() => f.device.openEarlier(old, goodPin));
        await f.do(() => f.device.notSame(old, f.person));
        expect(await earlier(f)).toEqual([]);
        await expect(f.do(() => f.device.bringOver(old, f.person))).rejects.toMatchObject({
            code: 'not_found',
        });
        const { vault } = await f.do(() => f.device.engine(old));
        expect(vault.unlocked).toBe(false);
        await f.reopen({ unlock: true });
        await f.world.pass(minute);
        expect(await earlier(f)).toEqual([]);
        expect(f.server.records.size).toBe(0);
        // Whoever connects next is asked again.
        await f.join();
        expect(await earlier(f)).toMatchObject([{ id: old }]);
    });

    it('takes everything over after a yes with the old PIN', async () => {
        const { f, old, sent, draft, waiting } = await lost();
        await f.join();
        await bringOver(f, old);
        await f.world.pass(minute);
        const [device] = f.server.devices.values();
        expect(f.server.records.get(waiting.instance)).toMatchObject({ device: device?.id });
        expect(await summary(f, waiting.id)).toMatchObject({ state: 'sent' });
        // The server had lost it, so it went once more.
        expect(f.server.records.get(sent.instance)).toMatchObject({ device: device?.id });
        await f.sync();
        expect(await summary(f, sent.id)).toMatchObject({ state: 'sent', gone: false });
        await f.do(() => f.engine.finalise(draft.id));
        await f.world.pass(minute);
        expect(f.server.records.has(draft.instance)).toBe(true);
        expect((await f.do(() => f.device.people())).map((p) => p.id)).toEqual([f.person]);
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
    });

    it('takes only finished records over when the PIN is forgotten, and the rest when it is found', async () => {
        const { f, old, draft, waiting } = await lost();
        await f.join();
        await f.do(() => f.device.bringOver(old, f.person, { withoutPin: true }));
        await f.world.pass(minute);
        expect(f.server.records.get(waiting.instance)?.files[0]?.bytes.toString()).toBe('two');
        expect(f.state).toMatchObject({ unsent: 0, drafts: 0 });
        expect(await earlier(f)).toMatchObject([{ id: old, agreed: true, waiting: 0, drafts: 1 }]);
        await f.reopen({ unlock: true });
        await bringOver(f, old);
        await f.world.pass(minute);
        expect(await summary(f, waiting.id)).toMatchObject({ state: 'sent' });
        expect((await summary(f, draft.id)).state).toBe('draft');
        expect(await earlier(f)).toEqual([]);
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
    });

    it('takes over what a wiped store still holds', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const { instance } = await f.record();
        f.direct();
        f.server.fail = () => 'busy';
        f.server.order('c-1', { type: 'wipe' });
        await f.sync();
        const old = f.person;
        f.server.fail = () => undefined;
        f.server.restore({ forms: true });
        await f.sync();
        await f.join();
        expect(await earlier(f)).toMatchObject([
            { id: old, name: '', canOpen: false, waiting: 1, drafts: 0 },
        ]);
        await f.do(() => f.device.bringOver(old, f.person, { withoutPin: true }));
        await f.world.pass(minute);
        expect(f.server.records.has(instance)).toBe(true);
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
    });

    it('keeps the answer about the keys of a form, which the person gave under the old account', async () => {
        const f = await Field.ready((s) => {
            s.addForm('secret', { encryption: { mode: 'e2ee', recipients: [s.recipient] } });
        });
        await f.accept('secret');
        const { instance } = await f.draft({ form: 'secret' });
        const old = f.person;
        f.server.restore({ forms: true });
        await f.sync();
        await f.join();
        const question = async () => (await f.do(() => f.vault.library.form('secret')))?.sealingQuestion;
        expect(await question()).toBe('first');
        await bringOver(f, old);
        expect(await question()).toBe('');
        const [draft] = await f.do(() => f.vault.records.list('draft'));
        expect(draft?.instance).toBe(instance);
        await f.do(() => f.engine.finalise(draft?.id ?? ''));
    });

    it('is not a reason to offer the store of a neighbour whose device the server knows', async () => {
        const f = await Field.ready();
        await f.draft();
        await f.join();
        expect(await earlier(f)).toEqual([]);
        const [first] = await f.do(() => f.device.people());
        await expect(
            f.do(() => f.device.bringOver(first?.id ?? '', f.person, { withoutPin: true })),
        ).rejects.toMatchObject({ code: 'not_found' });
    });

    it('leaves a draft that is open in another tab, and brings it later', async () => {
        const { f, old, draft, waiting } = await lost();
        const tab = f.world.tab();
        const device = f.open(tab);
        await tab.do(() => device.start());
        const other = await tab.do(() => device.engine(old));
        await tab.do(() => other.vault.unlock(goodPin));
        const release = await tab.do(() => other.vault.records.hold(draft.id));
        await f.join();
        await f.do(() => f.device.openEarlier(old, goodPin));
        await expect(f.do(() => f.device.bringOver(old, f.person))).rejects.toMatchObject({
            code: 'open_elsewhere',
        });
        expect(await earlier(f)).toMatchObject([{ id: old, agreed: true, drafts: 1 }]);
        await f.world.pass(minute);
        expect(await summary(f, waiting.id)).toMatchObject({ state: 'sent' });
        release();
        await f.do(() => f.device.bringOver(old, f.person));
        expect((await summary(f, draft.id)).state).toBe('draft');
        await f.world.quiet();
        // The other tab has let go of the old store, and knows the new one.
        expect((await tab.do(() => device.people())).map((p) => p.id)).toEqual([f.person]);
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
    });
});

describe('bringing a store over', () => {
    it.each(['knows', 'has lost'])(
        'loses and doubles nothing although the app is closed at any step, when the server %s the old device',
        async (what) => {
            for (let step = 1; ; step += Number(process.env.STEP ?? 23)) {
                const f = await Field.ready((s) => {
                    s.addForm('form-1');
                    s.addForm('secret', { encryption: { mode: 'e2ee', recipients: [s.recipient] } });
                });
                await f.accept('secret');
                const account = accountOf(f);
                const sent = await f.record({ files: { 'a.jpg': 'one' } });
                const secret = await f.record({ form: 'secret' });
                await f.sync();
                f.server.reject = () => 'too_large';
                const refused = await f.record();
                await f.sync();
                const draft = await f.draft({ files: { 'c.jpg': 'three' } });
                f.world.network = noNetwork;
                const waiting = await f.record({ files: { 'b.jpg': 'two' } });
                const old = f.person;
                f.direct();
                f.server.reject = () => undefined;
                if (what === 'has lost') {
                    f.server.restore({ forms: true });
                    f.server.stored.splice(0);
                } else f.server.fail = () => 'busy';
                await f.sync();
                await f.join(what === 'has lost' ? undefined : account);
                const { person } = f;
                await f.do(() => f.device.openEarlier(old, goodPin));
                let left = step;
                f.tab.killer = () => --left === 0;
                void f.tab.run(() => f.device.bringOver(old, person)).catch(() => {});
                await f.world.pass(20_000);
                const alive = !f.tab.dead;
                await f.reopen({ unlock: true });
                f.server.fail = () => undefined;
                // As the screen would: whatever is left is asked for once more.
                for (const { id } of await earlier(f)) await bringOver(f, id);
                await f.world.pass(5 * minute);
                expect(f.server.stored.toSorted()).toEqual(
                    [sent, secret, waiting].map((r) => r.instance).toSorted(),
                );
                const all = await f.do(() => f.vault.records.list('draft', 'final', 'sent'));
                expect([step, new Map(all.map((r) => [r.id, r.state]))]).toEqual([
                    step,
                    new Map([
                        [sent.id, 'sent'],
                        [secret.id, 'sent'],
                        [refused.id, 'attention'],
                        [draft.id, 'draft'],
                        [waiting.id, 'sent'],
                    ]),
                ]);
                const files = await f.do(async () => {
                    const lists = [sent, waiting, draft].map((r) => f.vault.files.list(r.id));
                    const flat = (await Promise.all(lists)).flat();
                    return Promise.all(flat.map(async (x) => (await f.vault.files.blob(x.id)).text()));
                });
                expect(files).toEqual(['one', 'two', 'three']);
                const newest = [...f.server.devices.values()].at(-1);
                f.server.order('c-1', { type: 'resend', since: 0 }, newest?.id);
                await f.do(async () => {
                    await f.engine.finalise(draft.id);
                    await f.engine.retry(refused.id);
                });
                await f.sync();
                await f.sync();
                await f.reopen({ unlock: true });
                await f.world.pass(minute);
                expect(f.server.records.size).toBe(5);
                expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
                f.tab.kill();
                if (alive) {
                    expect(step).toBeGreaterThan(60);
                    return;
                }
            }
        },
        240_000,
    );
});

describe('a record of a form that the server does not know', () => {
    /** A record that was refused, on a device that has joined the restored server again. */
    async function refused() {
        const f = await Field.ready();
        const account = accountOf(f);
        f.world.network = noNetwork;
        const { id, instance } = await f.record({ files: { 'a.jpg': 'photo' } });
        const old = f.person;
        f.direct();
        f.server.restore({ forms: false });
        await f.sync();
        await f.join(account);
        await f.world.pass(minute);
        return { f, old, id, instance };
    }

    it('is kept, and goes by itself when the form is back in its project', async () => {
        const { f, old, id, instance } = await refused();
        expect(f.state).toMatchObject({ unsent: 1, attention: 1 });
        await bringOver(f, old);
        expect(await summary(f, id)).toMatchObject({ state: 'attention', reason: 'unknown_form' });
        // Neither another version nor another project is the same form.
        f.server.addForm('other', { version: '1' });
        f.server.addForm('elsewhere', { project: 'project-2' });
        await f.sync();
        expect((await summary(f, id)).state).toBe('attention');
        f.server.addForm('form-9', { version_id: 'form-9-v1' });
        await f.sync();
        await f.world.pass(minute);
        const [device] = f.server.devices.values();
        expect(f.server.records.get(instance)).toMatchObject({ form: 'form-9', device: device?.id });
        expect(await summary(f, id)).toMatchObject({ state: 'sent', form: 'form-9', version: 'form-9-v1' });
        expect(f.server.records.get(instance)?.files[0]?.bytes.toString()).toBe('photo');
    });

    it('goes as the form that the person chooses when the project was made again too', async () => {
        const { f, id, instance } = await refused();
        expect(await f.do(() => f.engine.formChoices(id))).toEqual([]);
        f.server.put('project', 'project-7', { name: 'Health', description: '', colour: '' });
        f.server.addForm('form-7', { project: 'project-7', version_id: 'form-7-v1' });
        f.server.addForm('form-8', { project: 'project-8', version: '1' });
        await f.sync();
        const choices = await f.do(() => f.engine.formChoices(id));
        expect(choices).toEqual([
            {
                form: 'form-7',
                name: 'Household visit',
                version: '2026122601',
                project: 'project-7',
                projectName: 'Health',
            },
        ]);
        await expect(f.do(() => f.engine.sendAs(id, 'form-8'))).rejects.toMatchObject({ code: 'not_found' });
        await f.do(() => f.engine.sendAs(id, 'form-7'));
        await f.world.pass(minute);
        expect(f.server.records.get(instance)?.form).toBe('form-7');
        expect(await packagesOf(f)).toEqual([]);
    });

    it('is tried once for each version, not for ever', async () => {
        const { f } = await refused();
        f.server.addForm('form-9', { version_id: 'form-9-v1' });
        f.server.reject = () => 'unknown_form';
        await f.sync();
        await f.sync();
        const before = f.server.packages.size;
        await f.sync();
        await f.sync();
        expect(f.server.packages.size).toBe(before);
        expect(f.state.attention).toBe(1);
        f.server.reject = () => undefined;
        f.server.addForm('form-9', { version_id: 'form-9-v1b' });
        await f.sync();
        await f.world.pass(minute);
        expect(f.state).toMatchObject({ attention: 0, unsent: 0 });
    });
});

describe('a record of a person who has no role in its project', () => {
    const project = { name: 'Health', description: '', colour: '' };

    /** The server was restored, knows the person again, and nobody has given the role yet. */
    async function barred() {
        const f = await Field.ready();
        const account = accountOf(f);
        f.world.network = noNetwork;
        const { id, instance } = await f.record({ files: { 'a.jpg': 'photo' } });
        const old = f.person;
        f.direct();
        f.server.restore({ forms: true });
        f.server.reject = () => 'not_allowed';
        await f.sync();
        await f.join(account);
        await bringOver(f, old);
        await f.world.pass(minute);
        return { f, id, instance };
    }

    it('is kept, and goes by itself when the project is in what the device pulls again', async () => {
        const { f, id, instance } = await barred();
        expect(await summary(f, id)).toMatchObject({ state: 'attention', reason: 'not_allowed' });
        // A role in another project changes nothing.
        f.server.reject = () => undefined;
        f.server.put('project', 'project-2', project);
        await f.sync();
        await f.world.pass(minute);
        expect((await summary(f, id)).state).toBe('attention');
        f.server.put('project', 'project-1', project);
        await f.sync();
        await f.world.pass(minute);
        const [device] = f.server.devices.values();
        expect(f.server.records.get(instance)).toMatchObject({ form: 'form-1', device: device?.id });
        expect(f.server.records.get(instance)?.files[0]?.bytes.toString()).toBe('photo');
        expect(await summary(f, id)).toMatchObject({ state: 'sent', reason: '' });
    });

    it('leaves nothing behind when the person sends it again while the app does', async () => {
        const { f, id } = await barred();
        const ids = [id];
        for (let i = 0; i < 3; i++) ids.push((await f.record({ files: { 'a.jpg': 'photo' } })).id);
        await f.sync();
        expect(f.state.attention).toBe(4);
        f.server.reject = () => undefined;
        f.server.put('project', 'project-1', project);
        // The app has read its list of refused records and begins with the first.
        const { vault } = f;
        const openForm = vault.openForm.bind(vault);
        vi.spyOn(vault, 'openForm').mockImplementationOnce(async (about) => {
            for (const again of ids) await f.engine.retry(again);
            return openForm(about);
        });
        await f.sync();
        await f.world.pass(minute);
        expect(await f.states()).toEqual(['sent', 'sent', 'sent', 'sent']);
        expect(await packagesOf(f)).toEqual([]);
        expect(f.state).toMatchObject({ unsent: 0, attention: 0, error: null });
        expect(f.server.stored).toHaveLength(4);
    });

    it('is tried once each time the project comes, not for ever', async () => {
        const { f } = await barred();
        const before = f.server.packages.size;
        f.server.put('project', 'project-1', project);
        for (let i = 0; i < 5; i++) await f.sync();
        expect(f.server.packages.size).toBe(before + 1);
        expect(f.state.attention).toBe(1);
        f.server.delete('project', 'project-1');
        await f.sync();
        f.server.reject = () => undefined;
        await f.sync();
        expect(f.state.attention).toBe(1);
        f.server.put('project', 'project-1', project);
        await f.sync();
        await f.world.pass(minute);
        expect(f.state).toMatchObject({ attention: 0, unsent: 0 });
    });
});
