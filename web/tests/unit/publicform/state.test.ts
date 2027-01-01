// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { IDBFactory } from 'fake-indexeddb';
import 'fake-indexeddb/auto';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import type { Draft, Finished } from '@/engine/types';
import type { LinkedForm, Opening, RecordToSend, Refusal } from '@/publicform/server';

// What the page of a link does when it is opened again and again, in one tab or two. Each visit loads the page's own
// modules anew, as a browser does; what the browser has kept is the same for all of them.

const office = vi.hoisted(() => ({
    /** Holds back what it says about the link, for as long as the test wants. */
    line: Promise.resolve() as Promise<unknown>,
    asked: 0,
    /** The code, the status and the rest of what it says instead of an opening. */
    closed: null as readonly [string, number, object?] | null,
    /** The same for a record. */
    refuses: null as readonly [string, number, object?] | null,
    opening: {} as object,
    got: [] as unknown[],
    /** The records as they were sealed. */
    sealed: [] as string[],
}));

vi.mock('@/publicform/server', async (original) => {
    const real = await original<typeof import('@/publicform/server')>();
    const no = ([code, status, more]: readonly [string, number, object?]) =>
        new real.Refusal(code, status, 0, (more ?? {}) as Refusal['more']);
    class Server {
        opening = async () => {
            const { closed, opening, line } = office;
            office.asked++;
            await line;
            if (closed) throw no(closed);
            return opening;
        };
        solve = async () => 'earned';
        file = async () => new Blob(['<form/>']);
        upload = async (sha: string) => {
            if (office.refuses?.[0] === 'no_connection') throw no(office.refuses);
            return `receipt of ${sha}`;
        };
        record = async (r: RecordToSend, _: string, way: { onLeft?: () => void }) => {
            if (office.refuses?.[0] !== 'no_connection') way.onLeft?.();
            if (office.refuses) throw no(office.refuses);
            office.got.push(r.instance);
            return 'accepted';
        };
    }
    return { ...real, Server };
});
vi.mock('@/publicform/offline', () => ({ keepPage: async () => {} }));
vi.mock('@/fill', () => ({ fetchParts: async () => {} }));
vi.mock('@/publicform/seal', async (real) => ({
    ...(await real<object>()),
    getReady: async () => {},
    sealRecord: async (r: Finished, _: Opening, __: string, keep: (f: object) => Promise<void>) => {
        office.sealed.push(r.xml);
        await keep({ sha256: `photo of ${r.instanceId}`, bytes: new Uint8Array(3) });
        return 'c2VhbGVk';
    },
}));

const held = new Set<string>();
Object.defineProperty(navigator, 'locks', {
    value: {
        request: async (name: string, _: object, work: (lock: object | null) => unknown) => {
            if (held.has(name)) return work(null);
            held.add(name);
            try {
                return await work({});
            } finally {
                held.delete(name);
            }
        },
        query: async () => ({ held: [...held].map((name) => ({ name })) }),
    },
});
vi.stubGlobal('isSecureContext', true);

const form = (version: string): LinkedForm => ({
    name: 'Tube wells',
    xml_form_id: 'wells',
    version_id: version,
    version,
    xform: { sha256: version, size: 7 },
    files: [],
});
const opens = (some: Partial<Opening> = {}) =>
    (office.opening = {
        mode: 'once',
        keep_drafts: true,
        pass: 'pass',
        closes_at: 0,
        prefill: {},
        seal: { mode: 'sealed' },
        form: form('v1'),
        ...some,
    });

type Page = typeof import('@/publicform/state');
const tabs: Page[] = [];
/** Opens the page. What an earlier tab still holds in its memory stays there, until `reload` throws it away. */
async function visit(): Promise<Page> {
    vi.resetModules();
    const tab = await import('@/publicform/state');
    tabs.push(tab);
    await tab.start();
    return tab;
}
async function reload(): Promise<Page> {
    for (const tab of tabs.splice(0)) tab.outbox.stop();
    held.clear();
    return visit();
}
const shown = ({ page }: Page) => ({ stage: page.stage, goesOn: page.goesOn, drafts: page.drafts.length });

let n = 0;
/** Begins, or goes on with what is there, and writes some answers down. */
async function fillIn(tab: Page): Promise<void> {
    await tab.begin(tab.page.drafts[0]);
    expect(tab.page.stage).toBe('filling');
    await tab.saveDraft({ xml: '<data/>', at: null, language: '', files: [] } as Draft);
}
const finish = (tab: Page) =>
    tab.finish({ instanceId: `uuid:00000000-0000-4000-8000-${String(++n).padStart(12, '0')}` } as Finished);
/** From now on the browser has no room for sealed files. */
const full = (tab: Page) => vi.spyOn(tab.store!, 'keepSealed').mockRejectedValue(new DOMException('full'));

