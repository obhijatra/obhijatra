// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import 'fake-indexeddb/auto';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { Outbox } from '@/publicform/outbox';
import { type Opening, type RecordToSend, Refusal, type Server } from '@/publicform/server';
import { Store, type WaitingRow } from '@/publicform/store';

/** One lock that nobody else holds, unless a test says so. */
let held = false;
Object.defineProperty(navigator, 'locks', {
    value: {
        request: async (_: string, __: object, work: (lock: object | null) => unknown) => {
            if (held) return work(null);
            held = true;
            try {
                return await work({});
            } finally {
                held = false;
            }
        },
    },
});

/** A server that says what the test has prepared, and remembers what it got. */
class Made {
    readonly got: RecordToSend[] = [];
    readonly uploads: string[] = [];
    answers: (Refusal | null)[] = [];
    opens: Partial<Opening> = { pass: 'second' };
    as = () => this as unknown as Server;
    opening = async () => this.opens as Opening;
    upload = async (sha: string, _: Blob, pass: string) => {
        this.uploads.push(`${sha} with ${pass}`);
        return `receipt of ${sha}`;
    };
    record = async (r: RecordToSend) => {
        const no = this.answers.shift();
        if (no) throw no;
        this.got.push(r);
        return 'accepted' as const;
    };
}

let n = 0;
let store: Store;
let server: Made;
let outbox: Outbox;
const row = (some: Partial<WaitingRow> = {}): WaitingRow => ({
    id: `uuid:${++n}`,
    link: 'link',
    token: 'token',
    title: 'Tube wells',
    version: 'v1',
    mode: 'sealed',
    content: 'c2VhbGVk',
    files: [],
    pass: 'first',
    finished: Date.now(),
    refused: '',
    ...some,
});
const waiting = async () => (await store.waiting()).map((r) => r.id);
const begin = async () => {
    outbox = new Outbox(store, (record, sha) => store.sealed(record, sha), server.as);
    await outbox.start();
};
/** Puts a record on its way as the page does. */
const finish = async (r: WaitingRow) => {
    for (const f of r.files) await store.keepSealed(r.id, f.sha256, new Uint8Array(f.size));
    await store.keepWaiting(r, 'no draft', false);
    return outbox.add(r);
};
const state = (id: string) => `${outbox.parcel(id)?.state} ${outbox.parcel(id)?.why}`.trim();

beforeEach(async () => {
    vi.useFakeTimers({ toFake: ['setTimeout', 'clearTimeout'] });
    vi.spyOn(Math, 'random').mockReturnValue(0.5);
    store = (await Store.open(`test-${++n}`))!;
    server = new Made();
    await begin();
});
afterEach(() => {
    outbox.stop();
    store.close();
    vi.useRealTimers();
    vi.restoreAllMocks();
});

test('a record goes with its files and is forgotten when the server has it', async () => {
    const files = [
        { sha256: 'aa', size: 3, receipt: '' },
        { sha256: 'bb', size: 4, receipt: 'receipt from before' },
    ];
    const r = row({ files });
    await finish(r);
    await vi.waitFor(() => expect(state(r.id)).toBe('sent'));
    expect(server.uploads).toEqual(['aa with first']);
    expect(server.got[0]).toMatchObject({
        instance: r.id,
        pass: 'first',
        files: ['receipt of aa', 'receipt from before'],
    });
    expect(server.got[0]!.finished_ago).toBeLessThan(5_000);
    expect(await waiting()).toEqual([]);
    expect(await store.sealed(r.id, 'aa')).toBeUndefined();
});

test('without a connection it waits longer and longer, and goes at once when the connection is back', async () => {
    const r = row();
    server.answers = Array.from({ length: 12 }, () => new Refusal('no_connection'));
    await finish(r);
    await vi.waitFor(() => expect(state(r.id)).toBe('waiting no_connection'));
    const pauses: number[] = [];
    for (let i = 0; i < 9; i++) {
        const left = server.answers.length;
        let waited = 0;
        while (server.answers.length === left && waited < 400_000) {
            await vi.advanceTimersByTimeAsync(1_000);
            waited += 1_000;
        }
        pauses.push(waited);
        await vi.waitFor(() => expect(state(r.id)).toBe('waiting no_connection'));
    }
    expect(pauses[0]).toBeGreaterThanOrEqual(7_000);
    expect(pauses[2]!).toBeGreaterThan(pauses[0]!);
    expect(Math.max(...pauses)).toBeLessThanOrEqual(301_000);
    expect(await waiting()).toEqual([r.id]);
    server.answers = [];
    dispatchEvent(new Event('online'));
    await vi.waitFor(() => expect(state(r.id)).toBe('sent'));
});

