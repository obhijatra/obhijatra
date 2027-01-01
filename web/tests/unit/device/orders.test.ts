// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it, vi } from 'vitest';
import { DeviceError } from '@/device';
import { getMeta } from '@/device/vault/context';
import { vaultName } from '@/device/vault/schema';
import { Field, answer, at, noNetwork } from './field';
import type { FakeServer } from './server';
import { goodPin } from './shared/place';

const minute = 60_000;
const hour = 60 * minute;

const results = (s: FakeServer) =>
    [...s.devices.values()]
        .flatMap((d) => d.checkins)
        .flatMap((c) => c.commands as { id: string; result: string }[]);

const databases = async () => (await indexedDB.databases()).map((d) => d.name).sort();

describe('orders from the server', () => {
    it('lock: closes the store in every tab, once, and the PIN opens it again', async () => {
        const f = await Field.ready();
        const second = f.world.tab();
        const device = f.open(second);
        await second.do(() => device.start());
        const other = await second.do(() => device.engine(f.person));
        await second.do(() => other.vault.unlock(goodPin));
        f.server.order('c-1', { type: 'lock' });
        await f.sync();
        expect([f.vault.unlocked, other.vault.unlocked]).toEqual([false, false]);
        await f.sync();
        expect(results(f.server)).toEqual([{ id: 'c-1', result: 'done' }]);
        await f.do(() => f.vault.unlock(goodPin));
        await f.world.pass(minute);
        expect(f.vault.unlocked).toBe(true);
        // The same order again, because the server did not hear that it was carried out.
        f.server.order('c-1', { type: 'lock' });
        await f.sync();
        expect(f.vault.unlocked).toBe(true);
    });

    it('lock: is reported by an app that is locked already, and the PIN opens it', async () => {
        const f = await Field.ready();
        await f.reopen({ unlock: false });
        await f.world.pass(minute);
        f.server.order('c-1', { type: 'lock' });
        await f.sync();
        expect(results(f.server)).toEqual([{ id: 'c-1', result: 'done' }]);
        await f.do(() => f.vault.unlock(goodPin));
        await f.world.pass(minute);
        expect(f.vault.unlocked).toBe(true);
    });

    it('resend: waits for the PIN when records have to be sealed again, and only then', async () => {
        const f = await Field.ready();
        const { instance } = await f.record();
        await f.sync();
        await f.reopen({ unlock: false });
        await f.world.pass(minute);
        f.server.records.clear();
        f.server.order('c-1', { type: 'resend', since: 0 });
        await f.sync();
        await f.sync();
        expect(results(f.server)).toEqual([]);
        expect(f.server.records.size).toBe(0);
        // Another order does not wait for this one.
        f.server.order('c-2', { type: 'lock' });
        await f.sync();
        await f.do(() => f.vault.unlock(goodPin));
        await f.world.pass(minute);
        expect(results(f.server).map((r) => r.id)).toEqual(['c-2', 'c-1']);
        expect(f.server.records.has(instance)).toBe(true);
    });

    it('resend: sends the same bytes of an end-to-end encrypted record, also while locked', async () => {
        const f = await Field.ready((s) => {
            s.addForm('secret', { encryption: { mode: 'e2ee', recipients: [s.recipient] } });
        });
        await f.accept('secret');
        const { instance } = await f.record({ form: 'secret', files: { 'a.jpg': 'photo' } });
        await f.sync();
        await f.reopen({ unlock: false });
        await f.world.pass(minute);
        const [id] = f.server.packages.keys();
        f.server.records.clear();
        f.server.packages.clear();
        f.server.order('c-1', { type: 'resend', since: 0 });
        await f.sync();
        await f.sync();
        expect(results(f.server)).toEqual([{ id: 'c-1', result: 'done' }]);
        expect([...f.server.packages.keys()]).toEqual([id]);
        const read = await f.server.openFor(id as string, f.server.identity);
        expect([read.instance, read.files[0]?.bytes.toString()]).toEqual([instance, 'photo']);
        // Once its time here is over, the bytes go too.
        f.world.now += 31 * 24 * hour;
        await f.reopen({ unlock: false });
        await f.sync();
        const left = await f.do(() =>
            f.vault.db.read(['records', 'kept', 'sealed'], async (tx) => [
                await tx.objectStore('records').count(),
                await tx.objectStore('kept').count(),
                await tx.objectStore('sealed').count(),
            ]),
        );
        expect(left).toEqual([0, 0, 0]);
    });

    it('resend: sends what was finished since then again, and the server recognises it', async () => {
        const f = await Field.ready();
        const a = await f.record({ files: { 'a.jpg': 'a' } });
        await f.world.pass(minute);
        const since = f.world.now;
        await f.world.pass(minute);
        const b = await f.record();
        await f.sync();
        expect(f.server.packages.size).toBe(2);
        f.server.order('c-1', { type: 'resend', since });
        await f.sync();
        await f.sync();
        expect(f.server.packages.size).toBe(3);
        expect(await f.states()).toEqual(['sent', 'sent']);
        expect(results(f.server)).toEqual([{ id: 'c-1', result: 'done' }]);
        // After a server was restored from an old backup.
        f.server.records.clear();
        f.server.order('c-2', { type: 'resend', since: 0 });
        await f.sync();
        await f.sync();
        expect([...f.server.records.keys()].sort()).toEqual([a.instance, b.instance].sort());
        f.server.order('c-3', { type: 'resend', since: f.world.now + 1 });
        await f.sync();
        await f.sync();
        expect(f.server.packages.size).toBe(5);
        expect(results(f.server).map((x) => x.result)).toEqual(['done', 'done', 'done']);
    });

    it.each([
        ['weeks behind', 40 * 24 * hour],
        ['days ahead', -3 * 24 * hour],
    ])('resend: sends what is asked for from a device whose clock is %s', async (_how, ahead) => {
        const f = await Field.ready();
        f.server.ahead = ahead;
        await f.sync();
        const lost = await f.record();
        await f.sync();
        await f.world.pass(hour);
        await f.reopen({ unlock: true });
        f.server.records.clear();
        // By the server's clock the record was finished an hour ago.
        f.server.order('c-1', { type: 'resend', since: f.world.now + ahead - 2 * hour });
        await f.sync();
        await f.sync();
        expect(f.server.records.has(lost.instance)).toBe(true);
        expect(results(f.server)).toEqual([{ id: 'c-1', result: 'done' }]);
    });

    it('resend: leaves nothing out whose time cannot be right', async () => {
        const f = await Field.ready();
        const right = f.world.now;
        // The battery was empty, and the clock began again in another year.
        f.world.setBack(3 * 365 * 24 * hour);
        const early = await f.record();
        f.world.now = right + 365 * 24 * hour;
        const late = await f.record();
        await f.sync();
        f.world.now = right + hour;
        await f.reopen({ unlock: true });
        f.server.records.clear();
        f.server.order('c-1', { type: 'resend', since: right });
        await f.sync();
        await f.sync();
        expect([...f.server.records.keys()].sort()).toEqual([early.instance, late.instance].sort());
    });

    it('resend: lets a package that is still here go again, also one the server had refused', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1');
            const { recipient } = s;
            s.addForm('secret', { encryption: { mode: 'e2ee', recipients: [recipient] } });
        });
        await f.accept('secret');
        const sent = await f.record({ form: 'secret' });
        await f.sync();
        expect(f.server.packages.size).toBe(1);
        f.server.reject = () => 'not_allowed';
        const refused = await f.record();
        await f.sync();
        expect(f.state.attention).toBe(1);
        const [id] = [...f.server.packages.keys()].slice(1);
        // The administrator puts the right back. The server makes up its mind about the package again.
        f.server.reject = () => undefined;
        f.server.packages.delete(id as string);
        f.server.order('c-1', { type: 'resend', since: 0 });
        await f.sync();
        await f.sync();
        expect(f.server.records.has(refused.instance)).toBe(true);
        // The same package, and none for the end-to-end record: sealed again it would be another one.
        expect([...f.server.packages.keys()][1]).toBe(id);
        expect(f.server.packages.size).toBe(2);
        expect(f.server.records.has(sent.instance)).toBe(true);
    });

    it('anything else: says that it does not know it', async () => {
        const f = await Field.ready();
        f.server.order('c-1', { type: 'dance' });
        await f.sync();
        await f.sync();
        expect(results(f.server)).toEqual([{ id: 'c-1', result: 'unknown' }]);
        expect(await f.do(() => f.vault.library.all('command'))).toEqual([]);
    });
});

