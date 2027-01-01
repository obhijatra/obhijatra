// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// These tests use nothing but what browsers have, so they run both in Node and in a real browser.
import { openDB } from 'idb';
import { describe, expect, it } from 'vitest';
import { utf8 } from '@/device/crypto/encoding';
import { sha256 } from '@/device/crypto/hash';
import { chunkSize } from '@/device/vault/files';
import { pinProblem } from '@/device/vault/pin';
import type { PulledRow } from '@/device/vault/rows';
import { type VaultStore, vaultName } from '@/device/vault/schema';
import { ensureRoom, storageState } from '@/device/vault/storage';
import type { Vault } from '@/device/vault/vault';
import { aForm, aList, addForm, goodPin, newDraft, newStore } from './place';

const minute = 60_000;
const wrongPin = '135790';

const code = (code: string, facts?: object) => (facts ? { code, facts } : { code });

/** Files of any size with different bytes everywhere. */
function madeUp(size: number): Uint8Array<ArrayBuffer> {
    const out = new Uint8Array(size);
    for (let i = 0; i < size; i++) out[i] = (i * 31 + (i >> 8) * 7) & 0xff;
    return out;
}

const bytesOf = async (b: Blob) => new Uint8Array(await b.arrayBuffer());

describe('new PINs', () => {
    it.each([
        ['48291', 'pin_too_short'],
        ['111111', 'pin_too_simple'],
        ['123456', 'pin_too_simple'],
        ['987654', 'pin_too_simple'],
        ['৪৮২৯১৫', null],
        ['482915', null],
        ['112233', null],
        ['correct horse', null],
    ])('%s: %s', (pin, problem) => {
        expect(pinProblem(pin, 6)).toBe(problem);
    });
});

