// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { effectScope } from 'vue';
import { expect, test } from 'vitest';
import { useAsync } from '@/ui/use/async';
import { useKeyset, type KeysetPage } from '@/ui/use/keyset';

/** Requests that are answered by hand, in any order. */
function requests<T>() {
    const open: { signal: AbortSignal; ok(v: T): void; fail(e: unknown): void }[] = [];
    const work = (signal: AbortSignal) => new Promise<T>((ok, fail) => void open.push({ signal, ok, fail }));
    return { open, work };
}
const settle = () => new Promise((r) => setTimeout(r));

test('an answer that comes after a newer request is dropped', async () => {
    const { open, work } = requests<string>();
    const state = effectScope().run(() => useAsync(work))!;
    void state.run();
    expect(open[0]!.signal.aborted).toBe(true);
    open[1]!.ok('new');
    await settle();
    open[0]!.ok('old');
    await settle();
    expect(state.data).toBe('new');
    expect(state.loading).toBe(false);
});

test('old data stays while a request runs and when it fails', async () => {
    const { open, work } = requests<string>();
    const state = effectScope().run(() => useAsync(work))!;
    open[0]!.ok('first');
    await settle();
    void state.run();
    expect([state.data, state.loading]).toEqual(['first', true]);
    open[1]!.fail(new Error('no'));
    await settle();
    expect([state.data, state.loading]).toEqual(['first', false]);
    expect(state.error).toBeInstanceOf(Error);
    state.set('by hand');
    expect(state.error).toBeNull();
});

test('leaving the page stops the request without an error', async () => {
    const { open, work } = requests<string>();
    const scope = effectScope();
    const state = scope.run(() => useAsync(work))!;
    scope.stop();
    expect(open[0]!.signal.aborted).toBe(true);
    open[0]!.fail(new DOMException('stopped', 'AbortError'));
    await settle();
    expect(state.error).toBeNull();
});

test('a list grows page by page and starts again on reload', async () => {
    const { open, work } = requests<KeysetPage<number>>();
    const asked: (string | null)[] = [];
    const list = effectScope().run(() =>
        useKeyset((after, signal) => {
            asked.push(after);
            return work(signal);
        }),
    )!;
    expect(list.loading).toBe(true);
    open[0]!.ok({ rows: [1, 2], next: 'b', total: 4 });
    await settle();
    expect([list.rows, list.hasMore, list.total]).toEqual([[1, 2], true, 4]);

    void list.more();
    // A second press while the page is on its way must not fetch it twice.
    void list.more();
    expect(asked).toEqual([null, 'b']);
    expect(list.loadingMore).toBe(true);
    open[1]!.ok({ rows: [3, 4], next: null });
    await settle();
    expect([list.rows, list.hasMore, list.total]).toEqual([[1, 2, 3, 4], false, 4]);

    void list.reload();
    open[2]!.ok({ rows: [9] });
    await settle();
    expect(list.rows).toEqual([9]);
});

test('a failed page keeps the rows and can be asked for again', async () => {
    const { open, work } = requests<KeysetPage<number>>();
    const list = effectScope().run(() => useKeyset((_, signal) => work(signal)))!;
    open[0]!.ok({ rows: [1], next: 'b' });
    await settle();
    void list.more();
    open[1]!.fail(new Error('no'));
    await settle();
    expect([list.rows, list.loadingMore]).toEqual([[1], false]);
    expect(list.error).toBeInstanceOf(Error);
    void list.more();
    open[2]!.ok({ rows: [2] });
    await settle();
    expect(list.rows).toEqual([1, 2]);
    expect(list.error).toBeNull();
});

test('after a new search has failed, nothing is added to the rows of the old one', async () => {
    const { open, work } = requests<KeysetPage<number>>();
    const asked: (string | null)[] = [];
    const list = effectScope().run(() =>
        useKeyset((after, signal) => {
            asked.push(after);
            return work(signal);
        }),
    )!;
    open[0]!.ok({ rows: [1], next: 'b' });
    await settle();
    void list.reload();
    open[1]!.fail(new Error('no'));
    await settle();
    expect(list.rows).toEqual([1]);
    void list.more();
    expect(asked).toEqual([null, null, null]);
    open[2]!.ok({ rows: [7], next: null });
    await settle();
    expect([list.rows, list.hasMore, list.error]).toEqual([[7], false, null]);
});