beforeEach(() => {
    globalThis.indexedDB = new IDBFactory();
    Object.assign(office, { closed: null, refuses: null, got: [], sealed: [], line: Promise.resolve() });
    location.hash = `#${'a'.repeat(22)}`;
    opens();
});
afterEach(() => {
    for (const tab of tabs.splice(0)) tab.outbox.stop();
    held.clear();
    vi.restoreAllMocks();
});

test('a link for one answer is used up only when answers that only the page holds have arrived', async () => {
    const first = await visit();
    await fillIn(first);
    full(first);
    office.refuses = ['no_connection', 0];
    await finish(first);
    await vi.waitFor(() => expect(first.page.parcel).toMatchObject({ loose: true, why: 'no_connection' }));
    // In this tab nobody begins a second time.
    await first.leave();
    expect(shown(first)).toEqual({ stage: 'answered', goesOn: false, drafts: 0 });

    // The phone throws the page away. The answers are still in the draft, and its person goes on with them.
    const second = await reload();
    expect(shown(second)).toEqual({ stage: 'door', goesOn: true, drafts: 1 });
    await fillIn(second);
    full(second);
    office.refuses = null;
    await finish(second);
    await vi.waitFor(() => expect(second.page.parcel!.state).toBe('sent'));
    await vi.waitFor(async () => expect(await second.store!.drafts(second.page.parcel!.link)).toEqual([]));
    expect(office.got).toHaveLength(1);
    expect(shown(await reload())).toEqual({ stage: 'answered', goesOn: false, drafts: 0 });
});

test('a form that makes the ID of a record from an answer does not decide by a link', async () => {
    opens({ mode: 'open' });
    const tab = await visit();
    const of = (id: string) =>
        `<data id="x"><name>আশা</name><meta><instanceID>${id}</instanceID></meta></data>`;
    const own = 'uuid:আশা';
    for (const sent of [1, 2]) {
        await tab.begin();
        const { id } = tab.page.task!;
        await tab.finish({ instanceId: own, xml: of(own) } as Finished);
        await vi.waitFor(() => expect(office.got).toHaveLength(sent));
        expect([office.got.at(-1), office.sealed.at(-1)]).toEqual([`uuid:${id}`, of(`uuid:${id}`)]);
    }
    expect(new Set(office.got).size).toBe(2);

    // It may have arrived although no answer came. So what is sent once more from the draft has the same ID.
    full(tab);
    office.refuses = ['internal', 500];
    await fillIn(tab);
    await tab.finish({ instanceId: own, xml: of(own) } as Finished);
    const again = await reload();
    await fillIn(again);
    await again.finish({ instanceId: own, xml: of(own) } as Finished);
    expect(office.sealed).toHaveLength(4);
    expect(office.sealed[3]).toBe(office.sealed[2]);
});

test('answers that were refused and then deleted do not use up the link, those that may be there do', async () => {
    for (const [no, fate] of [
        [['too_fast', 429], 'no'],
        [['disk_full', 503], 'no'],
        [['record_invalid', 422], 'no'],
        [['busy', 503], 'maybe'],
    ] as const)
        for (const room of [true, false]) {
            globalThis.indexedDB = new IDBFactory();
            const tab = await reload();
            await fillIn(tab);
            if (!room) full(tab);
            office.refuses = no;
            await finish(tab);
            const { id } = tab.page.parcel!;
            await vi.waitFor(() => expect(tab.outbox.parcel(id)!.why).toBe(no[0]));
            expect(await tab.outbox.remove(id), no[0]).toBe(fate);
            office.refuses = null;
            await vi.waitFor(() => expect(held.size).toBe(0));
            expect((await reload()).page.stage, `${no[0]}, ${room}`).toBe(
                fate === 'no' ? 'door' : 'answered',
            );
        }
});

test('what was begun goes on after the end, in a pause and without a connection, also with an older form', async () => {
    const first = await visit();
    await fillIn(first);
    opens({ form: form('v2') });
    await reload();
    for (const no of [
        ['link_closed', 410, { begun: true }],
        ['link_paused', 403],
        ['no_connection', 0],
    ] as const) {
        office.closed = no;
        const tab = await reload();
        expect(shown(tab), no[0]).toEqual({ stage: 'problem', goesOn: true, drafts: 1 });
        await tab.begin(tab.page.drafts[0]);
        expect([tab.page.stage, tab.page.task?.form.version_id]).toEqual(['filling', 'v1']);
    }
    office.closed = ['link_closed', 410, {}];
    expect(shown(await reload())).toEqual({ stage: 'problem', goesOn: false, drafts: 1 });

    // Without a word from the server the clock says that the time of the link is over, and for how long it was.
    for (const [ago, goesOn] of [
        [1, true],
        [25 * 3_600_000, false],
    ] as const) {
        office.closed = null;
        opens({ form: form('v2'), closes_at: Date.now() - ago });
        await reload();
        office.closed = ['no_connection', 0];
        const tab = await reload();
        expect([tab.page.problem?.code, tab.page.goesOn]).toEqual(['link_closed', goesOn]);
    }
});