describe('opening the store', () => {
    it('opens with the right PIN only, typed with any digits', async () => {
        const { vault, open } = await newStore({ slowPin: true });
        expect(vault.unlocked).toBe(true);
        const again = await open();
        expect(again.unlocked).toBe(false);
        expect(() => again.keys()).toThrow('locked');
        await expect(again.unlock(wrongPin)).rejects.toMatchObject(
            code('wrong_pin', { triesLeft: 9, waitMs: 0 }),
        );
        expect(again.unlocked).toBe(false);
        await again.unlock(' ৪৮২৯১৫ ');
        expect(again.unlocked).toBe(true);
    });

    it('waits longer and longer after wrong PINs, also after a reload, and locks after ten', async () => {
        const { place, open } = await newStore();
        const waits = [0, 0, 0, 30_000, minute, 5 * minute, 15 * minute, 30 * minute, 60 * minute];
        for (const [i, waitMs] of waits.entries()) {
            // Every try in a new tab: nothing is remembered in memory only.
            const vault = await open();
            await expect(vault.unlock(wrongPin)).rejects.toMatchObject(
                code('wrong_pin', { triesLeft: 9 - i, waitMs }),
            );
            if (waitMs === 0) continue;
            place.forward(waitMs - 1000);
            // Not even the right PIN, and a try that is too early does not count.
            await expect(vault.unlock(goodPin)).rejects.toMatchObject(code('pin_wait', { waitMs: 1000 }));
            await expect((await open()).unlock(goodPin)).rejects.toMatchObject(
                code('pin_wait', { waitMs: 1000 }),
            );
            place.forward(1000);
        }
        await expect((await open()).unlock(wrongPin)).rejects.toMatchObject(code('pin_locked'));
        place.forward(365 * 24 * 60 * minute);
        await expect((await open()).unlock(goodPin)).rejects.toMatchObject(code('pin_locked'));
    });

    it('counts from the beginning after the right PIN', async () => {
        const { open } = await newStore();
        const vault = await open();
        for (let i = 0; i < 3; i++)
            await expect(vault.unlock(wrongPin)).rejects.toMatchObject(code('wrong_pin'));
        await vault.unlock(goodPin);
        await expect(vault.unlock(wrongPin)).rejects.toMatchObject(
            code('wrong_pin', { triesLeft: 9, waitMs: 0 }),
        );
    });

    it('makes nobody wait for years when the clock is set back, and gives no try away', async () => {
        const { place, open } = await newStore();
        const vault = await open();
        for (let i = 0; i < 4; i++)
            await expect(vault.unlock(wrongPin)).rejects.toMatchObject(code('wrong_pin'));
        place.forward(-1000 * 24 * 60 * minute);
        await expect(vault.unlock(goodPin)).rejects.toMatchObject(code('pin_wait', { waitMs: 30_000 }));
        place.forward(30_000);
        await vault.unlock(goodPin);
    });

    it('counts tries that are made at the same moment', async () => {
        const { open, registry, person } = await newStore();
        const tabs = await Promise.all([open(), open(), open()]);
        const tries = await Promise.allSettled(tabs.map((v) => v.unlock(wrongPin)));
        expect(tries.every((t) => t.status === 'rejected')).toBe(true);
        const row = await registry.read(['people'], (tx) => tx.objectStore('people').get(person));
        expect(row?.wrongPins).toBe(3);
    });

    it('changes the PIN and keeps everything', async () => {
        const { vault, open } = await newStore();
        await vault.library.setSetting('language', 'bn');
        await expect(vault.changePin(goodPin, '1234')).rejects.toMatchObject(code('pin_too_short'));
        await expect(vault.changePin(goodPin, '222222')).rejects.toMatchObject(code('pin_too_simple'));
        await expect(vault.changePin(wrongPin, '719204')).rejects.toMatchObject(
            code('wrong_pin', { triesLeft: 9, waitMs: 0 }),
        );
        await vault.changePin(goodPin, '৭১৯২০৪');
        const again = await open();
        await expect(again.unlock(goodPin)).rejects.toMatchObject(code('wrong_pin'));
        await again.unlock('719204');
        expect(await again.pinTooShort()).toBe(false);
        expect(await again.library.setting('language')).toBe('bn');
    });

    it('keeps no key that can be read out', async () => {
        const { vault, registry, person } = await newStore();
        const row = await registry.read(['people'], (tx) => tx.objectStore('people').get(person));
        for (const key of [
            row?.factor,
            row?.requestKey.private,
            row?.recordKey?.private,
            vault.keys().data,
            vault.keys().index,
        ]) {
            expect(key?.extractable).toBe(false);
            await expect(crypto.subtle.exportKey('raw', key as CryptoKey)).rejects.toThrow();
        }
    });

    it('needs the key of this browser as well as the PIN', async () => {
        const { registry, person, open, addPerson } = await newStore();
        const other = await addPerson('person-2');
        await registry.write(['people'], async (tx) => {
            const [a, b] = await Promise.all([person, other].map((id) => tx.objectStore('people').get(id)));
            if (a && b) await tx.objectStore('people').put({ ...a, factor: b.factor });
        });
        await expect((await open()).unlock(goodPin)).rejects.toMatchObject(code('wrong_pin'));
    });

    it('lets open forms save before it locks, and forgets the keys', async () => {
        const { vault, open } = await newStore();
        await addForm(vault);
        const id = await newDraft(vault);
        const answers = { xml: '<data><name>Karim</name></data>', title: 'Karim' };
        vault.beforeLock(() => vault.records.save(id, answers));
        vault.beforeLock(() => Promise.reject(new Error('this form is broken')));
        await vault.lock();
        expect(vault.unlocked).toBe(false);
        await expect(vault.records.open(id)).rejects.toMatchObject(code('locked'));
        await expect(vault.records.save(id, answers)).rejects.toMatchObject(code('locked'));
        const again = await open();
        await again.unlock(goodPin);
        expect((await again.records.open(id)).title).toBe('Karim');
    });
});

