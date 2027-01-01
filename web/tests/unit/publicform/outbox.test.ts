// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import 'fake-indexeddb/auto';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import { Outbox } from '@/publicform/outbox';
import { type Opening, type RecordToSend, Refusal, type Server, type Way } from '@/publicform/server';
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
    readonly got: (RecordToSend & { pass: string; mark: string | undefined })[] = [];
    readonly uploads: string[] = [];
    /** To which record each belongs, and what it was told would come after it. */
    readonly rests: (string | number | undefined)[][] = [];
    answers: (Refusal | null)[] = [];
    /** What it says to files instead of taking them. */
    noFiles: Refusal | null = null;
    /** Holds the line for as long as the test wants. */
    line: Promise<unknown> = Promise.resolve();
    opens: Partial<Opening> = { pass: 'second' };
    as = () => this as unknown as Server;
    opening = async () => this.opens as Opening;
    upload = async (sha: string, _: Blob, pass: string, { stop, record, rest }: Way) => {
        this.uploads.push(`${sha} with ${pass}`);
        this.rests.push([record, rest]);
        await this.over(stop);
        if (this.noFiles) throw this.noFiles;
        return `receipt of ${sha}`;
    };
    record = async (r: RecordToSend, pass: string, { stop, onLeft, record }: Way) => {
        const no = this.answers.shift();
        if (no?.code !== 'no_connection') onLeft?.();
        await this.over(stop);
        if (no) throw no;
        this.got.push({ ...r, pass, mark: record });
        return 'accepted' as const;
    };
    /** What is stopped gets no answer. */
    private over = (stop?: AbortSignal) =>
        Promise.race([
            this.line,
            new Promise<never>((_, no) => {
                const end = () => no(new Refusal('no_connection'));
                if (stop?.aborted) end();
                stop?.addEventListener('abort', end);
            }),
        ]);
}

