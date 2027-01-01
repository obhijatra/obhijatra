// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type IDBPTransaction, deleteDB, openDB, unwrap } from 'idb';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { SiteItem } from '@/device/sync/messages';
import { AutoLock } from '@/device/vault/autolock';
import { Database } from '@/device/vault/database';
import { type RegistrySchema, openRegistry, vaultName } from '@/device/vault/schema';
import { keepStorage, storageState } from '@/device/vault/storage';
import { Vault } from '@/device/vault/vault';
import { aForm, addForm, goodPin, newDraft, newStore, placesFrom } from './shared/place';
import { type Tab, World } from './world';
import './shared/vault';

placesFrom(async () => {
    const world = new World();
    return {
        tab: () => world.tab(),
        forward: (ms) => {
            world.now += ms;
        },
    };
});

/** A store whose tabs can be killed. The first tab has set it up and is gone. */
async function newWorld() {
    const world = new World();
    placesFrom(async () => ({
        tab: () => world.tab(),
        forward: (ms) => {
            world.now += ms;
        },
    }));
    const store = await newStore();
    const open = async (tab: Tab): Promise<Vault> => {
        const vault = new Vault(store.person, tab, openRegistry(), '0.1.0');
        await vault.unlock(goodPin);
        return vault;
    };
    return { ...store, world, openIn: open };
}

describe('a tab that is closed at any step', { timeout: 30_000 }, () => {
    /** Runs work once for every step it has, and closes the tab at that step. */
    async function killEverywhere(
        prepare: (vault: Vault) => Promise<string>,
        work: (vault: Vault, id: string) => Promise<unknown>,
        judge: (vault: Vault, id: string, finished: boolean) => Promise<void>,
    ): Promise<number> {
        for (let step = 1; ; step++) {
            const { world, openIn, vault } = await newWorld();
            const id = await prepare(vault);
            await vault.close();
            const tab = world.tab();
            const mine = await tab.do(() => openIn(tab));
            let left = step;
            tab.killer = () => --left === 0;
            let finished = false;
            void tab.run(() => work(mine, id).then(() => (finished = true)));
            await world.quiet();
            const alive = !tab.dead;
            tab.kill();
            const next = world.tab();
            const after = await next.do(() => openIn(next));
            await next.do(() => judge(after, id, finished));
            next.kill();
            if (alive) return step;
            if (step > 200) throw new Error('it never ends');
        }
    }

    const mayEdit = { ...aForm, settings: { ...aForm.settings, allow_edit_sent: true } };

    const makeDraft = async (vault: Vault) => {
        await addForm(vault);
        const id = await newDraft(vault);
        await vault.files.add(id, 'old.jpg', '', new Blob(['old']));
        return id;
    };

    it('leaves the old answers or the new ones', async () => {
        const steps = await killEverywhere(
            makeDraft,
            (vault, id) => vault.records.save(id, { xml: '<new/>', title: 'new' }),
            async (vault, id, finished) => {
                const { xml, title } = await vault.records.open(id);
                expect([xml, title]).toEqual(
                    xml === '<new/>' ? ['<new/>', 'new'] : ['<data><name>Rahima</name></data>', 'Rahima'],
                );
                if (finished) expect(title).toBe('new');
            },
        );
        expect(steps).toBeGreaterThan(2);
    });

    it('leaves the old file or the new one, and no litter', async () => {
        const steps = await killEverywhere(
            makeDraft,
            (vault, id) => vault.files.add(id, 'OLD.jpg', '', new Blob([new Uint8Array(3 << 20)])),
            async (vault, id, finished) => {
                const files = await vault.files.list(id);
                expect(files.length).toBe(1);
                expect(files[0]?.size === 3 || files[0]?.size === 3 << 20).toBe(true);
                if (finished) expect(files[0]?.name).toBe('OLD.jpg');
                expect((await vault.files.blob(files[0]?.id as string)).size).toBe(files[0]?.size);
                const chunks = await vault.db.read(['chunks'], (tx) => tx.objectStore('chunks').count());
                expect(chunks).toBe(files[0]?.size === 3 ? 1 : 3);
            },
        );
        expect(steps).toBeGreaterThan(8);
    });

    it('never shows a correction that lacks some of its files', async () => {
        const steps = await killEverywhere(
            async (vault) => {
                const id = await makeDraft(vault);
                await addForm(vault, 'form-1', mayEdit);
                await vault.files.add(id, 'two.jpg', '', new Blob(['two']));
                await vault.db.write(['records'], async (tx) => {
                    const row = await tx.objectStore('records').get(id);
                    if (row) await tx.objectStore('records').put({ ...row, state: 'sent' });
                });
                return id;
            },
            (vault, id) => newDraft(vault, { corrects: id }),
            async (vault, id, finished) => {
                const [draft] = await vault.records.list('draft');
                if (finished) expect(draft).toBeDefined();
                const owners = draft ? [id, draft.id] : [id];
                for (const o of owners) expect((await vault.files.list(o)).length).toBe(2);
                const all = await vault.db.read(['files'], (tx) => tx.objectStore('files').count());
                expect(all).toBe(2 * owners.length);
                if (draft) expect(draft.replaces).toBe((await vault.records.open(id)).summary.instance);
            },
        );
        expect(steps).toBeGreaterThan(8);
    });

    it('does not give a free guess', async () => {
        const { world, person } = await newWorld();
        for (let step = 1; step <= 12; step++) {
            const tab = world.tab();
            const vault = new Vault(person, tab, openRegistry(), '0.1.0');
            let left = step;
            tab.killer = () => --left === 0;
            let answer = '';
            void tab.run(() => vault.unlock('135790').catch((e: Error) => (answer = e.message)));
            await world.quiet();
            tab.kill();
            const { wrongPins = 0 } = (await vaultRow(world, person)) ?? {};
            // Whoever has seen the answer has paid for it.
            if (answer) expect(wrongPins).toBeGreaterThan(0);
            await reset(world, person);
        }
    });
});