describe('what lies on the disk', () => {
    const secret = 'MARKER-9f3a';

    async function fill(vault: Vault): Promise<string> {
        await addForm(vault, 'form-1', { ...aForm, name: `${secret} form` });
        const record = await newDraft(vault, {
            xml: `<data>${secret}</data>`,
            title: secret,
            place: { at: secret },
        });
        await vault.files.add(record, `${secret}.txt`, `text/${secret}`, new Blob([secret.repeat(200_000)]));
        await vault.library.setSetting('name', secret);
        const rows = [{ id: 'row-1', uuid: secret, label: secret, version: 1, at: 1, data: { age: secret } }];
        const blocks = await vault.rows.prepare(1, 1, new Map([['list-1', rows]]), []);
        const message = await vault.library.prepare('message', 'message-1', 1, {
            title: secret,
            body: secret,
        });
        await vault.db.write(['blocks', 'blockBodies', 'objects'], async (tx) => {
            await vault.rows.put(tx as never, blocks);
            await tx.objectStore('objects').put(message);
        });
        return record;
    }

    it('says nothing without the key', async () => {
        const { vault, person } = await newStore();
        await fill(vault);
        const db = await openDB(vaultName(person));
        let seen = 0;
        for (const store of db.objectStoreNames) {
            for (const value of [...(await db.getAll(store)), ...(await db.getAllKeys(store))]) {
                expect(plainText(value)).not.toContain(secret);
                seen++;
            }
        }
        db.close();
        expect(seen).toBeGreaterThan(20);
    });

    it('opens nothing that was moved to another place', async () => {
        const { vault, open, addPerson } = await newStore();
        const a = await fill(vault);
        const b = await newDraft(vault);
        const swap = async (store: VaultStore, one: string, two: string, field: string) => {
            await vault.db.write([store], async (tx) => {
                const s = tx.objectStore(store) as unknown as {
                    get(k: string): Promise<Record<string, unknown>>;
                    put(v: unknown): Promise<unknown>;
                };
                const [x, y] = [await s.get(one), await s.get(two)];
                await s.put({ ...x, [field]: y[field] });
                await s.put({ ...y, [field]: x[field] });
            });
        };
        await swap('bodies', a, b, 'box');
        await expect(vault.records.open(a)).rejects.toMatchObject(code('damaged'));
        await swap('bodies', a, b, 'box');
        expect((await vault.records.open(a)).title).toBe(secret);
        await swap('records', a, b, 'box');
        expect((await vault.records.list('draft')).map((r) => [r.title, r.damaged])).toEqual([
            ['', true],
            ['', true],
        ]);
        await swap('records', a, b, 'box');

        // The same value in the store of another person on the same device.
        const other = await open(await addPerson('person-2'));
        await other.unlock(goodPin);
        await addForm(other);
        const theirs = await newDraft(other);
        const box = await vault.db.read(['bodies'], (tx) => tx.objectStore('bodies').get(a));
        await other.db.write(['bodies'], (tx) =>
            tx.objectStore('bodies').put({ id: theirs, box: box?.box as never }),
        );
        await expect(other.records.open(theirs)).rejects.toMatchObject(code('damaged'));
    });

    it('notices pieces of a file that are missing, moved, cut off or changed', async () => {
        const { vault } = await newStore();
        await addForm(vault);
        const record = await newDraft(vault);
        const file = await vault.files.add(record, 'a.bin', 'video/mp4', new Blob([madeUp(3 * chunkSize)]));
        const whole = await vault.db.read(['chunks', 'files'], async (tx) => ({
            chunks: await tx.objectStore('chunks').getAll(),
            row: await tx.objectStore('files').get(file.id),
        }));
        const chunks = whole.chunks as [never, never, never];
        const attempts: [string, () => Promise<unknown>][] = [
            ['missing', () => write((s) => s.delete([file.id, 1]))],
            [
                'moved',
                () =>
                    write(async (s) => {
                        await s.put(chunks[1], [file.id, 0]);
                        await s.put(chunks[0], [file.id, 1]);
                    }),
            ],
            [
                'changed',
                () =>
                    write((s) =>
                        s.put(
                            new Uint8Array(chunks[1]).map((b, i) => (i === 99 ? b ^ 1 : b)),
                            [file.id, 1],
                        ),
                    ),
            ],
            [
                'cut off',
                () =>
                    vault.db.write(['files'], (tx) =>
                        tx
                            .objectStore('files')
                            .put({ ...(whole.row as never as object), size: 2 * chunkSize } as never),
                    ),
            ],
        ];
        function write(
            work: (s: {
                put(v: Uint8Array<ArrayBuffer>, k: [string, number]): Promise<unknown>;
                delete(k: [string, number]): Promise<unknown>;
            }) => Promise<unknown>,
        ) {
            return vault.db.write(['chunks'], (tx) => work(tx.objectStore('chunks')));
        }
        for (const [, damage] of attempts) {
            await damage();
            await expect(vault.files.blob(file.id)).rejects.toMatchObject(code('damaged'));
            await vault.db.write(['chunks', 'files'], async (tx) => {
                for (const [n, c] of chunks.entries()) await tx.objectStore('chunks').put(c, [file.id, n]);
                await tx.objectStore('files').put(whole.row as never);
            });
            expect((await vault.files.blob(file.id)).size).toBe(3 * chunkSize);
        }
    });
});

