// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterEach, expect, test, vi } from 'vitest';
import { useSubmit } from '@/console/form';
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
