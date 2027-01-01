// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import 'fake-indexeddb/auto';
import { afterEach, beforeEach, expect, test, vi } from 'vitest';
import type { Draft } from '@/engine/types';
import type { LinkedForm, Opening } from '@/publicform/server';
import { Store, type WaitingRow } from '@/publicform/store';

const DAY = 86_400_000;
const form = (version: string): LinkedForm => ({
    name: 'Tube wells',
    xml_form_id: 'wells',
    version_id: version,
    version: '1',
    xform: { sha256: `x${version}`, size: 10 },
    files: [
        { name: 'map.png', type: 'image/png', sha256: `map${version}`, size: 3 },
        { name: 'owners.csv', list: true },
    ],
});
const opening = (version: string, some: Partial<Opening> = {}) =>
    ({ keep_drafts: true, pass: '', form: form(version), ...some }) as Opening;
const draft = (files: Record<string, string> = {}): Draft =>
    ({
        xml: '<data/>',
        at: null,
        language: '',
        files: Object.entries(files).map(([name, text]) => ({
            name,
            type: 'text/plain',
            size: text.length,
            blob: async () => new Blob([text]),
        })),
    }) as unknown as Draft;

let n = 0;
let store: Store;
/** As when the page is opened again, so many days later. */
const later = async (days: number) => {
    store.close();
    vi.spyOn(Date, 'now').mockReturnValue(Date.now() + days * DAY);
    store = (await Store.open(`test-${n}`))!;
};
beforeEach(async () => void (store = (await Store.open(`test-${++n}`))!));
afterEach(() => {
    store.close();
    vi.restoreAllMocks();
});

test('a link keeps its form and its pass, unless nothing may stay', async () => {
    await store.opened('a', opening('v1', { pass: 'earned' }));
    expect((await store.opened('a', opening('v1'))).pass).toBe('earned');
    expect((await store.link('a'))!.opening!.form!.version_id).toBe('v1');
    await store.opened('a', opening('v1', { keep_drafts: false }));
    expect((await store.link('a'))!.opening).toBeNull();
});

test('a draft writes only new files, and loses those that were taken away', async () => {
    const about = { id: 'd', link: 'a', version: 'v1' };
    await store.saveDraft(about, draft({ 'one.txt': 'one', 'two.txt': 'two' }));
    const again = draft({ 'two.txt': 'two', 'three.txt': 'three' });
    const read = vi.spyOn(again.files[0]!, 'blob');
    await store.saveDraft(about, again);
    expect(read).not.toHaveBeenCalled();
    const files = await store.draftFiles('d');
    expect(files.map((f) => f.name).sort()).toEqual(['three.txt', 'two.txt']);
    expect(await (await files[0]!.blob()).text()).toBe('three');
    expect((await store.drafts('a')).map((d) => d.id)).toEqual(['d']);
    expect(await store.drafts('another')).toEqual([]);
    await store.discard('d');
    expect([await store.drafts('a'), await store.draftFiles('d')]).toEqual([[], []]);
});

test('a finished record takes the place of its draft in one step', async () => {
    await store.opened('a', opening('v1'));
    await store.saveDraft({ id: 'd', link: 'a', version: 'v1' }, draft({ 'one.txt': 'one' }));
    await store.keepSealed('r', 'aa', new Uint8Array(3));
    const row = { id: 'r', link: 'a', finished: 5, files: [], refused: '' } as never;
    await store.keepWaiting(row, 'd', true);
    expect(await store.drafts('a')).toEqual([]);
    expect(await store.draftFiles('d')).toEqual([]);
    expect((await store.link('a'))!.answered).toBe(5);
    // However long it waits, nobody tidies it away.
    await later(400);
    expect((await store.waiting()).map((r) => r.id)).toEqual(['r']);
    expect((await store.sealed('r', 'aa'))!.size).toBe(3);
});

test('a link for one answer is used up once, and is free again when the answers never left', async () => {
    await store.opened('a', opening('v1', { mode: 'once' }));
    const made = (id: string, finished: number) =>
        ({ id, link: 'a', finished, files: [], refused: '' }) as unknown as WaitingRow;
    const [first, second] = [made('one', 5), made('two', 6)];
    await store.saveDraft({ id: 'd', link: 'a', version: 'v1' }, draft());
    expect(await store.keepWaiting(first, '', true)).toBe(true);
    // The other tab is too late, and nothing of its answers is lost.
    expect(await store.keepWaiting(second, 'd', true)).toBe(false);
    expect((await store.waiting()).map((r) => r.id)).toEqual(['one']);
    expect((await store.drafts('a')).map((r) => r.id)).toEqual(['d']);

    expect(await store.forget(first)).toEqual({ sent: false, left: false });
    expect((await store.link('a'))!.answered).toBe(0);
    expect(await store.fate('one')).toBe('deleted');
    expect(await store.keepWaiting(second, 'd', true)).toBe(true);
    await store.changeWaiting('two', { left: true });
    expect(await store.forget(second)).toEqual({ sent: false, left: true });
    expect((await store.link('a'))!.answered).toBe(6);
});

test('a record that has arrived is not taken for a deleted one', async () => {
    const row = { id: 'r', link: 'a', finished: 5, files: [], refused: '' } as unknown as WaitingRow;
    await store.keepWaiting(row, '', false);
    expect(await store.fate('r')).toBe('waits');
    await store.arrived('r');
    expect(await store.fate('r')).toBe('sent');
    expect(await store.forget(row)).toEqual({ sent: true, left: false });
    await later(31);
    expect(await store.fate('r')).toBe('deleted');
});

test('a browser that cannot tidy up still shows what is there', async () => {
    await store.saveDraft({ id: 'd', link: 'a', version: 'v1' }, draft());
    vi.spyOn(IDBObjectStore.prototype, 'getAllKeys').mockImplementation(() => {
        throw new DOMException('full', 'QuotaExceededError');
    });
    await later(1);
    expect((await store.drafts('a')).map((d) => d.id)).toEqual(['d']);
});

test('what nobody opens goes after thirty days, and what a draft needs stays', async () => {
    const blob = new Blob(['png']);
    for (const v of ['v1', 'v2']) {
        await store.keepForm(form(v), '<h/>');
        for (const f of form(v).files) await store.keepFile(v, f, blob);
    }
    await store.opened('v1', opening('v1'));
    await store.opened('v2', opening('v2'));
    await store.keepSealed('cut short', 'aa', new Uint8Array(3));
    await later(20);
    expect(await store.form('v1')).toBeDefined();
    expect(await store.sealed('cut short', 'aa')).toBeUndefined();
    await store.saveDraft({ id: 'd', link: 'v2', version: 'v2' }, draft());
    await later(15);
    expect(await store.form('v1')).toBeUndefined();
    expect(await store.file('v1', form('v1').files[0]!)).toBeUndefined();
    expect(await store.form('v2')).toBeDefined();
    expect(await store.file('v2', form('v2').files[0]!)).toBeDefined();
    await later(16);
    expect(await store.drafts('v2')).toEqual([]);
    await later(1);
    expect(await store.form('v2')).toBeUndefined();
    expect(await store.link('v2')).toBeDefined();
    await later(400);
    expect(await store.link('v2')).toBeUndefined();
});

test('a browser that refuses to keep anything gives no store', async () => {
    vi.spyOn(indexedDB, 'open').mockImplementation(() => {
        throw new DOMException('no', 'SecurityError');
    });
    expect(await Store.open('refused')).toBeNull();
});