/** Everything in a value that could be read as text. */
function plainText(value: unknown): string {
    if (value instanceof Uint8Array) return new TextDecoder('latin1').decode(value);
    if (Array.isArray(value)) return value.map(plainText).join('\n');
    if (typeof value === 'object' && value !== null) return Object.values(value).map(plainText).join('\n');
    return String(value);
}

describe('files', () => {
    it.each([0, 1, chunkSize - 1, chunkSize, chunkSize + 1, 2.5 * chunkSize])(
        'come back as they were: %d bytes',
        async (size) => {
            const { vault } = await newStore();
            await addForm(vault);
            const record = await newDraft(vault);
            const data = madeUp(size);
            const file = await vault.files.add(record, 'photo.jpg', 'image/jpeg', new Blob([data]));
            const [listed] = await vault.files.list(record);
            expect(listed).toEqual(file);
            expect(listed).toMatchObject({ name: 'photo.jpg', type: 'image/jpeg', size, complete: true });
            const blob = await vault.files.blob(file.id);
            expect(blob.type).toBe('image/jpeg');
            expect(await sha256(await bytesOf(blob))).toBe(await sha256(data));
        },
    );

    it('replace a file of the same name, whatever its case', async () => {
        const { vault } = await newStore();
        await addForm(vault);
        const record = await newDraft(vault);
        await vault.files.add(record, 'Photo.jpg', 'image/jpeg', new Blob(['one']));
        await vault.files.add(record, 'sound.m4a', 'audio/mp4', new Blob(['sound']));
        await vault.files.add(record, 'photo.JPG', 'image/jpeg', new Blob(['two']));
        const files = await vault.files.list(record);
        expect(files.map((f) => f.name)).toEqual(['photo.JPG', 'sound.m4a']);
        expect(await (await vault.files.blob(files[0]?.id as string)).text()).toBe('two');
        const left = await vault.db.read(['chunks'], (tx) => tx.objectStore('chunks').count());
        expect(left).toBe(2);
    });

    it.each(['', '.hidden', 'a/b', 'a\\b', 'a\u0000', 'a\nb', '\u0085', 'x'.repeat(201)])(
        'may not be called %j',
        async (name) => {
            const { vault } = await newStore();
            await addForm(vault);
            const record = await newDraft(vault);
            await expect(vault.files.add(record, name, '', new Blob(['a']))).rejects.toMatchObject(
                code('bad_file_name'),
            );
        },
    );

    it('may have names in any script, up to 200 characters', async () => {
        const { vault } = await newStore();
        await addForm(vault);
        const record = await newDraft(vault);
        const names = ['ছবি.jpg', '😀'.repeat(200)].sort();
        for (const name of names) await vault.files.add(record, name, '', new Blob(['a']));
        expect((await vault.files.list(record)).map((f) => f.name).sort()).toEqual(names);
    });

    it('go only into drafts that exist', async () => {
        const { vault } = await newStore();
        await expect(vault.files.add('nothing', 'a.jpg', '', new Blob(['a']))).rejects.toMatchObject(
            code('not_a_draft'),
        );
        expect(await vault.db.read(['files'], (tx) => tx.objectStore('files').count())).toBe(0);
        expect(await vault.db.read(['chunks'], (tx) => tx.objectStore('chunks').count())).toBe(0);
    });
});