const vaultRow = (world: World, person: string) =>
    world.tab().do(() => openRegistry().read(['people'], (tx) => tx.objectStore('people').get(person)));

const reset = (world: World, person: string) =>
    world.tab().do(() =>
        openRegistry().write(['people'], async (tx) => {
            const row = await tx.objectStore('people').get(person);
            if (row) await tx.objectStore('people').put({ ...row, wrongPins: 0, lastWrongAt: 0 });
        }),
    );

describe('a device that cannot work out a PIN', () => {
    afterEach(() => vi.restoreAllMocks());

    it('does not count that as a wrong one', async () => {
        const { open, registry, person, place } = await newStore();
        const row = () => registry.read(['people'], (tx) => tx.objectStore('people').get(person));
        for (let i = 0; i < 3; i++)
            await expect((await open()).unlock('135790')).rejects.toMatchObject({ code: 'wrong_pin' });
        const before = await row();
        place.forward(60_000);
        const sign = vi
            .spyOn(crypto.subtle, 'sign')
            .mockRejectedValue(new Error('could not allocate memory'));
        for (let i = 0; i < 12; i++)
            await expect((await open()).unlock(goodPin)).rejects.toThrow('could not allocate memory');
        expect(sign).toHaveBeenCalledTimes(12);
        expect(await row()).toEqual(before);
        sign.mockRestore();
        await (await open()).unlock(goodPin);
        expect(await row()).toMatchObject({ wrongPins: 0, lastWrongAt: 0 });
    });

    /** A slow tab whose try fails when the test wants it to, and another one that works. */
    async function twoTabs() {
        const { open, registry, person, place } = await newStore();
        const row = () => registry.read(['people'], (tx) => tx.objectStore('people').get(person));
        const [slow, other] = [await open(), await open()];
        const wrong = () => expect(other.unlock('135790')).rejects.toMatchObject({ code: 'wrong_pin' });
        /** The slow tab begins a try. What this gives back makes it fail. */
        const begin = async () => {
            let fail = () => {};
            const sign = vi
                .spyOn(crypto.subtle, 'sign')
                .mockImplementationOnce(
                    () => new Promise((_, reject) => (fail = () => reject(new Error('no memory')))),
                );
            const end = expect(slow.unlock(goodPin)).rejects.toThrow('no memory');
            await vi.waitFor(() => expect(sign).toHaveBeenCalled());
            return async () => {
                fail();
                await end;
                sign.mockRestore();
            };
        };
        return { slow, other, wrong, begin, row, place };
    }

    it('leaves what another tab has done meanwhile as it is', async () => {
        const { other, wrong, begin, row, place } = await twoTabs();
        for (let i = 0; i < 4; i++) await wrong();
        place.forward(3_600_000);
        let failed = await begin();
        place.forward(3_600_000);
        await wrong();
        await failed();
        expect((await row())?.wrongPins).toBe(5);
        await expect(other.unlock(goodPin)).rejects.toMatchObject({
            code: 'pin_wait',
            facts: { waitMs: 60_000 },
        });

        // The right PIN has begun a new count, to which the late one does not belong.
        place.forward(3_600_000);
        failed = await begin();
        place.forward(3_600_000);
        await other.unlock(goodPin);
        for (let i = 0; i < 9; i++) {
            await wrong();
            place.forward(3_600_000);
        }
        await failed();
        expect((await row())?.wrongPins).toBe(9);
        await expect(other.unlock('135790')).rejects.toMatchObject({ code: 'pin_locked' });
        await expect(other.unlock(goodPin)).rejects.toMatchObject({ code: 'pin_locked' });
    });

    it('does not lock the store before ten PINs were wrong', async () => {
        const { slow, other, wrong, begin, row, place } = await twoTabs();
        for (let i = 0; i < 8; i++) {
            await wrong();
            place.forward(3_600_000);
        }
        const failed = await begin();
        place.forward(3_600_000);
        await expect(other.unlock('135790')).rejects.toMatchObject({ code: 'pin_locked' });
        await failed();
        expect((await row())?.wrongPins).toBe(9);
        place.forward(3_600_000);
        await slow.unlock(goodPin);
        expect(await row()).toMatchObject({ wrongPins: 0, lastWrongAt: 0 });
    });
});

