// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// A device that is nearly full. What waits to be sent is what frees it, so sending must go on.
import { randomBytes } from 'node:crypto';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { Field, noNetwork } from './field';

const minute = 60_000;
const hour = 60 * minute;
const mib = 1 << 20;

/** The browser says that this much can still be stored. */
const leave = (free: number) =>
    vi.stubGlobal('navigator', { storage: { estimate: async () => ({ quota: free, usage: 0 }) } });
afterEach(() => vi.unstubAllGlobals());

/** Lets time pass while the person goes on using the app, so that it does not lock. */
async function inUse(f: Field, ms: number): Promise<void> {
    for (let left = ms; left > 0; left -= minute) {
        f.engine.touch();
        await f.world.pass(minute);
    }
}

const results = (f: Field) =>
    [...f.server.devices.values()].flatMap((d) => d.checkins).flatMap((c) => c.commands);

describe('news for which there is no room', () => {
    it('hold up neither photos nor records that are finished later', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const first = await f.record({ files: { 'a.jpg': randomBytes(200_000) } });
        f.server.addForm('form-2');
        f.tab.full = (store) => store === 'objects';
        const before = f.state.lastSync;
        await inUse(f, 6 * minute);
        f.direct();
        f.world.networkChanged();
        await inUse(f, 20 * minute);
        expect(f.server.records.has(first.instance)).toBe(true);
        expect(f.state).toMatchObject({ unsent: 0, error: 'storage_full', lastSync: before });

        await inUse(f, hour);
        const second = await f.record({ files: { 'a.jpg': 'photo' } });
        await f.world.pass(minute);
        expect(f.server.records.has(second.instance)).toBe(true);

        f.tab.full = () => false;
        await f.sync();
        expect(f.state.error).toBe(null);
        expect((await f.do(() => f.vault.library.forms())).map((x) => x.id)).toEqual(['form-1', 'form-2']);
    });

    it('come by themselves when there is room again', async () => {
        const f = await Field.ready();
        f.server.addForm('form-2');
        f.tab.full = (store) => store === 'objects';
        await f.sync();
        f.tab.full = () => false;
        await inUse(f, 20 * minute);
        expect(f.state).toMatchObject({ error: null });
        expect(await f.do(() => f.vault.library.forms())).toHaveLength(2);
    });

    it('leave the room that sending needs', async () => {
        const f = await Field.ready();
        f.server.addForm('form-2');
        leave(5 * mib);
        const { instance } = await f.record();
        await f.sync();
        expect(f.server.records.has(instance)).toBe(true);
        expect(await f.do(() => f.vault.library.forms())).toHaveLength(1);
        leave(100 * mib);
        await f.sync();
        expect(await f.do(() => f.vault.library.forms())).toHaveLength(2);
    });

    it('do not keep an order to lock from being obeyed', async () => {
        const f = await Field.ready();
        f.server.addForm('form-2');
        f.server.order('c-1', { type: 'lock' });
        f.tab.full = (store) => store === 'objects';
        await f.sync();
        expect(f.vault.unlocked).toBe(false);
    });
});

describe('an order to wipe', () => {
    const lost = async () => {
        const f = await Field.ready();
        await f.record();
        await f.sync();
        await f.draft({ files: { 'a.jpg': 'photo' } });
        f.server.order('c-1', { type: 'wipe', records: 'drop' });
        return f;
    };
    afterEach(() => vi.restoreAllMocks());

    it('is obeyed and reported when nothing can be stored before something is deleted', async () => {
        const f = await lost();
        let full = true;
        f.tab.full = () => full;
        const { clear } = IDBObjectStore.prototype;
        vi.spyOn(IDBObjectStore.prototype, 'clear').mockImplementation(function (this: IDBObjectStore) {
            this.transaction.addEventListener('complete', () => (full = false));
            return clear.call(this);
        });
        await f.sync();
        expect(f.vault.unlocked).toBe(false);
        expect(results(f)).toEqual([{ id: 'c-1', result: 'done' }]);
        await f.world.pass(minute);
        expect(await f.do(() => f.device.people())).toEqual([]);
    });

    it('leaves nothing to read also when no note can be stored afterwards', async () => {
        const f = await lost();
        f.tab.full = (store) => ['meta', 'objects'].includes(store);
        await f.sync();
        expect(f.vault.unlocked).toBe(false);
        await f.world.pass(minute);
        expect(await f.do(() => f.device.people())).toEqual([]);
        expect((await indexedDB.databases()).map((d) => d.name)).toEqual(['obhijatra']);
    });
});

