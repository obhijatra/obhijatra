// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Storage can spoil a single thing. That may cost this one, and never what lies next to it.
import { randomBytes } from 'node:crypto';
import { describe, expect, it, vi } from 'vitest';
import type { FormItem } from '@/device/sync/messages';
import { type VaultStore, openRegistry } from '@/device/vault/schema';
import { library } from '@/device/vault/files';
import { Field, at, noNetwork } from './field';
import type { FakeServer } from './server';
import { goodPin } from './shared/place';

const minute = 60_000;

type Row = { box: Uint8Array<ArrayBuffer> };

/** Changes one byte of every row that is chosen. Returns how many there were. */
const spoil = (f: Field, store: VaultStore, which: (row: never) => boolean = () => true) =>
    f.do(() =>
        f.vault.db.write([store], async (tx) => {
            let n = 0;
            const all = tx.objectStore(store) as unknown as { openCursor(): Promise<Cursor | null> };
            for (let c = await all.openCursor(); c; c = await c.continue()) {
                if (!which(c.value as never)) continue;
                const box = c.value.box.slice();
                box[box.length - 1] = (box[box.length - 1] as number) ^ 1;
                await c.update({ ...c.value, box });
                n++;
            }
            return n;
        }),
    );
interface Cursor {
    value: Row;
    update(row: Row): Promise<unknown>;
    continue(): Promise<Cursor | null>;
}

const xform = `<h:html xmlns="http://www.w3.org/2002/xforms" xmlns:h="http://www.w3.org/1999/xhtml" xmlns:entities="http://www.opendatakit.org/xforms/entities"><h:head><model entities:entities-version="2024.1.0"><instance><data id="visit"><name/><meta><instanceID/><entity dataset="people" create="1" id=""><label/></entity></meta></data></instance><bind nodeset="/data/name" type="string" entities:saveto="village"/></model></h:head><h:body/></h:html>`;
const visit = (instance: string) =>
    `<data><name>Test</name><meta><instanceID>${instance}</instanceID><entity dataset="people" create="1" id="${crypto.randomUUID()}"><label>New</label></entity></meta></data>`;

/** Everything that a server has to tell: two forms, one of which changes a list. */
function fill(s: FakeServer): void {
    s.addForm('form-1', { attachments: [{ name: 'people.csv', list: 'list-1' }] }, xform);
    s.addForm('form-2');
    s.put('project', 'project-1', { name: 'Test project', capabilities: [] });
    s.put('account', 'account-1', { name: 'Test Collector' });
    s.put('message', 'message-1', { subject: 'Test', body: 'Test', from: 'Office', sent_at: s.now });
    for (const [id, name] of [
        ['list-1', 'people'],
        ['list-2', 'houses'],
    ] as const) {
        s.put('list', id, { project: 'project-1', name, title: name, properties: ['village'] });
        s.put('entity', `row-${id}`, {
            list: id,
            uuid: crypto.randomUUID(),
            label: 'First',
            version: 1,
            owner: '',
            data: { village: 'Test' },
        });
    }
}

const labels = async (f: Field, list = 'list-1') => {
    const view = await f.do(() => f.vault.rows.list(list));
    return view.uuids().map((id) => view.find('').find((r) => r.uuid === id)?.label);
};