describe('a device without space', () => {
    it('says so, keeps what was there and leaves no litter, whichever write fails', async () => {
        let failures = 0;
        for (let write = 1; ; write++) {
            const { world, vault, openIn } = await newWorld();
            await addForm(vault);
            const id = await newDraft(vault);
            await vault.close();
            const tab = world.tab();
            const mine = await tab.do(() => openIn(tab));
            let left = write;
            tab.full = () => --left === 0;
            const work = async () => {
                await mine.files.add(id, 'a.jpg', '', new Blob([new Uint8Array(2 << 20)]));
                await mine.records.save(id, { xml: '<new/>', title: 'new' });
            };
            const e = await tab.do(work).then(
                () => null,
                (e: unknown) => e,
            );
            tab.full = () => false;
            if (e === null) break;
            failures++;
            expect(e).toMatchObject({ code: 'storage_full' });
            const files = await tab.do(() => mine.files.list(id));
            const chunks = await tab.do(() =>
                mine.db.read(['chunks'], (tx) => tx.objectStore('chunks').count()),
            );
            expect(chunks).toBe(files.length * 2);
            expect((await tab.do(() => mine.records.open(id))).title).toBe('Rahima');
        }
        expect(failures).toBeGreaterThan(5);
    });
});

describe('locking after a time without use', () => {
    async function setUp(lockAfter?: number) {
        const { world, openIn } = await newWorld();
        const tab = world.tab();
        const vault = await tab.do(() => openIn(tab));
        if (lockAfter !== undefined) {
            const site = { policy: { lock_after_s: lockAfter } } as unknown as SiteItem;
            await tab.do(async () => {
                const row = await vault.library.prepare('site', 'site-1', 1, site);
                await vault.db.write(['objects'], (tx) => tx.objectStore('objects').put(row));
            });
        }
        const lock = new AutoLock(vault);
        await tab.run(async () => lock.start());
        return { world, tab, vault, lock };
    }

    it('locks after the time the administrator chose', async () => {
        const { world, vault } = await setUp(60);
        await world.pass(59_000);
        expect(vault.unlocked).toBe(true);
        await world.pass(11_000);
        expect(vault.unlocked).toBe(false);
    });

    it('locks after 15 minutes when nothing else is known, and not while someone is there', async () => {
        const { world, tab, vault, lock } = await setUp();
        for (let i = 0; i < 6; i++) {
            await world.pass(10 * 60_000);
            if (i % 2) tab.act('used');
            else lock.touch();
        }
        expect(vault.unlocked).toBe(true);
        await world.pass(14 * 60_000);
        expect(vault.unlocked).toBe(true);
        await world.pass(2 * 60_000);
        expect(vault.unlocked).toBe(false);
    });

    it('locks at once when the page is shown again after a long time', async () => {
        const { world, tab, vault } = await setUp();
        // No timer runs while the phone sleeps.
        world.now += 16 * 60_000;
        expect(vault.unlocked).toBe(true);
        tab.act('shown');
        await world.quiet();
        expect(vault.unlocked).toBe(false);
    });

    it('waits five seconds at most for a form that does not save', async () => {
        const { world, tab, vault } = await setUp();
        vault.beforeLock(() => new Promise(() => {}));
        const start = world.now;
        await tab.do(() => vault.lock());
        expect(vault.unlocked).toBe(false);
        expect(world.now - start).toBe(5000);
    });

    it('stops looking when asked', async () => {
        const { world, vault, lock } = await setUp();
        lock.stop();
        await world.pass(60 * 60_000);
        expect(vault.unlocked).toBe(true);
    });
});