describe('drafts', () => {
    it('are saved, listed newest first, opened again and discarded', async () => {
        const { vault, open, place } = await newStore();
        await addForm(vault);
        const a = await newDraft(vault);
        place.forward(1000);
        const b = await newDraft(vault, { title: 'Karim' });
        place.forward(1000);
        await vault.records.save(a, { xml: '<data>later</data>', title: 'Rahima again', place: ['page', 3] });
        await vault.files.add(a, 'a.jpg', 'image/jpeg', new Blob(['a']));

        const again = await open();
        await again.unlock(goodPin);
        expect((await again.records.list('draft')).map((r) => r.title)).toEqual(['Rahima again', 'Karim']);
        expect(await again.records.open(a)).toMatchObject({
            xml: '<data>later</data>',
            place: ['page', 3],
            summary: { state: 'draft', form: 'form-1', replaces: '' },
        });

        await again.records.discard(a);
        await again.records.discard(a);
        expect((await vault.records.list('draft')).map((r) => r.id)).toEqual([b]);
        expect(await vault.files.list(a)).toEqual([]);
        await expect(vault.records.open(a)).rejects.toMatchObject(code('not_found'));
        await expect(vault.records.save(a, { xml: '', title: '' })).rejects.toMatchObject(code('not_found'));
    });

    it('need a form that is open and a version that is here', async () => {
        const { vault } = await newStore();
        await expect(newDraft(vault)).rejects.toMatchObject(code('form_closed'));
        await addForm(vault, 'form-1', { ...aForm, state: 'closing' });
        await expect(newDraft(vault)).rejects.toMatchObject(code('form_closed'));
        await addForm(vault);
        await expect(newDraft(vault, { version: 'unknown' })).rejects.toMatchObject(code('form_not_ready'));
    });

    it('are worked on in one tab at a time', async () => {
        const { vault, open } = await newStore();
        await addForm(vault);
        const id = await newDraft(vault);
        const other = await open();
        const release = await vault.records.hold(id);
        await expect(other.records.hold(id)).rejects.toMatchObject(code('open_elsewhere'));
        release();
        // The lock is free a moment later.
        for (let tries = 0; ; tries++) {
            try {
                (await other.records.hold(id))();
                break;
            } catch (e) {
                if (tries > 50) throw e;
                await new Promise((r) => setTimeout(r, 5));
            }
        }
    });
});

describe('a record whose heading cannot be read any more', () => {
    async function withOneBroken() {
        const store = await newStore();
        const { vault, place } = store;
        await addForm(vault);
        const broken = await newDraft(vault, { title: 'Broken' });
        place.forward(1000);
        const good = await newDraft(vault, { title: 'Good' });
        await vault.db.write(['records'], async (tx) => {
            const row = await tx.objectStore('records').get(broken);
            if (!row) return;
            const box = row.box.slice();
            box[20] = (box[20] as number) ^ 1;
            await tx.objectStore('records').put({ ...row, box });
        });
        return { ...store, broken, good };
    }

    it('stands in the list as damaged, and all others can be used', async () => {
        const { vault, broken, good } = await withOneBroken();
        const list = await vault.records.list('draft');
        expect(list.map((r) => [r.id, r.title, r.damaged])).toEqual([
            [good, 'Good', false],
            [broken, '', true],
        ]);
        expect((await vault.records.open(good)).title).toBe('Good');
        await vault.records.save(good, { xml: '<data/>', title: 'Better' });
        const next = await newDraft(vault, { title: 'Next' });
        expect((await vault.records.open(next)).summary.damaged).toBe(false);
        await expect(vault.records.open(broken)).rejects.toMatchObject(code('damaged'));
        await vault.records.discard(broken);
        expect((await vault.records.list('draft')).map((r) => r.id).sort()).toEqual([good, next].sort());
    });
});