test('the next visit sends what this one could not, also what was refused', async () => {
    const [late, unwanted] = [row({ finished: 1_000 }), row({ finished: 2_000 })];
    server.answers = [new Refusal('link_closed', 403), new Refusal('record_invalid', 422)];
    await finish(late);
    await finish(unwanted);
    await vi.waitFor(() =>
        expect([state(late.id), state(unwanted.id)]).toEqual([
            'refused link_closed',
            'refused record_invalid',
        ]),
    );
    // Nothing tries these again by itself.
    await vi.advanceTimersByTimeAsync(600_000);
    expect(server.got).toEqual([]);
    expect((await store.waiting()).map((r) => r.refused)).toEqual(['link_closed', 'record_invalid']);
    outbox.stop();
    await begin();
    await vi.waitFor(() => expect(server.got.map((r) => r.instance)).toEqual([late.id, unwanted.id]));
});

test('a used pass is exchanged, and a missing file goes again', async () => {
    const r = row({ files: [{ sha256: 'aa', size: 3, receipt: 'old' }] });
    server.answers = [new Refusal('pass_needed', 403), new Refusal('files_missing', 409, 0, { files: [0] })];
    await finish(r);
    await vi.waitFor(() => expect(state(r.id)).toBe('sent'));
    expect(server.uploads).toEqual(['aa with second']);
    expect(server.got[0]).toMatchObject({ pass: 'second', files: ['receipt of aa'] });
});

test('a sum that is asked again holds only the records of its link', async () => {
    const [one, other] = [row(), row({ link: 'another link' })];
    const sum = { a: 2, b: 3, ticket: 't' };
    server.opens = { pass: '', sum };
    server.answers = [new Refusal('pass_needed', 403)];
    await finish(one);
    await vi.waitFor(() => expect(state(one.id)).toBe('waiting pass_needed'));
    expect(outbox.view.sum).toMatchObject({ link: 'link', token: 'token', sum });
    await finish(other);
    await vi.waitFor(() => expect(state(other.id)).toBe('sent'));
    expect(server.got).toHaveLength(1);
    await outbox.passed('link', 'third');
    await vi.waitFor(() => expect(state(one.id)).toBe('sent'));
    expect(server.got[1]).toMatchObject({ instance: one.id, pass: 'third' });
    expect(outbox.view.sum).toBeNull();
});

test('a link for one person that was used elsewhere takes no second answer', async () => {
    const r = row();
    server.opens = { pass: '', answered: true };
    server.answers = [new Refusal('pass_needed', 403)];
    await finish(r);
    await vi.waitFor(() => expect(state(r.id)).toBe('refused already_answered'));
});

test('a file that the browser has lost is not left out in silence', async () => {
    const r = row({ files: [{ sha256: 'aa', size: 3, receipt: '' }] });
    await store.keepWaiting(r, '', false);
    outbox.add(r);
    await vi.waitFor(() => expect(state(r.id)).toBe('refused record_lost'));
    expect(server.got).toEqual([]);
    await outbox.remove(r.id);
    expect(outbox.view.parcels).toEqual([]);
    expect(await waiting()).toEqual([]);
});

test('what another tab has sent meanwhile does not go twice', async () => {
    const r = row();
    held = true;
    await finish(r);
    await vi.advanceTimersByTimeAsync(100);
    await store.forget(r.id);
    held = false;
    await vi.advanceTimersByTimeAsync(6_000);
    await vi.waitFor(() => expect(state(r.id)).toBe('sent'));
    expect(server.got).toEqual([]);
});

test('where the browser keeps nothing, sending either succeeds or says why not', async () => {
    const bare = new Outbox(null, async () => new Blob(['x']), server.as);
    const r = row({ files: [{ sha256: 'aa', size: 1, receipt: '' }] });
    server.answers = [new Refusal('no_connection')];
    await expect(bare.deliver(r)).rejects.toMatchObject({ code: 'no_connection' });
    expect(bare.view.parcels).toEqual([]);
    expect((await bare.deliver(r)).state).toBe('sent');
});

test('the server hears of a whole hall at different moments', async () => {
    const after = vi.spyOn(globalThis, 'setTimeout');
    vi.spyOn(Math, 'random').mockReturnValue(0);
    const r = row();
    server.answers = [new Refusal('too_fast', 429, 60_000)];
    await finish(r);
    await vi.waitFor(() => expect(state(r.id)).toBe('waiting too_fast'));
    await vi.waitFor(() => expect(after.mock.calls.map(([, ms]) => ms)).toContain(48_000));
});