describe('the layout of the store', () => {
    interface One extends RegistrySchema {
        extra: { key: string; value: string };
    }

    it('is changed step by step, and data survives', async () => {
        new World();
        await deleteDB('layout');
        const first = new Database<One>('layout', [(db) => void db.createObjectStore('extra')]);
        await first.write(['extra'], (tx) => tx.objectStore('extra').put('old', 'a'));
        const runs: number[] = [];
        // The first tab is still open; it lets go by itself.
        const second = new Database<One>('layout', [
            () => void runs.push(1),
            async (_db, tx) => {
                runs.push(2);
                const store = tx.objectStore('extra');
                await store.put(`${await store.get('a')} and new`, 'a');
            },
            () => void runs.push(3),
        ]);
        expect(await second.read(['extra'], (tx) => tx.objectStore('extra').get('a'))).toBe('old and new');
        expect(runs).toEqual([2, 3]);
        await expect(first.read(['extra'], (tx) => tx.objectStore('extra').get('a'))).rejects.toMatchObject({
            code: 'app_too_old',
        });
    });

    it('stays as it was when a step fails', async () => {
        new World();
        const first = new Database<One>('layout', [(db) => void db.createObjectStore('extra')]);
        await first.write(['extra'], (tx) => tx.objectStore('extra').put('old', 'a'));
        const broken = new Database<One>('layout', [
            () => {},
            async (_db, tx) => {
                await tx.objectStore('extra').put('half', 'a');
                throw new Error('a fault in a migration');
            },
        ]);
        await expect(broken.read(['extra'], (tx) => tx.objectStore('extra').get('a'))).rejects.toMatchObject({
            code: 'storage_unavailable',
            cause: { message: 'a fault in a migration' },
        });
        expect(await first.read(['extra'], (tx) => tx.objectStore('extra').get('a'))).toBe('old');
    });

    it('of a store from before copies left a note gets a place for the notes', async () => {
        const { openIn, world, vault, person } = await newWorld();
        await addForm(vault);
        const id = await newDraft(vault);
        await vault.close();
        // The same store as the first version made it: without "past".
        const name = vaultName(person);
        const db = await openDB(name);
        const stores = await Promise.all(
            [...db.objectStoreNames]
                .filter((store) => store !== 'past')
                .map(async (store) => {
                    const from = db.transaction(store).store;
                    const indexes = [...from.indexNames].map((index) => from.index(index));
                    const looks = indexes.map((i) => [i.name, i.keyPath, i.unique, i.multiEntry] as const);
                    const { keyPath } = from;
                    return {
                        store,
                        keyPath,
                        looks,
                        keys: await from.getAllKeys(),
                        rows: await from.getAll(),
                    };
                }),
        );
        db.close();
        await deleteDB(name);
        const before = await openDB(name, 1, {
            upgrade(old) {
                for (const { store, keyPath, looks, keys, rows } of stores) {
                    const to = old.createObjectStore(store, { keyPath });
                    for (const [index, path, unique, multiEntry] of looks)
                        to.createIndex(index, path, { unique, multiEntry });
                    rows.forEach((row, i) => void to.put(row, keyPath === null ? keys[i] : undefined));
                }
            },
        });
        before.close();

        const tab = world.tab();
        const after = await tab.do(() => openIn(tab));
        await tab.do(async () => {
            expect(await after.records.list('draft')).toMatchObject([{ id, title: 'Rahima' }]);
            expect(await after.records.farRequests()).toEqual([]);
        });
    });

    it('gives the notes about deleted copies the form of their record', async () => {
        const { openIn, world, vault, person } = await newWorld();
        await addForm(vault);
        const id = await newDraft(vault);
        const row = (await vault.records.row(id))!;
        const name = vaultName(person);
        // The notes as the second version made them, and no more of the store than this needs.
        const { finalAt, sentAt, status, receivedIn } = row;
        const note = { item: 'item', finalAt, sentAt, status, receivedIn };
        const rows = await vault.db.read(['records'], (tx) => tx.objectStore('records').getAll());
        const metas = await vault.db.read(['meta'], async (tx) => {
            const meta = tx.objectStore('meta');
            return { keys: await meta.getAllKeys(), values: await meta.getAll() };
        });
        await vault.close();
        await deleteDB(name);
        const before = await openDB(name, 2, {
            upgrade(db) {
                db.createObjectStore('meta');
                db.createObjectStore('records', { keyPath: 'id' });
                const past = db.createObjectStore('past', { keyPath: 'instance' });
                void past.put({ ...note, instance: 'uuid:mine', group: row.group });
                void past.put({ ...note, instance: 'uuid:lost', group: 'of a record that is gone' });
            },
        });
        for (const r of rows) await before.put('records', r);
        for (const [i, k] of metas.keys.entries()) await before.put('meta', metas.values[i], k);
        before.close();
        const tab = world.tab();
        const after = await tab.do(() => openIn(tab));
        const past = await tab.do(() => after.db.read(['past'], (tx) => tx.objectStore('past').getAll()));
        expect(past).toEqual([{ ...note, instance: 'uuid:mine', group: row.group, form: row.form }]);
    });

    it('may be deleted while another tab has it open', async () => {
        new World();
        const make = () => new Database<One>('layout', [(db) => void db.createObjectStore('extra')]);
        const [a, b] = [make(), make()];
        await a.write(['extra'], (tx) => tx.objectStore('extra').put('old', 'a'));
        await b.read(['extra'], (tx) => tx.objectStore('extra').get('a'));
        await a.destroy();
        // The other tab must not bring an empty one back.
        await expect(b.read(['extra'], (tx) => tx.objectStore('extra').get('a'))).rejects.toMatchObject({
            code: 'not_found',
        });
        expect((await indexedDB.databases()).map((d) => d.name)).toEqual([]);
    });
});