describe('wiping', () => {
    it('makes everything unreadable, keeps unsent records sealed, sends them, and then goes', async () => {
        const f = await Field.ready();
        await f.draft({ files: { 'a.jpg': 'a' } });
        await f.record();
        const deleted = await f.record();
        await f.sync();
        await f.do(() => f.vault.records.forget([deleted.id]));
        const unsent = await (async () => {
            f.world.network = noNetwork;
            return f.record({ files: { 'b.jpg': 'the last photo' } });
        })();
        f.direct();
        f.server.order('c-1', { type: 'wipe', records: 'send' });
        // Contents go before news, but the file does not get through while the order is carried out.
        f.between(
            (next) => (tab, url, init) =>
                init.method === 'PATCH' ? noNetwork(tab, url, init) : next(tab, url, init),
        );
        await f.sync();
        expect(f.vault.unlocked).toBe(false);
        const [person] = await f.do(() => f.device.people());
        expect(person).toMatchObject({ name: '', leftover: true });
        const left = await f.do(() =>
            f.vault.db.read(
                ['objects', 'versions', 'files', 'chunks', 'records', 'bodies', 'past', 'outbox'],
                async (tx) => {
                    const counts: Record<string, number> = {};
                    for (const s of tx.objectStoreNames)
                        counts[s] = await tx.objectStore(s as 'files').count();
                    return counts;
                },
            ),
        );
        expect(left).toEqual({
            objects: 0,
            versions: 0,
            files: 0,
            chunks: 0,
            records: 0,
            bodies: 0,
            past: 0,
            outbox: 1,
        });
        const row = await f.do(() => f.vault.personRow());
        expect([row.factor, row.wrapping, row.names.length]).toEqual([null, null, 0]);
        await expect(f.do(() => f.vault.unlock(goodPin))).rejects.toMatchObject({ code: 'not_found' });
        await expect(f.do(() => f.device.remove(f.person))).rejects.toMatchObject({ code: 'unsent_records' });

        f.direct();
        await f.world.pass(12 * minute);
        expect(f.server.records.get(unsent.instance)?.files[0]?.bytes.toString()).toBe('the last photo');
        expect(results(f.server)).toEqual([{ id: 'c-1', result: 'done' }]);
        expect(await f.do(() => f.device.people())).toEqual([]);
        expect(await databases()).toEqual(['obhijatra']);
    });

    it('is done although the store is locked', async () => {
        const f = await Field.ready();
        await f.draft();
        await f.reopen({ unlock: false });
        await f.world.pass(minute);
        f.server.order('c-1', { type: 'wipe' });
        await f.world.pass(hour);
        f.tab.act('shown');
        await f.world.pass(minute);
        expect(await f.do(() => f.device.people())).toEqual([]);
        expect(results(f.server)).toEqual([{ id: 'c-1', result: 'done' }]);
    });

    it('takes the finished records too when the order says so, and the keys once that was heard', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        await f.record();
        f.direct();
        f.server.revoke('device_revoked', true);
        f.server.order('c-1', { type: 'wipe', records: 'drop' });
        let heard = false;
        f.between(
            at(
                'POST',
                '/checkin',
                (next) =>
                    (...a) =>
                        (heard ? next : noNetwork)(...a),
            ),
        );
        await f.sync();
        const left = await f.do(() => f.vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').count()));
        expect(left).toBe(0);
        expect(await f.do(() => f.device.people())).toMatchObject([{ leftover: true }]);
        // Closing the app does not end this, nor does an answer that nobody signed.
        await f.reopen({ unlock: false });
        f.between(at('POST', '/checkin', () => async () => answer(401, { code: 'device_revoked' })));
        await f.world.pass(10 * minute);
        expect((await f.do(() => f.device.people())).length).toBe(1);
        heard = true;
        f.direct();
        await f.world.pass(hour);
        expect(results(f.server)).toEqual([{ id: 'c-1', result: 'done' }]);
        expect(f.server.records.size).toBe(0);
        expect(await f.do(() => f.device.people())).toEqual([]);
        expect(await databases()).toEqual(['obhijatra']);
    });

    it('can be ordered again for records that were left the first time', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        await f.record();
        f.direct();
        f.server.fail = () => 'busy';
        f.server.order('c-1', { type: 'wipe', records: 'send' });
        await f.sync();
        expect(results(f.server)).toEqual([{ id: 'c-1', result: 'done' }]);
        expect(f.state).toMatchObject({ unsent: 1, drafts: 0, locked: true });
        await f.world.pass(hour);
        expect(f.state.unsent).toBe(1);
        f.server.order('c-2', { type: 'wipe', records: 'drop' });
        await f.world.pass(hour);
        expect(results(f.server).at(-1)).toEqual({ id: 'c-2', result: 'done' });
        expect(await f.do(() => f.device.people())).toEqual([]);
        expect(f.server.records.size).toBe(0);
    });

    it('still keeps large files for Wi-Fi when the person wanted that', async () => {
        const f = await Field.ready();
        f.world.networkChanged({ offline: false, metered: true });
        await f.vault.setWifiOnly(true);
        const { instance } = await f.record({ files: { 'video.mp4': 'v'.repeat(1_100_000) } });
        f.server.order('c-1', { type: 'wipe', records: 'send' });
        await f.world.pass(hour);
        expect(f.state).toMatchObject({ unsent: 1, locked: true });
        expect(f.server.records.has(instance)).toBe(false);
        f.world.networkChanged({ offline: false, metered: false });
        await f.world.pass(hour);
        expect(f.server.records.has(instance)).toBe(true);
        expect(await f.do(() => f.device.people())).toEqual([]);
    }, 20_000);

    it('lets each record go by a receipt that counts, also a refusal, but keeps one whose form or role may come back', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const [gone, lost, barred, refused] = [
            await f.record(),
            await f.record(),
            await f.record(),
            await f.record(),
        ];
        const why = new Map([
            [lost.instance, 'unknown_form'],
            [barred.instance, 'not_allowed'],
            [refused.instance, 'too_large'],
        ]);
        f.direct();
        f.server.fail = () => 'busy';
        f.server.order('c-1', { type: 'wipe' });
        await f.sync();
        expect(f.state.unsent).toBe(4);
        // Whatever is not signed changes nothing.
        for (const code of ['device_revoked', 'unknown_device', 'account_disabled', 'bad_signature']) {
            f.world.network = async () => answer(401, { code });
            await f.sync();
            expect(f.state.unsent).toBe(4);
        }
        f.direct();
        f.server.fail = () => undefined;
        f.server.reject = (m) => why.get(m.instance as string);
        await f.sync();
        expect([...f.server.records.keys()]).toEqual([gone.instance]);
        expect(f.state).toMatchObject({ unsent: 2, attention: 2 });
        const left = await f.do(() => f.vault.db.read(['outbox'], (tx) => tx.objectStore('outbox').getAll()));
        expect(left.map((p) => p.instance).sort()).toEqual([lost.instance, barred.instance].sort());
    });

    it('deletes records that were refused for good before', async () => {
        const f = await Field.ready();
        f.server.reject = () => 'too_large';
        await f.record();
        await f.sync();
        expect(f.state.attention).toBe(1);
        f.server.order('c-1', { type: 'wipe' });
        await f.sync();
        await f.world.pass(minute);
        expect(await f.do(() => f.device.people())).toEqual([]);
    });

    it('keeps records refused before for want of a role, and sends them when the person has joined again', async () => {
        const f = await Field.ready();
        const [device] = f.server.devices.values();
        f.server.reject = () => 'not_allowed';
        const { instance } = await f.record({ files: { 'a.jpg': 'photo' } });
        await f.sync();
        f.server.order('c-1', { type: 'wipe', records: 'send' }, device?.id);
        await f.sync();
        await f.world.pass(minute);
        expect(await f.do(() => f.device.people())).toMatchObject([{ leftover: true }]);
        expect(f.state).toMatchObject({ locked: true, unsent: 1, attention: 1 });
        // The office gives the role back, and a new code.
        f.server.reject = () => undefined;
        f.server.put('project', 'project-1', { name: 'Health', description: '', colour: '' });
        await f.join(device?.account);
        await f.world.pass(10 * minute);
        expect(f.server.records.get(instance)?.files[0]?.bytes.toString()).toBe('photo');
    });

    it('says that it cannot send again what only an earlier store could sign, and does not ask without end', async () => {
        const f = await Field.ready();
        const [first] = f.server.devices.values();
        f.server.reject = () => 'not_allowed';
        await f.record();
        await f.sync();
        // Wiped, connected again, and wiped once more: the refused record went along each time.
        f.server.order('c-1', { type: 'wipe', records: 'send' }, first?.id);
        await f.sync();
        await f.world.pass(minute);
        await f.join(first?.account);
        await f.world.pass(minute);
        expect(f.state).toMatchObject({ unsent: 1, attention: 1 });
        const second = [...f.server.devices.values()].at(-1);
        f.server.order('c-2', { type: 'wipe', records: 'send' }, second?.id);
        f.server.order('c-3', { type: 'resend', since: 0 }, second?.id);
        // The server hears about the wipe only later, so it still asks for the rest.
        let pulls = 0;
        f.between(at('POST', '/checkin', () => async () => answer(503)));
        f.between(
            at('GET', '/pull', (next) => (...args) => {
                if (++pulls > 50) f.tab.kill();
                return next(...args);
            }),
        );
        await f.sync();
        expect(f.state).toMatchObject({ locked: true, unsent: 1 });
        await f.world.pass(20 * minute);
        expect(pulls).toBeLessThan(10);
        f.direct();
        await f.sync();
        expect(results(f.server)).toEqual([
            { id: 'c-1', result: 'done' },
            { id: 'c-2', result: 'done' },
            { id: 'c-3', result: 'failed' },
        ]);
    });

    it('leaves no store without a pause that cannot do something without being open', async () => {
        const f = await Field.ready();
        await f.reopen({ unlock: false });
        const heard = vi.spyOn(f.vault, 'heard');
        // Enough to end the test if it does not rest.
        heard.mockImplementation(async () => {
            if (heard.mock.calls.length > 50) f.tab.kill();
            throw new DeviceError('locked');
        });
        await f.world.pass(10 * minute);
        expect(heard.mock.calls.length).toBeGreaterThan(1);
        expect(heard.mock.calls.length).toBeLessThan(10);
        heard.mockRestore();
        await f.sync();
        expect(f.state).toMatchObject({ locked: true, error: null });
    });

    it('goes on after the app was closed at any step', async () => {
        for (let step = 1; ; step += 3) {
            const f = await Field.ready();
            f.world.network = noNetwork;
            const { instance } = await f.record({ files: { 'b.jpg': 'b' } });
            f.direct();
            f.server.order('c-1', { type: 'wipe' });
            let left = step;
            f.tab.killer = () => --left === 0;
            void f.tab.run(() => f.engine.sendNow());
            await f.world.pass(20_000);
            const alive = !f.tab.dead;
            f.tab.kill();
            f.tab = f.world.tab();
            f.device = f.open(f.tab);
            await f.do(() => f.device.start());
            await f.world.pass(minute);
            expect(await f.do(() => f.device.people())).toEqual([]);
            expect(f.server.records.has(instance)).toBe(true);
            expect(f.server.stored.length).toBe(1);
            expect(results(f.server).length).toBeGreaterThan(0);
            expect(await databases()).toEqual(['obhijatra']);
            f.tab.kill();
            if (alive) {
                expect(step).toBeGreaterThan(20);
                return;
            }
        }
    }, 120_000);

    it('never happens because of an answer that nobody signed', async () => {
        const f = await Field.ready();
        await f.draft();
        for (const code of ['device_revoked', 'unknown_device', 'account_disabled', 'bad_signature']) {
            f.world.network = async () => answer(401, { code });
            await f.sync();
            expect(await f.states()).toEqual(['draft']);
        }
        f.direct();
        f.between((next) => (tab, url, init) => {
            if (!url.includes('/pull')) return next(tab, url, init);
            const items = [{ kind: 'command', id: 'c-1', op: 'put', data: { type: 'wipe' } }];
            return Promise.resolve(
                answer(200, { v: 1, site: f.server.id, reset: false, more: false, cursor: 'x', items }),
            );
        });
        await f.sync();
        expect(f.state.error).toBe('bad_page');
        expect(await f.states()).toEqual(['draft']);
    });
});