describe('one damaged thing', () => {
    it.each(['site', 'account', 'project', 'form', 'list', 'submission', 'message'])(
        'of the kind %s stops nothing, and comes again with the news',
        async (kind) => {
            const f = await Field.ready(fill);
            await f.record({ form: 'form-2' });
            await f.sync();
            await f.sync();
            const name = { form: 'form-1', list: 'list-1' }[kind];
            const damaged = (r: { kind: string; id: string }) => r.kind === kind && (!name || r.id === name);
            const all = () => f.do(() => f.vault.library.all(kind));
            const whole = (await all()).length;
            expect(await spoil(f, 'objects', damaged)).toBe(1);
            expect(await all()).toHaveLength(whole - 1);
            expect(await f.states()).toEqual(['sent']);
            const next = await f.record({ form: 'form-2', files: { 'a.jpg': 'photo' } });
            await f.sync();
            await f.sync();
            expect(f.server.records.has(next.instance)).toBe(true);
            expect(f.state).toMatchObject({ unsent: 0, error: null });
            expect(await all()).toHaveLength(kind === 'submission' ? whole + 1 : whole);
            expect((await f.do(() => f.vault.library.forms())).map((x) => x.ready)).toEqual([
                'form-1-v1',
                'form-2-v1',
            ]);
            expect(await f.do(() => f.vault.records.list('sent'))).toMatchObject([
                { gone: false },
                { gone: false },
            ]);
        },
    );

    it('version of a form leaves the other forms, and comes again', async () => {
        const f = await Field.ready(fill);
        await spoil(f, 'versions', (r: { id: string }) => r.id === 'form-1-v1');
        const ready = async () => (await f.do(() => f.vault.library.forms())).map((x) => x.ready);
        expect(await ready()).toEqual([null, 'form-2-v1']);
        await f.sync();
        expect(await ready()).toEqual(['form-1-v1', 'form-2-v1']);
        expect(f.state).toMatchObject({ error: null, formFilesMissing: 0 });
    });

    it.each(['blocks', 'blockBodies'] as const)(
        'part of a list (%s) closes only this list until it has come again',
        async (store) => {
            const f = await Field.ready(fill);
            await spoil(f, store, (r: { list: string }) => r.list === 'list-1');
            const csv = (list: string) => f.do(() => f.vault.rows.csv(list, []));
            await expect(csv('list-1')).rejects.toMatchObject({ code: 'damaged' });
            expect(await csv('list-2')).toContain('First');
            // A record that adds a row to it can be finished: the server makes the row.
            const { instance } = await f.record({ xml: visit });
            await f.sync();
            await f.sync();
            expect(f.server.records.has(instance)).toBe(true);
            expect(await csv('list-1')).toContain('First');
            expect(f.state.error).toBe(null);
        },
    );

    it('change of a list that was made here is left out, and the list stays open', async () => {
        const f = await Field.ready(fill);
        f.world.network = noNetwork;
        await f.record({ xml: visit });
        expect(await labels(f)).toEqual(['First', 'New']);
        await f.reopen({ unlock: true });
        expect(await spoil(f, 'changes')).toBe(1);
        expect(await labels(f)).toEqual(['First']);
        await f.record({ xml: visit });
        expect(await labels(f)).toEqual(['First', 'New']);
    });

    it('setting counts as not set', async () => {
        const f = await Field.ready();
        await f.do(() => f.vault.library.setSetting('language|form-1', 'bn'));
        await f.do(() =>
            f.vault.db.write(['meta'], (tx) =>
                tx.objectStore('meta').put(new Uint8Array(40), 'setting:language|form-1'),
            ),
        );
        expect(await f.do(() => f.vault.library.setting('language|form-1'))).toBe(undefined);
    });

    it('beginning of a file of a form is fetched anew', async () => {
        const f = await Field.ready();
        const film = randomBytes(1_500_000);
        const file = f.server.addFile(film);
        f.server.addForm('form-1', { attachments: [{ name: 'film.mp4', type: '', ...file }] });
        f.between(at('GET', '/blobs/', () => noNetwork));
        await f.sync();
        await f.do(async () => {
            const { files, db } = f.vault;
            const id = await files.idFor(file.sha256);
            await files.begin(id, library, { name: 'film.mp4', type: '' }, file.size);
            await files.append(id, new Uint8Array(film.subarray(0, 600_000)));
            await db.write(['chunks'], (tx) =>
                tx.objectStore('chunks').put(new Uint8Array(600_040), [id, 0]),
            );
        });
        f.direct();
        const { instance } = await f.record({ files: { 'a.jpg': randomBytes(2_000_000) } });
        await f.fast();
        for (let i = 0; i < 3; i++) await f.sync();
        expect(f.server.records.has(instance)).toBe(true);
        expect(f.state).toMatchObject({ formFilesMissing: 0, error: null });
    });

    it('set of accepted keys is asked for again, and nothing is sealed for the server instead', async () => {
        const secret = (s: FakeServer) =>
            s.addForm('secret', { encryption: { mode: 'e2ee', recipients: [s.recipient] } });
        const f = await Field.ready((s) => {
            s.addForm('form-1');
            secret(s);
        });
        await f.accept('secret');
        const registry = openRegistry();
        await registry.write(['accepted'], async (tx) => {
            const [row] = await tx.objectStore('accepted').getAll();
            if (row) await tx.objectStore('accepted').put({ ...row, box: new Uint8Array(40) });
        });
        const question = async () =>
            (await f.do(() => f.vault.library.form('secret')))?.sealingQuestion ?? null;
        expect(await question()).toBe('first');
        await expect(f.draft({ form: 'secret' })).rejects.toMatchObject({ code: 'keys_not_accepted' });
        // The server says that it may read the records now.
        const now = await f.do(() => f.vault.library.one<FormItem>('form', 'secret'));
        f.server.put('form', 'secret', { ...now, encryption: { mode: 'sealed' } });
        await f.sync();
        expect(await question()).toBe('opened');
        await expect(f.draft({ form: 'secret' })).rejects.toMatchObject({ code: 'keys_not_accepted' });
        await f.accept('secret');
        await f.draft({ form: 'secret' });
        expect(await question()).toBe('');
    });

    it('name of a person keeps nobody from the lock screen', async () => {
        const f = await Field.ready();
        await openRegistry().write(['people'], async (tx) => {
            const [row] = await tx.objectStore('people').getAll();
            if (row) await tx.objectStore('people').put({ ...row, names: new Uint8Array(40) });
        });
        await f.reopen({ unlock: false });
        expect(await f.do(() => f.device.people())).toMatchObject([
            { id: f.person, name: '', leftover: false },
        ]);
        await f.do(() => f.vault.unlock(goodPin));
        expect(f.vault.unlocked).toBe(true);
    });
});