describe('a browser that loses its databases in the middle', () => {
    interface One extends RegistrySchema {
        extra: { key: string; value: string };
    }
    const make = () => new Database<One>('lost', [(db) => void db.createObjectStore('extra')]);
    /** What Safari does with every open transaction when it stops its storage process. */
    const lose = (tx: unknown) => {
        const raw: unknown = unwrap(tx as IDBPTransaction);
        (raw as { _abort(reason: string): void })._abort('UnknownError');
    };
    const stored = (db: Database<One>) => db.read(['extra'], (tx) => tx.objectStore('extra').getAll());

    it('does the work once more, and stores it once', async () => {
        new World();
        await deleteDB('lost');
        const db = make();
        let runs = 0;
        await db.write(['extra'], async (tx) => {
            const n = (await tx.objectStore('extra').getAllKeys()).length;
            await tx.objectStore('extra').add('new', `row ${n}`);
            if (++runs === 1) lose(tx);
            await tx.objectStore('extra').add('new', `row ${n + 1}`);
        });
        expect(runs).toBe(2);
        expect(await stored(db)).toEqual(['new', 'new']);
    });

    it('says so when it happens again', async () => {
        new World();
        const db = make();
        let runs = 0;
        const work = db.write(['extra'], async (tx) => {
            runs++;
            lose(tx);
            await tx.objectStore('extra').put('never', 'x');
        });
        await expect(work).rejects.toMatchObject({ code: 'storage_unavailable' });
        expect(runs).toBe(2);
        expect(await stored(db)).not.toContain('never');
    });

    it('does not write twice what may have been stored already', async () => {
        new World();
        const db = make();
        let runs = 0;
        const work = db.write(['extra'], async (tx) => {
            runs++;
            await tx.objectStore('extra').put('perhaps', 'x');
            lose(tx);
        });
        await expect(work).rejects.toMatchObject({ code: 'storage_unavailable' });
        expect(runs).toBe(1);
        // Reading changes nothing, so it is tried again at any time.
        let reads = 0;
        await db.read(['extra'], async (tx) => {
            await tx.objectStore('extra').get('x');
            if (++reads === 1) lose(tx);
        });
        expect(reads).toBe(2);
    });
});