describe('several tabs and people', () => {
    it('tells the other tabs of the same person what changed', async () => {
        const { vault, open, addPerson } = await newStore();
        await addForm(vault);
        const same = await open();
        const other = await open(await addPerson('person-2'));
        const heard: string[] = [];
        same.subscribe((t) => heard.push(...t.map((x) => `same ${x}`)));
        other.subscribe((t) => heard.push(...t.map((x) => `other ${x}`)));
        await newDraft(vault);
        for (let i = 0; i < 100 && heard.length === 0; i++) await new Promise((r) => setTimeout(r, 5));
        expect(heard).toEqual(['same records']);
    });

    it('locks one person in every tab', async () => {
        const { vault, open, addPerson } = await newStore();
        const same = await open();
        const other = await open(await addPerson('person-2'));
        await same.unlock(goodPin);
        await other.unlock(goodPin);
        await vault.lockEverywhere();
        for (let i = 0; i < 100 && same.unlocked; i++) await new Promise((r) => setTimeout(r, 5));
        expect([vault.unlocked, same.unlocked, other.unlocked]).toEqual([false, false, true]);
    });
});

describe('lists', () => {
    const row = (n: number, more: Partial<PulledRow> = {}): PulledRow => ({
        id: `row-${String(n).padStart(6, '0')}`,
        uuid: `name-${n}`,
        label: `Person ${n} of Village ${n % 700}`,
        version: 1,
        at: 1_000 + n,
        data: {
            age: String(20 + (n % 60)),
            village: `Village ${n % 700}`,
            note: `Note "${n}", with a comma`,
        },
        ...more,
    });

    /** Stores one page of changes as a pull does. */
    async function page(
        vault: Vault,
        put: PulledRow[],
        gone: string[] = [],
        list = 'list-1',
        generation = 1,
    ) {
        const pull = await vault.db.read(['meta'], (tx) => tx.objectStore('meta').get('pull'));
        const { nextBlock } = (pull ?? { nextBlock: 1 }) as { nextBlock: number };
        const blocks = await vault.rows.prepare(
            nextBlock,
            generation,
            new Map(put.length > 0 ? [[list, put]] : []),
            gone,
        );
        await vault.db.write(['meta', 'blocks', 'blockBodies'], async (tx) => {
            await vault.rows.put(tx as never, blocks);
            await tx.objectStore('meta').put(
                {
                    cursor: 'c',
                    generation,
                    resetting: false,
                    resetAt: 0,
                    whole: true,
                    nextBlock: blocks.next,
                },
                'pull',
            );
        });
    }

    it('show the newest copy of each row', async () => {
        const { vault } = await newStore();
        await page(vault, [row(1), row(2), row(3)]);
        await page(vault, [row(2, { label: 'changed', version: 2, data: { age: '33' } }), row(4)]);
        await page(vault, [], ['row-000003', 'unknown']);
        await page(vault, [row(1, { label: 'elsewhere' })], [], 'list-2');
        const view = await vault.rows.list('list-1');
        expect(view.uuids()).toEqual(['name-1', 'name-4', 'name-2']);
        expect(view.size).toBe(3);
        expect(view.has('name-3')).toBe(false);
        expect(await view.get('name-3')).toBeNull();
        expect(await vault.rows.row('list-1', 'name-2')).toEqual({
            uuid: 'name-2',
            at: 1002,
            label: 'changed',
            version: 2,
            trunk: 2,
            data: { age: '33' },
        });
        expect(view.names().filter((r) => r.label.startsWith('Person 1 '))).toEqual([
            { uuid: 'name-1', label: 'Person 1 of Village 1' },
        ]);
        await page(vault, [row(3, { label: 'back again' })]);
        expect((await vault.rows.row('list-1', 'name-3'))?.label).toBe('back again');
        expect((await vault.rows.list('unknown')).size).toBe(0);
    });

    it('are written as the CSV file that forms expect', async () => {
        const { vault } = await newStore();
        await page(vault, [
            row(2, { label: 'রহিমা', data: { age: '5' } }),
            row(1),
            row(3, { data: { village: 'line\nbreak' } }),
        ]);
        const csv = await vault.rows.csv('list-1', aList.properties);
        const branch = /,1,1,([0-9a-f-]{36}),/.exec(csv)?.[1] ?? '';
        expect(branch).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-a[0-9a-f]{3}-[0-9a-f]{12}$/);
        expect(csv).toBe(
            [
                'name,label,__version,__trunkVersion,__branchId,age,village',
                `name-1,Person 1 of Village 1,1,1,${branch},21,Village 1`,
                `name-3,Person 3 of Village 3,1,1,${branch},,"line\nbreak"`,
                `name-2,রহিমা,1,1,${branch},5,`,
                '',
            ].join('\r\n'),
        );
        expect(await vault.rows.csv('list-1', ['note'])).toContain('"Note ""1"", with a comma"');
        expect(await vault.rows.csv('list-1', ['constructor'])).toContain(
            `\r\nname-1,Person 1 of Village 1,1,1,${branch},\r\n`,
        );
        expect(await vault.rows.csv('empty', ['a,b'])).toBe(
            'name,label,__version,__trunkVersion,__branchId,"a,b"\r\n',
        );
    });

    it('are ordered by label and then by ID, by the numbers of their characters', async () => {
        const { vault } = await newStore();
        const labels = ['b', 'a', 'Z', '', 'a', '\u{1f33e}', '\uffee', 'ab'];
        await page(
            vault,
            labels.map((label, i) => row(9 - i, { label })),
        );
        const view = await vault.rows.list('list-1');
        expect(view.uuids().map((uuid) => uuid.slice(5))).toEqual(
            // The emoji has the largest number, although its first half looks smaller to JavaScript.
            ['6', '7', '5', '8', '2', '9', '3', '4'],
        );
    });

    it('are ordered by the alphabet when a letter has a dot below', async () => {
        const { vault } = await newStore();
        const names = ['রাশেদ', 'রা\u09dfহান', 'রানা', 'রা\u09af\u09bcনা'];
        await page(
            vault,
            names.map((label, i) => row(i, { label })),
        );
        const view = await vault.rows.list('list-1');
        // As the names are kept, their letter য় would stand behind শ.
        expect(view.names().map((r) => names.indexOf(r.label))).toEqual([2, 3, 1, 0]);
    });

    it('stay small although they change often', async () => {
        const { vault } = await newStore();
        const all = Array.from({ length: 1500 }, (_, i) => row(i));
        await page(vault, all);
        for (let i = 0; i < 40; i++) {
            await page(
                vault,
                [row(i, { label: `changed ${i}`, version: 2 })],
                [`row-${String(1000 + i).padStart(6, '0')}`],
            );
            await vault.rows.tidy();
        }
        // One that was removed and came back must not be removed again by tidying.
        await page(vault, [row(1000, { label: 'back' })]);
        await vault.rows.tidy();
        const blocks = await vault.db.read(['blocks'], (tx) => tx.objectStore('blocks').getAllKeys());
        const bodies = await vault.db.read(['blockBodies'], (tx) =>
            tx.objectStore('blockBodies').getAllKeys(),
        );
        expect(blocks.length).toBeLessThan(30);
        expect(bodies).toEqual(blocks.filter(([list]) => list !== ''));
        const view = await vault.rows.list('list-1');
        expect(view.size).toBe(1500 - 39);
        expect((await view.get('name-39'))?.label).toBe('changed 39');
        expect((await view.get('name-40'))?.label).toBe('Person 40 of Village 40');
        expect((await view.get('name-1000'))?.label).toBe('back');
        expect(await view.get('name-1001')).toBeNull();
    });

    it('go on working when another tab tidies them', async () => {
        const { vault, open } = await newStore();
        for (let i = 0; i < 14; i++) await page(vault, [row(i)]);
        const other = await open();
        await other.unlock(goodPin);
        await other.rows.list('list-1');
        await vault.rows.tidy();
        expect(await vault.db.read(['blocks'], (tx) => tx.objectStore('blocks').count())).toBe(1);
        expect((await other.rows.row('list-1', 'name-5'))?.label).toBe('Person 5 of Village 5');
    });

    it('may have 50,000 rows', async () => {
        const { vault, open } = await newStore();
        const total = 50_000;
        const times: Record<string, number> = {};
        const timed = async <T>(what: string, work: () => Promise<T>): Promise<T> => {
            const start = performance.now();
            const result = await work();
            times[what] = Math.round(performance.now() - start);
            return result;
        };
        await timed('store', async () => {
            for (let n = 0; n < total; n += 1000)
                await page(
                    vault,
                    Array.from({ length: 1000 }, (_, i) => row(n + i)),
                );
        });
        const again = await open();
        await again.unlock(goodPin);
        const view = await timed('open', () => again.rows.list('list-1'));
        expect(view.size).toBe(total);
        const found = await timed('get', () => view.get('name-34567'));
        expect(found?.uuid).toBe('name-34567');
        const lines = await timed('lines', () => view.lines(['village', 'nothing']));
        expect(lines.length).toBe(total);
        expect(lines.filter((l) => l.values[0] === 'Village 699').length).toBe(71);
        const csv = await timed('csv', () => again.rows.csv('list-1', ['age', 'village', 'note']));
        expect(csv.split('\r\n').length).toBe(total + 2);
        (globalThis as { timings?: unknown }).timings = times;
    }, 120_000);
});

