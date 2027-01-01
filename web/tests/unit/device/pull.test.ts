// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { randomBytes, randomUUID } from 'node:crypto';
import { describe, expect, it } from 'vitest';
import type { MessageItem, ProjectItem } from '@/device/sync/messages';
import { getMeta } from '@/device/vault/context';
import { Field, type Net, answer, at, loseAnswer, noNetwork, times } from './field';
import { type FakeServer, TestKey, sha256 } from './server';

const listForm = {
    attachments: [{ name: 'people.csv', list: 'list-1' }],
};

function addList(s: FakeServer, id = 'list-1'): void {
    s.put('list', id, {
        project: 'project-1',
        name: 'people',
        title: 'People',
        properties: ['age', 'village'],
    });
}

/** The row's ID in forms; the server calls it by another one between itself and a device. */
const uuidOf = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;

function addRow(s: FakeServer, n: number, more: object = {}, list = 'list-1'): void {
    s.put('entity', `row-${n}`, {
        list,
        uuid: uuidOf(n),
        label: `Person ${n}`,
        version: 1,
        owner: '',
        data: { age: '30', village: 'Test' },
        ...more,
    });
}

const pullState = (f: Field) =>
    f.do(() => f.vault.db.read(['meta'], (tx) => getMeta(tx.objectStore('meta'), 'pull')));

/** Without the number of the pull: one that was broken off goes on under its number. */
const reached = async (f: Field) => ({ ...(await pullState(f)), number: 0, open: false });

const readBody = async (r: Response) => ({
    body: Buffer.from(await r.arrayBuffer()),
    headers: r.headers,
    status: r.status,
});