test('a personal link is free again when the server says so, but not while a record of another tab waits', async () => {
    opens({ mode: 'person' });
    const early = await visit();
    const late = await visit();
    await fillIn(late);
    office.refuses = ['no_connection', 0];
    await finish(late);
    await early.look();
    expect(early.page.stage).toBe('answered');
    await early.begin();
    expect(early.page.stage).toBe('answered');

    office.refuses = null;
    late.outbox.now();
    await vi.waitFor(() => expect(late.page.parcel!.state).toBe('sent'));
    await vi.waitFor(async () => expect(await late.store!.waiting()).toEqual([]));
    opens({ mode: 'person', answered: true });
    await early.look();
    expect(early.page.stage).toBe('answered');
    // The office has made room for another answer of this person.
    opens({ mode: 'person' });
    await early.look();
    expect(early.page.stage).toBe('door');
});

/** Looks at the link once more, and the answer is late. */
async function slowLook(tab: Page): Promise<{ look: Promise<void>; end: () => void }> {
    let end = () => {};
    office.line = new Promise<void>((done) => (end = done));
    const before = office.asked;
    const look = tab.look();
    await vi.waitFor(() => expect(office.asked).toBe(before + 1));
    return { look, end };
}

test('an answer of the server is shown although another look has begun, and stays when that one fails', async () => {
    office.closed = ['no_connection', 0];
    const tab = await visit();
    expect([tab.page.stage, tab.page.opening]).toEqual(['problem', null]);
    office.closed = null;
    const old = await slowLook(tab);
    office.closed = ['no_connection', 0];
    const late = await slowLook(tab);
    old.end();
    await old.look;
    expect(tab.page.stage).toBe('door');
    late.end();
    await late.look;
    expect([tab.page.stage, tab.page.problem, tab.page.looking]).toEqual(['door', null, false]);

    // The next one that hears nothing says so.
    office.line = Promise.resolve();
    await tab.look();
    expect([tab.page.stage, tab.page.offline]).toEqual(['problem', false]);
});

test('the sum that somebody is solving stays when the server answers another look, and so does the pass for it', async () => {
    const sum = (ticket: string) => opens({ mode: 'open', pass: '', sum: { a: 3, b: 1, ticket } });
    for (const keeps of [true, false]) {
        office.closed = ['no_connection', 0];
        if (!keeps) vi.stubGlobal('indexedDB', undefined);
        const tab = await reload();
        expect(tab.store !== null).toBe(keeps);
        office.closed = null;
        sum('first');
        const old = await slowLook(tab);
        sum('second');
        const [late, last] = [await slowLook(tab), await slowLook(tab)];
        old.end();
        await old.look;
        expect([tab.page.stage, tab.sumHere()?.sum.ticket]).toEqual(['door', 'first']);
        late.end();
        await late.look;
        expect(tab.sumHere()?.sum.ticket).toBe('first');
        await tab.solve(tab.sumHere()!, 4);
        expect(tab.sumHere()).toBeNull();
        last.end();
        await last.look;
        expect([tab.page.stage, tab.page.pass, tab.sumHere()]).toEqual(['door', 'earned', null]);
        office.line = Promise.resolve();
    }
});

test('what an older look hears does not take the place of what a newer one has heard', async () => {
    const tab = await visit();
    const old = await slowLook(tab);
    office.closed = ['link_closed', 410, {}];
    office.line = Promise.resolve();
    await tab.look();
    expect([tab.page.stage, tab.page.problem?.code]).toEqual(['problem', 'link_closed']);
    office.closed = null;
    old.end();
    await old.look;
    expect([tab.page.stage, tab.page.problem?.code, tab.page.looking]).toEqual([
        'problem',
        'link_closed',
        false,
    ]);
});

test('whoever goes on is not held up by another look at the link, nor thrown out of the form by it', async () => {
    const first = await visit();
    await fillIn(first);
    opens({ form: form('v2') });
    await reload();
    office.closed = ['no_connection', 0];
    const tab = await reload();
    // The first look hangs, and the browser says that there is a connection again.
    const [one, two] = [await slowLook(tab), await slowLook(tab)];
    expect([tab.page.looking, tab.page.busy]).toEqual([true, false]);
    await tab.begin(tab.page.drafts[0]);
    expect(tab.page.stage).toBe('filling');
    for (const { look, end } of [one, two]) {
        end();
        await look;
        expect([tab.page.stage, tab.page.task?.form.version_id]).toEqual(['filling', 'v1']);
    }
    expect(tab.page.looking).toBe(false);

    // What the older look finds out comes too late.
    office.line = Promise.resolve();
    await tab.leave();
    expect(shown(tab)).toEqual({ stage: 'problem', goesOn: true, drafts: 1 });
    const old = await slowLook(tab);
    office.closed = null;
    office.line = Promise.resolve();
    await tab.look();
    expect(tab.page.stage).toBe('door');
    old.end();
    await old.look;
    expect([tab.page.stage, tab.page.looking]).toEqual(['door', false]);
});