describe('keeping order', () => {
    it('sweeps up what a closed tab left half done, and nothing else', async () => {
        const { vault, open } = await newStore();
        await addForm(vault);
        const record = await newDraft(vault);
        await vault.files.add(record, 'kept.jpg', '', new Blob(['kept']));
        await vault.files.begin('library-file', 'library', { name: 'l', type: '' }, 10);
        await vault.files.begin('half', record, { name: 'h', type: '' }, 10);
        await vault.files.append('half', utf8('12345'));
        await vault.files.begin('orphan', 'no-such-record', { name: 'o', type: '' }, 1);
        await vault.files.append('orphan', utf8('1'));
        await vault.db.write(['sealed'], async (tx) => {
            for (const n of [0, 1, 2])
                await tx.objectStore('sealed').put(utf8('x'), ['no-such-package', 0, n]);
        });
        const again = await open();
        await again.unlock(goodPin);
        const left = await again.db.read(['files', 'chunks', 'sealed'], async (tx) => ({
            files: (await tx.objectStore('files').getAll()).map((f) => f.owner).sort(),
            chunks: await tx.objectStore('chunks').count(),
            sealed: await tx.objectStore('sealed').count(),
        }));
        expect(left).toEqual({ files: [record, 'library'].sort(), chunks: 1, sealed: 0 });
    });

    it('says so when a newer version of the app has changed the store', async () => {
        const { open, addPerson } = await newStore();
        const person = await addPerson('person-3');
        (await openDB(vaultName(person), 99)).close();
        const vault = await open(person);
        await expect(vault.unlock(goodPin)).rejects.toMatchObject(code('app_too_old'));
    });

    it('opens its database again when the browser has closed it', async () => {
        const { vault } = await newStore();
        await vault.library.setSetting('a', 1);
        await vault.db.close();
        expect(await vault.library.setting('a')).toBe(1);
    });

    it('knows whether the browser may delete everything', async () => {
        const state = await storageState();
        expect(['safe', 'may_be_cleared', 'seven_days']).toContain(state.risk);
        await ensureRoom(1000);
        if (state.free !== undefined)
            await expect(ensureRoom(state.free)).rejects.toMatchObject(code('storage_full'));
    });
});