describe('a device that the server does not accept any more', () => {
    it('goes on sending finished records, says so, and keeps everything else', async () => {
        const f = await Field.ready();
        await f.draft();
        f.world.network = noNetwork;
        const { id } = await f.record({ files: { 'video.mp4': new Uint8Array(2 << 20) } });
        f.direct();
        f.server.put('message', 'm-1', { title: 'Hello', body: '', from: '', at: 1 });
        f.server.revoke();
        await f.sync();
        expect(f.state).toMatchObject({
            error: 'device_revoked',
            refused: 'device_revoked',
            unsent: 0,
            drafts: 1,
        });
        expect((await f.do(() => f.vault.records.open(id))).summary).toMatchObject({
            state: 'sent',
            reason: 'device_revoked',
        });
        expect((await f.do(() => f.device.people()))[0]?.refused).toBe('device_revoked');
        expect(await f.do(() => f.vault.library.all('message'))).toEqual([]);
        expect((await f.do(() => f.vault.library.forms())).length).toBe(1);

        // It hears nothing new, but a record that is finished now goes as well, without a detour.
        f.server.log.length = 0;
        const later = await f.record({ files: { 'a.jpg': 'photo' } });
        await f.world.pass(minute);
        expect(f.server.records.has(later.instance)).toBe(true);
        expect(f.server.log.filter((l) => l.includes('/pull'))).toEqual([]);

        // The administrator changes his mind.
        f.server.revoke('active');
        await f.sync();
        expect(f.state).toMatchObject({ error: null, refused: '' });
        expect((await f.do(() => f.device.people()))[0]?.refused).toBe('');
        expect((await f.do(() => f.vault.library.all('message'))).length).toBe(1);
    });

    it('goes on asking for orders, so that a wipe still reaches it', async () => {
        const f = await Field.ready();
        await f.draft();
        f.server.revoke('device_revoked', true);
        const { instance } = await f.record();
        await f.world.pass(hour);
        const asked = f.server.log.filter((l) => l === 'GET /osp/v1/pull').length;
        expect(asked).toBeGreaterThan(3);
        expect(f.state).toMatchObject({ unsent: 1, drafts: 1 });
        f.server.order('c-1', { type: 'wipe', records: 'drop' });
        await f.world.pass(7 * hour);
        expect(await f.do(() => f.device.people())).toEqual([]);
        expect(results(f.server)).toEqual([{ id: 'c-1', result: 'done' }]);
        expect(f.server.records.has(instance)).toBe(false);
    }, 20_000);

    it('keeps its records when the server does not want them either, and tries now and then', async () => {
        const f = await Field.ready();
        f.server.revoke('account_disabled', true);
        const { instance } = await f.record();
        await f.world.pass(hour);
        expect(f.state).toMatchObject({ refused: 'account_disabled', unsent: 1, attention: 0 });
        expect(f.server.records.size).toBe(0);
        const asked = f.server.log.filter((l) => l === 'POST /osp/v1/packages').length;
        expect(asked).toBeGreaterThan(5);
        expect(asked).toBeLessThan(10);
        f.server.revoke('active');
        await f.world.pass(hour);
        expect(f.server.records.has(instance)).toBe(true);
    }, 20_000);

    it('keeps only sealed records of a stolen phone, and hands them in when it may', async () => {
        const f = await Field.ready();
        await f.draft();
        f.world.network = noNetwork;
        await f.record();
        f.direct();
        f.server.revoke('device_revoked', true);
        f.server.order('c-1', { type: 'wipe', records: 'send' });
        await f.reopen({ unlock: false });
        await f.world.pass(20 * minute);
        expect(results(f.server)[0]).toEqual({ id: 'c-1', result: 'done' });
        const row = await f.do(() => f.vault.personRow());
        expect([row.wrapping, row.factor]).toEqual([null, null]);
        expect(f.state).toMatchObject({ unsent: 1, drafts: 0 });
        expect(f.server.records.size).toBe(0);
        // The phone was found again in a drawer.
        f.server.revoke();
        await f.world.pass(2 * hour);
        expect(f.server.records.size).toBe(1);
        expect(await f.do(() => f.device.people())).toEqual([]);
        expect(await databases()).toEqual(['obhijatra']);
    });
});