describe('pulling', () => {
    it('stores what the server sends and takes back', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1');
            s.put('project', 'project-1', { name: 'Health', description: '', colour: '#336699' });
            s.put('message', 'm-1', { title: 'Hello', body: 'Welcome', from: 'Office', at: 1 });
        });
        const { library } = f.vault;
        expect((await f.do(() => library.one<ProjectItem>('project', 'project-1')))?.name).toBe('Health');
        expect(await f.do(() => library.unread())).toEqual(['m-1']);
        await f.do(() => library.markRead('m-1'));
        expect(await f.do(() => library.unread())).toEqual([]);
        const [form] = await f.do(() => library.forms());
        expect(form).toMatchObject({ id: 'form-1', ready: 'form-1-v1', missing: 0 });
        expect(await f.do(() => library.xform('form-1-v1'))).toBe('<h:html>made up</h:html>');
        expect(f.state).toMatchObject({
            locked: false,
            unsent: 0,
            error: null,
            formFilesMissing: 0,
            activity: 'idle',
        });
        expect(f.state.lastSync).toBe(f.world.now);

        f.server.put('message', 'm-1', { title: 'Hello', body: 'Changed', from: 'Office', at: 1 });
        f.server.put('message', 'm-2', { title: 'More', body: '', from: 'Office', at: 2 });
        f.server.delete('form', 'form-1');
        f.server.put('something-new', 'x', { from: 'a later version' });
        await f.sync();
        const messages = await f.do(() => library.all<MessageItem>('message'));
        expect(messages.map((m) => m.body || m.title).sort()).toEqual(['Changed', 'More']);
        expect(await f.do(() => library.unread())).toEqual(['m-2']);
        expect(await f.do(() => library.forms())).toEqual([]);
        expect(await f.do(() => library.all('something-new'))).toEqual([]);
        // Nothing uses the form's file any more.
        expect(await f.do(() => f.vault.db.read(['files'], (tx) => tx.objectStore('files').count()))).toBe(0);
    });

    it('goes on after a connection that broke between two pages', async () => {
        const f = await Field.ready();
        addList(f.server);
        for (let n = 0; n < 1000; n++) addRow(f.server, n);
        let pages = 0;
        f.between(
            at(
                'GET',
                '/pull',
                (next) =>
                    (...args) =>
                        ++pages >= 3 ? noNetwork(...args) : next(...args),
            ),
        );
        await f.sync();
        expect(f.state.error).toBe('no_connection');
        const some = (await f.do(() => f.vault.rows.list('list-1'))).size;
        expect(some).toBeGreaterThan(200);
        expect(some).toBeLessThan(1000);
        f.direct();
        await f.sync();
        expect((await f.do(() => f.vault.rows.list('list-1'))).size).toBe(1000);
        expect(f.state.error).toBeNull();
    });

    it('applies nothing from a page that this server did not make for this request', async () => {
        const f = await Field.ready();
        const before = await reached(f);
        f.server.put('message', 'm-1', { title: 'Hello', body: '', from: '', at: 1 });
        const stranger = TestKey.make();
        type Page = Awaited<ReturnType<typeof readBody>>;
        let earlier: Page | undefined;
        const faults: Record<string, (p: Page) => Page> = {
            'changed body': (p) => ({ ...p, body: Buffer.from(p.body.toString().replace('Hello', 'Hallo')) }),
            'no proof': (p) => ({ ...p, headers: new Headers() }),
            'signed by a stranger': (p) => ({
                ...p,
                headers: new Headers({ 'Obhijatra-Page': stranger.sign('page', { sha256: sha256(p.body) }) }),
            }),
            'made for an earlier request': (p) => {
                earlier ??= p;
                return earlier === p ? { ...p, headers: new Headers() } : earlier;
            },
        };
        for (const [name, fault] of Object.entries(faults)) {
            f.between(
                at('GET', '/pull', (next) => async (...args) => {
                    const p = fault(await readBody(await next(...args)));
                    return new Response(p.body, { status: p.status, headers: p.headers });
                }),
            );
            await f.sync();
            if (name.startsWith('made')) await f.sync();
            expect([name, f.state.error]).toEqual([name, 'bad_page']);
            expect(await reached(f)).toEqual(before);
            expect(await f.do(() => f.vault.library.all('message'))).toEqual([]);
            f.direct();
        }
        await f.sync();
        expect((await f.do(() => f.vault.library.all('message'))).length).toBe(1);
    });

    it.each([
        ['an item without data', { kind: 'form', id: 'x', op: 'put' }],
        ['a form without its file', { kind: 'form', id: 'x', op: 'put', data: { name: 'x' } }],
        [
            'a row without a list',
            { kind: 'entity', id: 'x', op: 'put', data: { uuid: 'x', label: 'x', version: 1, data: {} } },
        ],
        [
            'a row without its ID in forms',
            { kind: 'entity', id: 'x', op: 'put', data: { list: 'x', label: 'x', version: 1, data: {} } },
        ],
        ['an unknown operation', { kind: 'message', id: 'x', op: 'maybe', data: {} }],
        ['an item that is no object', 5],
    ])('refuses a page with %s, although it is signed', async (_name, item) => {
        const f = await Field.ready();
        const before = await reached(f);
        const [device] = f.server.devices.values();
        f.between(
            at('GET', '/pull', () => async (_tab, _url, init) => {
                const token = new Headers(init.headers).get('Obhijatra-Request') ?? '';
                const { j } = JSON.parse(Buffer.from(token.split('.')[1] ?? '', 'base64url').toString()) as {
                    j: string;
                };
                const page = {
                    v: 1,
                    site: f.server.id,
                    device: device?.id,
                    reset: false,
                    more: false,
                    cursor: 'x',
                    time: 1,
                    items: [item],
                };
                const body = JSON.stringify(page);
                return new Response(body, {
                    headers: {
                        'Obhijatra-Page': f.server.key.sign('page', {
                            sha256: sha256(body),
                            j,
                            device: device?.id,
                            iat: 1,
                        }),
                    },
                });
            }),
        );
        await f.sync();
        expect(f.state.error).toBe('bad_page');
        expect(await reached(f)).toEqual(before);
    });

    it('keeps the old state until a restart has ended, and records for ever', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1', listForm);
            addList(s);
            for (let n = 0; n < 300; n++) addRow(s, n);
            s.addForm('form-2', {}, 'another form');
            s.put('message', 'm-1', { title: 'Hello', body: '', from: '', at: 1 });
        });
        await f.draft();
        await f.record();
        await f.sync();
        await f.draft({ form: 'form-2' });
        f.world.network = noNetwork;
        await f.record({ form: 'form-2' });
        f.direct();
        const states = await f.states();
        expect(states.sort()).toEqual(['draft', 'draft', 'sent', 'waiting']);

        f.server.startAgain((c) => c.id === 'form-2' || c.id === 'm-1' || c.id === 'row-7');
        addRow(f.server, 8, { label: 'New name', version: 2, data: {} });
        let pages = 0;
        f.between(
            at(
                'GET',
                '/pull',
                (next) =>
                    (...args) =>
                        ++pages >= 2 ? noNetwork(...args) : next(...args),
            ),
        );
        await f.sync();
        // Half-way: everything old is still there.
        expect((await f.do(() => f.vault.library.forms())).length).toBe(2);
        expect((await f.do(() => f.vault.rows.list('list-1'))).has(uuidOf(7))).toBe(true);
        f.direct();
        await f.sync();
        expect((await f.do(() => f.vault.library.forms())).map((x) => x.id)).toEqual(['form-1']);
        expect(await f.do(() => f.vault.library.all('message'))).toEqual([]);
        const list = await f.do(() => f.vault.rows.list('list-1'));
        expect([list.size, list.has(uuidOf(7))]).toEqual([299, false]);
        expect((await f.do(() => list.get(uuidOf(8))))?.label).toBe('New name');
        // The record that had not been sent has gone out; drafts and copies are as they were.
        expect((await f.states()).sort()).toEqual(['draft', 'draft', 'sent', 'sent']);
        // A draft of a form that is gone can still be opened with its own version.
        expect(await f.do(() => f.vault.library.xform('form-2-v1'))).toBe('another form');
    });

    it('begins a restart again when the server does, or when the app was closed in the middle', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1', listForm);
            addList(s);
            for (let n = 0; n < 300; n++) addRow(s, n);
        });
        /** The server answers so many pages, and then the connection is gone. */
        const pages = (many: number) =>
            f.between(
                at(
                    'GET',
                    '/pull',
                    (next) =>
                        (...args) =>
                            (many-- > 0 ? next : noNetwork)(...args),
                ),
            );
        const rows = async () => (await f.do(() => f.vault.rows.list('list-1'))).size;

        f.server.startAgain((c) => c.id === 'row-7');
        pages(2);
        await f.sync();
        expect([await pullState(f), await rows()]).toMatchObject([{ resetting: true, generation: 2 }, 300]);
        // The rights change once more before the first complete state has ended.
        f.direct();
        f.server.startAgain((c) => c.id === 'row-1' || c.id === 'row-299');
        pages(1);
        await f.sync();
        expect([await pullState(f), await rows()]).toMatchObject([{ resetting: true, generation: 3 }, 300]);
        await f.reopen({ unlock: true });
        expect(await rows()).toBe(300);
        f.direct();
        await f.sync();
        const list = await f.do(() => f.vault.rows.list('list-1'));
        const gone = [7, 1, 299].map((n) => list.has(uuidOf(n)));
        expect([await pullState(f), list.size, gone]).toMatchObject([
            { resetting: false, whole: true },
            297,
            [false, false, false],
        ]);
    });

    it('fills a list attachment from the rows on the device', async () => {
        const f = await Field.ready((s) => {
            s.addForm('form-1', listForm);
            addList(s);
            addRow(s, 1, { label: 'রহিমা', data: { age: 41, village: 'North, east' } });
            addRow(s, 2);
            addRow(s, 3, {}, 'list-2');
        });
        const csv = async (name: string) =>
            (await f.do(() => f.vault.library.attachment('form-1-v1', name)))?.text();
        const first = (await csv('People.CSV')) ?? '';
        const branch = /,1,1,([0-9a-f-]{36}),/.exec(first)?.[1];
        const head = 'name,label,__version,__trunkVersion,__branchId,age,village\r\n';
        const second = `${uuidOf(2)},Person 2,1,1,${branch},30,Test\r\n`;
        expect(first).toBe(`${head}${second}${uuidOf(1)},রহিমা,1,1,${branch},41,"North, east"\r\n`);
        expect(await csv('unknown.csv')).toBeUndefined();
        f.server.delete('entity', 'row-1');
        await f.sync();
        expect(await csv('people.csv')).toBe(`${head}${second}`);
        // A list the person may not see any more: a draft can still be finished, but finds nobody.
        f.server.delete('list', 'list-1');
        await f.sync();
        expect(await csv('people.csv')).toBe('name,label,__version,__trunkVersion,__branchId\r\n');
    });

    it('gives a table the columns that it asks for, and when each row was changed', async () => {
        const f = await Field.ready((s) => {
            addList(s);
            addRow(s, 1, { at: 1_700_000_000_000, data: { village: 'South' } });
            addRow(s, 2, { data: { age: '41', constructor: 'x' } });
        });
        const lines = (columns: string[]) => f.do(() => f.vault.rows.lines('list-1', columns));
        const line = (n: number, at: number, ...values: string[]) => ({
            uuid: uuidOf(n),
            label: `Person ${n}`,
            at,
            values,
        });
        // A row of which the server does not say when it was changed has 0.
        expect(await lines(['village', 'age'])).toEqual([
            line(1, 1_700_000_000_000, 'South', ''),
            line(2, 0, '', '41'),
        ]);
        expect(await lines(['toString'])).toEqual([line(1, 1_700_000_000_000, ''), line(2, 0, '')]);
        addRow(f.server, 2, { at: 1_700_000_000_001, version: 2 });
        await f.sync();
        expect((await lines(['age'])).at(-1)).toEqual(line(2, 1_700_000_000_001, '30'));
    });

    it('fetches the rows of a list once, however many forms use it, and then only what has changed', async () => {
        const f = await Field.empty();
        for (const form of ['form-1', 'form-2']) f.server.addForm(form, listForm);
        addList(f.server);
        for (let n = 0; n < 300; n++) addRow(f.server, n);
        let came: string[] = [];
        const count = (next: Net) =>
            at('GET', '/pull', (pull) => async (...args) => {
                const answer = await pull(...args);
                const { items } = (await answer.clone().json()) as { items: { kind: string; id: string }[] };
                came.push(...items.filter((i) => i.kind === 'entity').map((i) => i.id));
                return answer;
            })(next);
        f.between(count);
        await f.join();
        expect([came.length, new Set(came).size]).toEqual([300, 300]);
        const people = (form: string) =>
            f.do(async () => (await f.vault.library.attachment(`${form}-v1`, 'people.csv'))?.text());
        expect((await people('form-1'))?.match(/Person/g)).toHaveLength(300);
        expect(await people('form-2')).toBe(await people('form-1'));

        came = [];
        f.server.addForm('form-3', listForm);
        addRow(f.server, 7, { label: 'New name', version: 2 });
        await f.sync();
        expect(came).toEqual(['row-7']);
        for (const form of ['form-1', 'form-2', 'form-3']) {
            expect(await people(form)).toContain('New name');
            expect((await people(form))?.match(/Person/g)).toHaveLength(299);
        }
    });

    it('does not offer a form with a list before the whole list has arrived', async () => {
        const f = await Field.empty();
        f.server.addForm('form-1', listForm);
        addList(f.server);
        for (let n = 0; n < 500; n++) addRow(f.server, n);
        let pages = 0;
        f.between(
            at(
                'GET',
                '/pull',
                (next) =>
                    (...args) =>
                        ++pages >= 3 ? noNetwork(...args) : next(...args),
            ),
        );
        await f.join();
        const [half] = await f.do(() => f.vault.library.forms());
        expect(half).toMatchObject({ id: 'form-1', ready: null });
        f.direct();
        await f.sync();
        expect((await f.do(() => f.vault.library.form('form-1')))?.ready).toBe('form-1-v1');
    });

    it('survives an expired nonce, a server that forgot all nonces, and a request sent twice', async () => {
        const f = await Field.ready();
        f.server.put('message', 'm-1', { title: '1', body: '', from: '', at: 1 });
        f.server.forgetNonces();
        await f.sync();
        expect(f.state.error).toBeNull();
        f.server.put('message', 'm-2', { title: '2', body: '', from: '', at: 1 });
        await f.world.pass(12 * 60_000);
        await f.sync();
        expect(f.state.error).toBeNull();
        f.server.put('message', 'm-3', { title: '3', body: '', from: '', at: 1 });
        // The network repeats a request; the server answers the copy with a refusal that nobody hears.
        f.between((next) => async (...args) => {
            const first = await next(...args);
            await next(...args);
            return first;
        });
        await f.sync();
        expect(f.state.error).toBeNull();
        expect((await f.do(() => f.vault.library.all('message'))).length).toBe(3);
        // Only one retry: a server that refuses every nonce does not keep the phone busy.
        let asked = 0;
        f.between(
            at('GET', '/pull', () => async () => {
                asked++;
                return answer(401, { code: 'nonce_expired' }, { 'Obhijatra-Nonce': 'x' });
            }),
        );
        await f.sync();
        expect([asked, f.state.error]).toEqual([2, 'nonce_expired']);
    });
});

