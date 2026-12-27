// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterEach, expect, test, vi } from 'vitest';
import { nextTick, ref, shallowRef } from 'vue';
import { useAttempt, useSubmit } from '@/console/form';
import { sameFiles } from '@/console/samefiles';
import { undo } from '@/console/undo';
import { Attempt } from '@/lib/api/attempt';
import { call, send } from '@/lib/api/client';
import { asked } from '@/ui/dialogs';

const NAME = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;

type End = number | string | 'lost' | 'cut';

/** The answer to a request that ends like this: with a status, or refused with a code. */
function answer(end: End): Response {
    if (end === 'lost') throw new TypeError('Failed to fetch');
    if (end === 'cut') {
        const broken = new ReadableStream({ start: (c) => c.error(new TypeError('network error')) });
        return new Response(broken, { status: 200 });
    }
    if (typeof end === 'number') return new Response(null, { status: end });
    return Response.json({ code: end }, { status: 409 });
}

/** A server that ends the next requests like this. Gives the names that they come with. */
function server(...ends: End[]): (string | null)[] {
    const names: (string | null)[] = [];
    vi.stubGlobal('fetch', async (_: string, init: RequestInit) => {
        names.push(new Headers(init.headers).get('X-Obhijatra-Attempt'));
        return answer(ends.shift() ?? 204);
    });
    return names;
}
const message = (attempt?: Attempt) =>
    send('POST', '/messages', { body: '{}' }, attempt ? { attempt } : {}).catch(() => undefined);
afterEach(() => void vi.unstubAllGlobals());

test('what may have arrived without an answer is asked for again under the same name', async () => {
    const attempt = new Attempt();
    const names = server('lost', 502, 'cut', 200, 200);
    for (let i = 0; i < 5; i++) await message(attempt);
    expect(names[0]).toMatch(NAME);
    expect(names.slice(0, 4)).toEqual(Array(4).fill(names[0]));
    expect(names[4]).not.toBe(names[0]);
});

test('a refusal from before the work does not make the page forget that it has asked before', async () => {
    for (const refusal of [401, 403, 422, 429, 'confirm_password', 'rights_changed', 'other_person']) {
        const attempt = new Attempt();
        const names = server('lost', refusal, 200);
        for (let i = 0; i < 3; i++) await message(attempt);
        expect(new Set(names).size, String(refusal)).toBe(1);
    }
});

test('whoever was told that the first try arrived asks for something new after that', async () => {
    const attempt = new Attempt();
    const names = server('lost', 'arrived_before', 200);
    for (let i = 0; i < 3; i++) await message(attempt);
    expect(names[1]).toBe(names[0]);
    expect(names[2]).not.toBe(names[0]);
});

test('a page that is opened anew wants another thing, also at the same address', async () => {
    const names = server('lost', 'lost');
    const page = () => useSubmit([], (attempt) => send('POST', '/messages', {}, { attempt }));
    const first = page();
    await first.submit();
    await page().submit();
    await first.submit();
    expect(names[1]).not.toBe(names[0]);
    expect(names[2]).toBe(names[0]);
});

test('a dialog keeps the name until its page has been read again after it was closed', async () => {
    const [page, open] = [shallowRef({}), ref(true)];
    const read = vi.fn();
    const attempt = useAttempt(() => page.value, { open: () => open.value, read });
    const names = server('lost', 'lost', 'lost', 200);
    await message(attempt);
    page.value = {}; // for another reason: the text and the failure are still in the dialog
    await nextTick();
    expect(read).not.toHaveBeenCalled();
    open.value = false;
    await nextTick();
    expect(read).toHaveBeenCalledTimes(1);
    open.value = true; // before the page has come
    await message(attempt);
    page.value = {};
    await nextTick();
    await message(attempt);
    expect(new Set(names).size).toBe(1);
    open.value = false;
    await nextTick();
    page.value = {};
    await nextTick();
    await message(attempt);
    expect(names[3]).not.toBe(names[0]);
});

test('a page is read again when a dialog closes after a lost answer, and only then', async () => {
    const page = shallowRef({});
    const after = async (...ends: End[]) => {
        const open = ref(true);
        const read = vi.fn();
        const attempt = useAttempt(() => page.value, { open: () => open.value, read });
        server(...ends);
        for (const _ of ends) await message(attempt);
        open.value = false;
        await nextTick();
        return read.mock.calls.length;
    };
    expect(await after(200)).toBe(0);
    expect(await after(422)).toBe(0);
    expect(await after('lost', 200)).toBe(0);
    expect(await after('lost')).toBe(1);
    expect(await after(502)).toBe(1);
    // Whoever is told that it arrived has not seen it yet.
    expect(await after('lost', 'arrived_before')).toBe(1);
});

test('a page that is read again while its button is at work changes nothing about the name', async () => {
    const page = shallowRef({});
    const attempt = useAttempt(() => page.value);
    let cut!: (why: Error) => void;
    vi.stubGlobal('fetch', () => new Promise((_, lose) => (cut = lose)));
    const { name } = attempt;
    const pressed = message(attempt);
    page.value = {};
    await nextTick();
    cut(new TypeError('Failed to fetch'));
    await pressed;
    expect(attempt).toMatchObject({ name, unseen: true });
    page.value = {};
    await nextTick();
    expect(attempt.name).not.toBe(name);
});

test('files are the same when their names and what is in them are', async () => {
    const file = (text: string, name = 'wells.csv') => new File([text], name);
    const long = 'a'.repeat((1 << 20) + 5);
    expect(await sameFiles([file(long), file('')], [file(long), file('')])).toBe(true);
    for (const [a, b] of [
        [[file('x')], []],
        [[file('x')], [file('y')]],
        [[file(long)], [file(`${long.slice(1)}b`)]],
        [[file('x')], [file('x', 'pumps.csv')]],
        [
            [file('x'), file('y')],
            [file('y'), file('x')],
        ],
    ] as const)
        expect(await sameFiles(a, b)).toBe(false);
    const gone = Object.assign(file('x'), {
        slice: () => ({ arrayBuffer: () => Promise.reject(new Error()) }),
    });
    expect(await sameFiles([gone], [file('x')])).toBe(false);
});

test('what only looks has no name', async () => {
    const names = server(200, 200);
    await message();
    await call('POST /api/v1/forms/{form}/submissions/query', {
        path: { form: 'a' },
        body: { records: {}, sort: '', desc: false, cursor: '', limit: 1, fields: [], count: false },
    }).catch(() => undefined);
    expect(names).toEqual([null, null]);
});

test('taking something back is one thing, however often it has to be tried', async () => {
    const names = server('lost', 'lost', 204);
    const done = undo('It was not brought back', (attempt) => send('POST', '/restore', {}, { attempt }));
    await vi.waitFor(() => expect(asked).toHaveLength(1));
    const { question, answer: close } = asked[0]!;
    await question.work!().catch(() => undefined);
    await question.work!();
    close(true);
    expect(await done).toBe(true);
    expect(names[0]).toMatch(NAME);
    expect(new Set(names).size).toBe(1);
});