describe('people on one device', () => {
    it('each have their own store, and all their records are sent', async () => {
        const f = await Field.ready();
        const first = f.engine;
        f.world.network = noNetwork;
        const a = await f.record();
        await f.do(() => first.vault.lock());
        f.direct();
        await f.join();
        const b = await f.record();
        await f.world.pass(6 * minute);
        expect([...f.server.records.keys()].sort()).toEqual([a.instance, b.instance].sort());
        expect(f.server.records.get(a.instance)?.device).not.toBe(f.server.records.get(b.instance)?.device);
        expect((await f.do(() => f.device.people())).length).toBe(2);
        expect((await f.do(() => f.vault.records.list('sent'))).length).toBe(1);
        await f.do(() => f.device.remove(first.vault.person));
        expect((await f.do(() => f.device.people())).map((p) => p.id)).toEqual([f.person]);
    });

    it('are seen by the other tabs when they come and go', async () => {
        const f = await Field.ready();
        const second = f.world.tab();
        const device = f.open(second);
        await second.do(() => device.start());
        const first = f.person;
        await f.join();
        await f.world.quiet();
        f.world.network = noNetwork;
        const { instance } = await f.record();
        f.direct();
        await f.do(() => f.device.remove(first));
        await f.world.quiet();
        // The other tab has started to work for the new person, and lets go of the old one.
        f.tab.kill();
        await f.world.pass(12 * minute);
        expect(f.server.records.has(instance)).toBe(true);
        expect((await second.do(() => device.people())).map((p) => p.id)).toEqual([f.person]);
        expect(await databases()).toEqual(['obhijatra', vaultName(f.person)]);
    });

    it('leave nothing behind when the app is closed while one is removed', async () => {
        const f = await Field.ready();
        await f.do(() => f.vault.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'chain')));
        let left = 3;
        f.tab.killer = () => --left === 0;
        void f.tab.run(() => f.device.remove(f.person));
        await f.world.quiet();
        f.tab.kill();
        f.tab = f.world.tab();
        f.device = f.open(f.tab);
        await f.do(() => f.device.start());
        const people = await f.do(() => f.device.people());
        expect(await databases()).toEqual(['obhijatra', ...people.map((p) => vaultName(p.id))]);
    });
});

describe('a clock that is set back', () => {
    it('does not stop sending for days', async () => {
        const f = await Field.ready();
        f.world.network = async () => answer(500);
        const { instance } = await f.record();
        await f.sync();
        f.direct();
        f.world.setBack(400 * 24 * hour);
        await f.world.pass(12 * minute);
        expect(f.server.records.has(instance)).toBe(true);
    });
});