describe('what the browser promises', () => {
    const iPhone = 'Mozilla/5.0 (iPhone; CPU iPhone OS 18_6 like Mac OS X) Version/26.0 Mobile Safari/604.1';
    const android = 'Mozilla/5.0 (Linux; Android 10; K) Chrome/143.0.0.0 Mobile Safari/537.36';
    const mac = 'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) Version/17.4 Safari/605.1.15';

    afterEach(() => vi.unstubAllGlobals());

    it.each([
        ['an iPhone in a tab', { userAgent: iPhone }, false, 'seven_days'],
        ['an iPhone, added to the home screen', { userAgent: iPhone, standalone: true }, false, 'safe'],
        ['Safari on a Mac', { userAgent: mac }, false, 'seven_days'],
        ['Chrome that has not promised', { userAgent: android }, false, 'may_be_cleared'],
        ['Chrome that has promised', { userAgent: android }, true, 'safe'],
    ])('%s', async (_name, navigator, persisted, risk) => {
        const storage = {
            persisted: () => Promise.resolve(persisted),
            persist: () => Promise.resolve(true),
            estimate: () => Promise.resolve({ quota: 1000, usage: 400 }),
        };
        vi.stubGlobal('navigator', { maxTouchPoints: 0, ...navigator, storage });
        expect(await storageState()).toEqual({
            persisted,
            installed: 'standalone' in navigator,
            risk,
            free: 600,
            used: 400,
        });
        expect(await keepStorage()).toBe(true);
    });

    it('copes with a browser that says nothing', async () => {
        vi.stubGlobal('navigator', { userAgent: iPhone });
        expect(await storageState()).toEqual({
            persisted: undefined,
            installed: false,
            risk: 'seven_days',
            free: undefined,
            used: undefined,
        });
        expect(await keepStorage()).toBe(false);
    });
});
