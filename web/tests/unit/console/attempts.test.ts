// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterEach, expect, test, vi } from 'vitest';
import { send } from '@/lib/api/client';

const NAME = /^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/;

/** Sends a request that ends like this and returns the name of its attempt. */
async function name(method: string, url: string, end: number | 'lost'): Promise<string | null> {
    const sent = vi.fn<(url: string, init: RequestInit) => Promise<Response>>(async () => {
        if (end === 'lost') throw new TypeError('Failed to fetch');
        return new Response(null, { status: end });
    });
    vi.stubGlobal('fetch', sent);
    await send(method, url, { body: '{}' }).catch(() => undefined);
    return new Headers(sent.mock.calls[0]![1].headers).get('X-Obhijatra-Attempt');
}
afterEach(() => void vi.unstubAllGlobals());

test('what may have arrived without an answer is asked for again under the same name', async () => {
    const first = await name('POST', '/messages', 'lost');
    expect(first).toMatch(NAME);
    expect(await name('POST', '/people', 200)).not.toBe(first);
    expect(await name('POST', '/messages', 502)).toBe(first);
    expect(await name('POST', '/messages', 200)).toBe(first);
    expect(await name('POST', '/messages', 200)).not.toBe(first);
});

test('what was refused or done is over, and the next one has a name of its own', async () => {
    const names = [];
    for (const end of [422, 409, 204, 200]) names.push(await name('POST', '/messages', end));
    expect(new Set(names).size).toBe(4);
});

test('what makes nothing needs no name', async () => {
    expect(await name('PUT', '/people/1', 'lost')).toBeNull();
    expect(await name('DELETE', '/people/1', 200)).toBeNull();
});