let n = 0;
let store: Store;
let server: Made;
let outbox: Outbox;
const row = (some: Partial<WaitingRow> = {}): WaitingRow => ({
    id: `mark ${++n}`,
    instance: `uuid:${n}`,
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
    outbox = new Outbox(store, server.as);
    await outbox.start();
};
/** Puts a record on its way as the page does. */
const finish = async (r: WaitingRow) => {
    for (const f of r.files) await store.keepSealed(r.id, f.sha256, new Uint8Array(f.size));
    expect(await store.keepWaiting(r, 'no draft', false)).toBe(true);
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
        { sha256: 'cc', size: 5, receipt: '' },
        { sha256: 'dd', size: 6, receipt: '' },
    ];
    const r = row({ files });
    await finish(r);
    await vi.waitFor(() => expect(state(r.id)).toBe('sent'));
    expect(server.uploads).toEqual(['aa with first', 'cc with first', 'dd with first']);
    // The server lets a record begin only when there is room for all that comes.
    expect(server.rests).toEqual([11, 6, 0].map((rest) => [r.id, rest]));
    expect(server.got[0]).toMatchObject({
        instance: r.instance,
        mark: r.id,
        pass: 'first',
        files: ['receipt of aa', 'receipt from before', 'receipt of cc', 'receipt of dd'],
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
    // Five minutes, and the few steps of this loop that pass while the browser's storage answers.
    expect(Math.max(...pauses)).toBeLessThanOrEqual(310_000);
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
    await vi.waitFor(() => expect(server.got.map((r) => r.mark)).toEqual([late.id, unwanted.id]));
});

test('a used pass is exchanged, and a missing file goes again', async () => {
    const r = row({ files: [{ sha256: 'aa', size: 3, receipt: 'old' }] });
    server.answers = [new Refusal('pass_needed', 403), new Refusal('files_missing', 409, 0, { files: [0] })];
    await finish(r);
    await vi.waitFor(() => expect(state(r.id)).toBe('sent'));
    expect(server.uploads).toEqual(['aa with second']);
    expect(server.got[0]).toMatchObject({ pass: 'second', files: ['receipt of aa'] });
});

test('files that are missing again and again are sent later, and the page needs nobody for that', async () => {
    const files = ['aa', 'bb', 'cc'].map((sha256) => ({ sha256, size: 3, receipt: 'old' }));
    const r = row({ files });
    const missing = (...files: number[]) => new Refusal('files_missing', 409, 0, { files });
    const used = new Refusal('pass_needed', 403);
    server.answers = [used, missing(0), used, missing(1), missing(0, 2)];
    await finish(r);
    await vi.waitFor(() => expect(state(r.id)).toBe('waiting files_missing'));
    expect(server.uploads).toEqual(['aa with second', 'bb with second']);
    expect((await store.waiting())[0]!.files.map((f) => f.receipt)).toEqual(['', 'receipt of bb', '']);
    await vi.advanceTimersByTimeAsync(20_000);
    await vi.waitFor(() => expect(state(r.id)).toBe('sent'));
    expect(server.uploads.slice(2)).toEqual(['aa with second', 'cc with second']);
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
    expect(server.got[1]).toMatchObject({ mark: one.id, pass: 'third' });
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
    expect(await outbox.remove(r.id)).toBe('no');
    expect(outbox.view.parcels).toEqual([]);
    expect(await waiting()).toEqual([]);
});

test('what its person deletes while it is on its way goes no further', async () => {
    const files = ['aa', 'bb'].map((sha256) => ({ sha256, size: 3, receipt: '' }));
    const [r, other] = [row({ files }), row()];
    server.line = new Promise(() => {});
    await finish(r);
    await finish(other);
    await vi.waitFor(() => expect(server.uploads).toEqual(['aa with first']));
    server.line = Promise.resolve();
    expect(await outbox.remove(r.id)).toBe('no');
    await vi.waitFor(() => expect(state(other.id)).toBe('sent'));
    expect(server.uploads).toEqual(['aa with first']);
    expect(server.got.map((x) => x.mark)).toEqual([other.id]);
    expect(await waiting()).toEqual([]);
    expect(await store.sealed(r.id, 'aa')).toBeUndefined();
});

test('once all of a record has left, deleting it says that the office may have it', async () => {
    const r = row();
    server.line = new Promise(() => {});
    await finish(r);
    await vi.waitFor(() => expect(outbox.parcel(r.id)!.left).toBe(true));
    await vi.waitFor(async () => expect((await store.waiting())[0]!.left).toBe(true));
    expect(await outbox.remove(r.id)).toBe('maybe');
    expect(await waiting()).toEqual([]);

    // The next visit still knows it, until the server says that it has no such record.
    const lost = row();
    server.answers = [new Refusal('too_slow', 408), new Refusal('link_paused', 403)];
    server.line = Promise.resolve();
    await finish(lost);
    await vi.waitFor(() => expect(state(lost.id)).toBe('waiting too_slow'));
    expect(outbox.parcel(lost.id)!.left).toBe(true);
    outbox.stop();
    await begin();
    await vi.waitFor(() => expect(state(lost.id)).toBe('waiting link_paused'));
    expect(outbox.parcel(lost.id)!.left).toBe(false);
    expect(await outbox.remove(lost.id)).toBe('no');
});

test('what the browser cannot delete goes on its way', async () => {
    const r = row();
    server.answers = [new Refusal('no_connection')];
    await finish(r);
    await vi.waitFor(() => expect(state(r.id)).toBe('waiting no_connection'));
    vi.spyOn(store, 'forget').mockRejectedValueOnce(new DOMException('no', 'UnknownError'));
    await expect(outbox.remove(r.id)).rejects.toThrow();
    await vi.waitFor(() => expect(state(r.id)).toBe('sent'));
});

test('what another tab has sent meanwhile does not go twice', async () => {
    const r = row();
    held = true;
    await finish(r);
    await vi.advanceTimersByTimeAsync(100);
    await store.arrived(r.id);
    held = false;
    await vi.advanceTimersByTimeAsync(6_000);
    await vi.waitFor(() => expect(state(r.id)).toBe('sent'));
    expect(server.got).toEqual([]);
});

test('what another tab has deleted meanwhile does not count as sent', async () => {
    const r = row();
    held = true;
    await finish(r);
    await vi.advanceTimersByTimeAsync(100);
    await store.forget(r);
    held = false;
    await vi.advanceTimersByTimeAsync(6_000);
    await vi.waitFor(() => expect(state(r.id)).toBe('deleted'));
    expect(server.got).toEqual([]);
    expect(outbox.holds('link')).toBe(false);
});

test('a record that the browser cannot keep goes again and again as it is', async () => {
    for (const at of [null, store]) {
        const bare = new Outbox(at, server.as);
        const r = row({ files: [{ sha256: 'aa', size: 1, receipt: '' }] });
        const gone = vi.fn(async () => {});
        server.answers = [new Refusal('too_slow', 408)];
        const parcel = bare.add(r, { files: new Map([['aa', new Blob(['x'])]]), gone });
        await vi.waitFor(() => expect(`${parcel.state} ${parcel.why}`).toBe('waiting too_slow'));
        expect([parcel.loose, bare.wouldLose, gone.mock.calls.length]).toEqual([true, true, 0]);
        bare.now();
        await vi.waitFor(() => expect(bare.parcel(r.id)!.state).toBe('sent'));
        expect(server.got.pop()).toMatchObject({ mark: r.id, files: ['receipt of aa'] });
        expect(server.uploads.splice(0)).toEqual(['aa with first']);
        expect([bare.wouldLose, gone.mock.calls.length]).toEqual([false, 1]);
        bare.stop();
    }
});

test('a link that takes no more files still says whether the record is there', async () => {
    const files = ['aa', 'bb'].map((sha256) => ({ sha256, size: 3, receipt: '' }));
    const [there, late] = [row({ files }), row({ files })];
    server.noFiles = new Refusal('link_full', 410);
    await finish(there);
    await vi.waitFor(() => expect(state(there.id)).toBe('sent'));
    expect(server.got[0]!.files).toEqual(['', '']);
    expect(server.uploads).toEqual(['aa with first']);
    for (const no of [
        new Refusal('link_full', 410),
        new Refusal('files_missing', 409, 0, { files: [0, 1] }),
    ]) {
        server.answers = [no];
        if (outbox.parcel(late.id)) outbox.retry(late.id);
        else await finish(late);
        await vi.waitFor(() =>
            expect([server.answers.length, state(late.id)]).toEqual([0, 'refused link_full']),
        );
    }
});

test('a sum goes away with the last record that needs it', async () => {
    const r = row();
    server.opens = { pass: '', sum: { a: 2, b: 3, ticket: 't' } };
    server.answers = [new Refusal('pass_needed', 403)];
    await finish(r);
    await vi.waitFor(() => expect(outbox.view.sum).not.toBeNull());
    await outbox.remove(r.id);
    expect(outbox.view.sum).toBeNull();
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