describe('downloading files', () => {
    const large = randomBytes(5 << 20);

    it('goes on where the connection broke, and checks the hash', async () => {
        const f = await Field.empty();
        const file = f.server.addFile(large);
        f.server.addForm('form-1', { attachments: [{ name: 'map.jpg', type: 'image/jpeg', ...file }] });
        const asked: string[] = [];
        let left = 3;
        f.between(
            at('GET', `/blobs/${file.sha256}`, (next) => async (tab, url, init) => {
                asked.push(new Headers(init.headers).get('Range') ?? '');
                const whole = await readBody(await next(tab, url, init));
                if (left-- <= 0) return new Response(whole.body, { status: whole.status });
                // Half of what was asked for arrives, then the connection breaks.
                const body = new ReadableStream({
                    start: (c) => c.enqueue(new Uint8Array(whole.body.subarray(0, whole.body.length / 2))),
                    pull: (c) => c.error(new TypeError('connection reset')),
                });
                return new Response(body, { status: whole.status });
            }),
        );
        await f.join();
        expect(f.state).toMatchObject({ error: 'no_connection', formFilesMissing: 1 });
        for (let i = 0; i < 3; i++) await f.sync();
        expect(f.state).toMatchObject({ error: null, formFilesMissing: 0 });
        expect(asked.slice(0, 2)).toEqual(['bytes=0-262143', 'bytes=131072-262143']);
        const blob = await f.do(() => f.vault.library.attachment('form-1-v1', 'map.jpg'));
        expect(blob?.type).toBe('image/jpeg');
        expect(Buffer.from((await blob?.arrayBuffer()) as ArrayBuffer).equals(large)).toBe(true);
    });

    it('copes with a server that ignores ranges', async () => {
        const f = await Field.empty();
        const file = f.server.addFile(large);
        f.server.addForm('form-1', { attachments: [{ name: 'map.jpg', type: 'image/jpeg', ...file }] });
        f.between(at('GET', `/blobs/${file.sha256}`, () => async () => new Response(large)));
        await f.join();
        expect(f.state).toMatchObject({ error: null, formFilesMissing: 0 });
    });

    it('fetches a file once, however many forms use it, and an empty one not at all', async () => {
        const f = await Field.ready((s) => {
            const shared = { name: 'logo.png', type: 'image/png', ...s.addFile('the same picture') };
            const empty = { name: 'empty.csv', type: 'text/csv', ...s.addFile('') };
            s.addForm('form-1', { attachments: [shared, empty] }, 'one');
            s.addForm('form-2', { attachments: [{ ...shared, name: 'other-name.png' }] }, 'two');
        });
        expect(f.server.log.filter((l) => l.includes('/blobs/')).length).toBe(3);
        const text = async (v: string, n: string) =>
            (await f.do(() => f.vault.library.attachment(v, n)))?.text();
        expect(await text('form-1-v1', 'logo.png')).toBe('the same picture');
        expect(await text('form-2-v1', 'other-name.png')).toBe('the same picture');
        expect(await text('form-1-v1', 'empty.csv')).toBe('');
        f.server.delete('form', 'form-1');
        await f.sync();
        expect(await text('form-2-v1', 'other-name.png')).toBe('the same picture');
    });

    it('throws a damaged file away, goes on with the others, and tries again later', async () => {
        const f = await Field.empty();
        const file = f.server.addFile('a small picture');
        f.server.addForm('form-1', { attachments: [{ name: 'a.png', type: '', ...file }] });
        f.server.addForm('form-2', {}, 'a much longer form definition, which is fetched later');
        const gone = { name: 'gone.png', type: '', sha256: 'f'.repeat(64), size: 10 };
        f.server.addForm('form-3', { attachments: [gone] }, 'three');
        f.between(
            at(
                'GET',
                `/blobs/${file.sha256}`,
                times(2, () => async () => new Response('a SMALL picture')),
            ),
        );
        await f.join();
        expect((await f.do(() => f.vault.library.forms())).map((x) => [x.id, x.ready]).sort()).toEqual([
            ['form-1', null],
            ['form-2', 'form-2-v1'],
            ['form-3', null],
        ]);
        expect(f.state.formFilesMissing).toBe(2);
        await expect(f.do(() => f.vault.library.attachment('form-1-v1', 'a.png'))).rejects.toMatchObject({
            code: 'form_not_ready',
        });
        await f.world.pass(6 * 60_000);
        expect((await f.do(() => f.vault.library.form('form-1')))?.ready).toBe('form-1-v1');
        expect(f.state.formFilesMissing).toBe(1);
    });

    it('keeps the old version usable until the new one is complete', async () => {
        const f = await Field.ready();
        const file = f.server.addFile(large);
        const next = { version_id: 'form-1-v2', attachments: [{ name: 'map.jpg', type: '', ...file }] };
        f.server.addForm('form-1', next, 'second version');
        f.between(at('GET', `/blobs/${file.sha256}`, () => noNetwork));
        await f.sync();
        expect(await f.do(() => f.vault.library.form('form-1'))).toMatchObject({
            ready: 'form-1-v1',
            missing: large.length,
        });
        f.direct();
        await f.sync();
        expect(await f.do(() => f.vault.library.form('form-1'))).toMatchObject({
            ready: 'form-1-v2',
            missing: 0,
        });
        await f.sync();
        const versions = await f.do(() =>
            f.vault.db.read(['versions'], (tx) => tx.objectStore('versions').getAllKeys()),
        );
        expect(versions).toEqual(['form-1-v2']);
    });

    it('asks for news when the server does not have a file any more', async () => {
        const f = await Field.ready();
        const old = f.server.addFile('old map');
        const form = (version: string, file: object) => ({
            version_id: version,
            attachments: [{ name: 'map.jpg', type: '', ...file }],
        });
        f.server.addForm('form-1', form('form-1-v2', old), 'second');
        // The form is published again between the page and the download.
        f.between(
            at(
                'GET',
                `/blobs/${old.sha256}`,
                times(1, (next) => (...args) => {
                    f.server.files.delete(old.sha256);
                    f.server.addForm('form-1', form('form-1-v3', f.server.addFile('new map')), 'third');
                    return next(...args);
                }),
            ),
        );
        await f.sync();
        await f.world.pass(1000);
        expect(await f.do(() => f.vault.library.form('form-1'))).toMatchObject({ ready: 'form-1-v3' });
        expect(f.state).toMatchObject({ error: null, formFilesMissing: 0 });
        const text = async () =>
            (await f.do(() => f.vault.library.attachment('form-1-v3', 'map.jpg')))?.text();
        expect(await text()).toBe('new map');
        // A file that stays away is asked for less and less often, and is not a reason for more pulls.
        const gone = { sha256: 'f'.repeat(64), size: 10 };
        f.server.addForm('form-1', form('form-1-v4', gone), 'fourth');
        await f.sync();
        f.server.log.length = 0;
        await f.world.pass(2 * 60_000);
        expect(f.server.log.filter((l) => l.endsWith('/pull')).length).toBeLessThan(3);
        expect(await text()).toBe('new map');
    });

    it('loses nothing when the answer to a page is lost', async () => {
        const f = await Field.ready();
        f.server.put('message', randomUUID(), { title: '1', body: '', from: '', at: 1 });
        f.between(at('GET', '/pull', times(1, loseAnswer)));
        await f.sync();
        await f.sync();
        expect((await f.do(() => f.vault.library.all('message'))).length).toBe(1);
    });
});