describe('what has been done already', () => {
    it('a store that is open stays open when nothing more can be noted', async () => {
        const f = await Field.ready();
        await f.reopen({ unlock: false });
        await f.do(() =>
            f.vault.db.write(['meta'], (tx) => tx.objectStore('meta').delete('setting:pin-length')),
        );
        // The wrong tries are counted elsewhere, and without that count nobody may try.
        f.tab.full = (store) => store !== 'people';
        await f.do(() => f.vault.unlock(goodPin));
        expect(f.vault.unlocked).toBe(true);
    });

    it('a new PIN counts although its length could not be noted', async () => {
        const f = await Field.ready();
        f.tab.full = (store) => store === 'meta';
        await f.do(() => f.vault.changePin(goodPin, '9152637'));
        f.tab.full = () => false;
        await f.reopen({ unlock: false });
        await f.do(() => f.vault.unlock('9152637'));
        expect(f.vault.unlocked).toBe(true);
    });

    it('a code that was used is not lost when the store cannot be made', async () => {
        const f = await Field.ready();
        const { readLink } = await import('@/device/sync/link');
        const link = readLink(f.server.link(f.server.newCode()));
        const { id } = await f.do(() => f.device.enrol(link));
        f.tab.full = (store) => store === 'meta';
        const make = () => f.do(() => f.device.createVault(id, goodPin));
        await expect(make()).rejects.toMatchObject({ code: 'storage_full' });
        expect(await f.do(() => f.device.people())).toHaveLength(1);
        expect(await f.do(() => f.device.unfinished())).toHaveLength(1);
        f.tab.full = () => false;
        const engine = await make();
        expect(engine.vault.unlocked).toBe(true);
        expect(await f.do(() => f.device.unfinished())).toHaveLength(0);
    });
});

describe('records in the store of an earlier enrolment', () => {
    /** The server was set up again and knows nobody; the person has joined once more. */
    async function joinedAgain() {
        const f = await Field.ready();
        const account = [...f.server.devices.values()][0]?.account;
        f.world.network = noNetwork;
        const [bad, good] = [await f.record({ files: { 'a.jpg': 'photo' } }), await f.record()];
        const draft = await f.draft();
        const old = f.vault;
        const again = async () => {
            f.direct();
            f.server.restore({ forms: true });
            await f.sync();
            await f.join(account);
        };
        return { f, bad, good, draft, old, again };
    }

    it('move although one of them cannot be read, and all engines start', async () => {
        const { f, bad, good, old, again } = await joinedAgain();
        const [p] = await f.do(() =>
            old.db.read(['outbox'], (tx) => tx.objectStore('outbox').index('record').getAll(bad.id)),
        );
        const { get } = IDBObjectStore.prototype;
        const fault = vi.spyOn(IDBObjectStore.prototype, 'get').mockImplementation(function (
            this: IDBObjectStore,
            key,
        ) {
            if (this.name === 'sealed' && Array.isArray(key) && key[0] === p?.bytes)
                throw new DOMException('', 'UnknownError');
            return get.call(this, key);
        });
        try {
            await again();
            await f.sync();
            expect([...f.server.records.keys()]).toEqual([good.instance]);
            await f.reopen({ unlock: true });
            await f.sync();
        } finally {
            fault.mockRestore();
        }
        await f.reopen({ unlock: true });
        await f.sync();
        await f.sync();
        expect(f.server.records.has(bad.instance)).toBe(true);
    });

    it('are brought over but for the damaged one, which stays where it is', async () => {
        const { f, draft, old, again } = await joinedAgain();
        const damaged = await f.draft();
        await spoil(f, 'records', (r: { id: string }) => r.id === damaged.id);
        await again();
        await f.do(() => f.device.openEarlier(old.person, goodPin));
        const bring = () => f.do(() => f.device.bringOver(old.person, f.person));
        await expect(bring()).rejects.toMatchObject({ code: 'damaged' });
        expect((await f.do(() => f.vault.records.list('draft'))).map((r) => r.id)).toEqual([draft.id]);
        expect(await f.do(() => f.device.earlier(f.person))).toMatchObject([{ drafts: 1, canOpen: true }]);
    });
});

it('lets the device rest while nothing at all can be read', async () => {
    const f = await Field.ready();
    const { getAll } = IDBObjectStore.prototype;
    let reads = 0;
    const read = vi.spyOn(IDBObjectStore.prototype, 'getAll').mockImplementation(function (
        this: IDBObjectStore,
        ...args
    ) {
        if (this.name !== 'outbox') return getAll.apply(this, args);
        reads++;
        throw new DOMException('', 'UnknownError');
    });
    try {
        // The app has just been opened, so not even the connection has been looked at.
        await f.reopen({ unlock: false });
        reads = 0;
        await f.world.pass(100);
        expect(reads).toBeLessThan(10);
        await f.world.pass(minute);
        expect(reads).toBeGreaterThan(0);
        expect(reads).toBeLessThan(20);
    } finally {
        read.mockRestore();
    }
});