describe('without room for what the app notes about itself', () => {
    it('sends what is finished, and later records as well', async () => {
        const f = await Field.ready();
        f.world.network = noNetwork;
        const first = await f.record({ files: { 'a.jpg': 'photo' } });
        f.direct();
        const second = await f.draft({ files: { 'a.jpg': 'photo' } });
        await f.world.pass(minute);
        f.tab.full = (store) => ['meta', 'objects'].includes(store);
        await inUse(f, 20 * minute);
        expect(f.server.records.has(first.instance)).toBe(true);
        f.tab.full = () => false;
        await f.do(() => f.engine.finalise(second.id));
        f.tab.full = (store) => ['meta', 'objects', 'outbox'].includes(store);
        await f.world.pass(minute);
        f.tab.full = () => false;
        await inUse(f, 6 * minute);
        expect(f.server.records.has(second.instance)).toBe(true);
    });

    it('sends at "Send now" what had to wait, although it cannot note that the wait is over', async () => {
        const f = await Field.ready();
        f.server.fail = () => 'busy';
        const { id, instance } = await f.record();
        await inUse(f, hour);
        expect(f.state.progress.get(id)?.nextAt).toBeGreaterThan(f.world.now + minute);
        f.server.fail = () => undefined;
        f.tab.full = (store) => store === 'outbox';
        await f.sync();
        expect(f.server.records.has(instance)).toBe(true);
    });
});

describe('an order to send again', () => {
    it('that finds no room keeps no other order from being obeyed', async () => {
        const f = await Field.ready();
        await f.record();
        await f.sync();
        f.server.records.clear();
        f.server.order('c-1', { type: 'resend', since: 0 });
        f.server.order('c-2', { type: 'lock' });
        f.tab.full = (store) => store === 'sealed';
        await f.sync();
        expect(f.vault.unlocked).toBe(false);
        await f.sync();
        expect(results(f)).toEqual([{ id: 'c-2', result: 'done' }]);
    });

    it('sends what there is room for, once, and the rest when there is room', async () => {
        const f = await Field.ready();
        const small = [await f.record()];
        const large = await f.record({ files: { 'a.jpg': randomBytes(600_000) } });
        small.push(await f.record());
        await f.sync();
        f.server.records.clear();
        f.server.packages.clear();
        f.server.order('c-1', { type: 'resend', since: 0 });
        leave(10 * mib + 500_000);
        for (let i = 0; i < 4; i++) await f.sync();
        expect([...f.server.records.keys()].sort()).toEqual(small.map((r) => r.instance).sort());
        expect(f.server.packages.size).toBe(2);
        expect(results(f)).toEqual([]);
        leave(100 * mib);
        await f.sync();
        await f.sync();
        expect(f.server.records.has(large.instance)).toBe(true);
        expect(f.server.packages.size).toBe(3);
        expect(results(f)).toEqual([{ id: 'c-1', result: 'done' }]);
    });
});

describe('files', () => {
    it('leave room for answers, and finishing may use half of that', async () => {
        const f = await Field.ready();
        const { id } = await f.draft();
        const add = (name: string) =>
            f.do(() => f.vault.files.add(id, name, 'image/jpeg', new Blob([randomBytes(1000)])));
        leave(20 * mib + 1000);
        await add('a.jpg');
        leave(20 * mib);
        await expect(add('b.jpg')).rejects.toMatchObject({ code: 'storage_full' });
        leave(10 * mib);
        await expect(f.do(() => f.engine.finalise(id))).rejects.toMatchObject({ code: 'storage_full' });
        leave(10 * mib + 1000);
        await f.do(() => f.engine.finalise(id));
        // Answers alone are always tried: the browser's numbers are rough.
        const other = await f.draft();
        leave(0);
        await f.do(() => f.engine.finalise(other.id));
    });

    it('of forms for which there is no room hold up no photo', async () => {
        const f = await Field.ready();
        await f.fast();
        f.world.network = noNetwork;
        const { instance } = await f.record({ files: { 'a.jpg': randomBytes(2 * mib) } });
        const file = f.server.addFile(randomBytes(3 * mib));
        f.server.addForm('form-2', { attachments: [{ name: 'film.mp4', type: '', ...file }] });
        leave(21 * mib);
        f.direct();
        await inUse(f, 20 * minute);
        expect(f.server.records.has(instance)).toBe(true);
        await f.sync();
        expect(f.state).toMatchObject({ formFilesMissing: 1, error: 'storage_full' });
    });
});
