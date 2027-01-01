// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { afterEach, expect, it, vi } from 'vitest';
import { ApiError, address, call, send } from './client';

afterEach(() => vi.unstubAllGlobals());

const answer = (status: number, body?: unknown) =>
    vi.fn(async () => new Response(body === undefined ? null : JSON.stringify(body), { status }));

it('puts names and searches into addresses safely', () => {
    expect(address('GET /api/v1/projects/{project}/team', { path: { project: 'a/../b' } })).toBe(
        '/api/v1/projects/a%2F..%2Fb/team',
    );
    expect(address('GET /x', { query: { q: 'ক & খ', none: undefined, empty: '', page: 2 } })).toBe(
        `/x?q=${encodeURIComponent('ক')}+%26+${encodeURIComponent('খ')}&page=2`,
    );
});

it('sends JSON with the header that proves the call is ours', async () => {
    const fetch = answer(204);
    vi.stubGlobal('fetch', fetch);
    await expect(call('POST /api/v1/me/confirm', { body: { password: 'x' } })).resolves.toBeUndefined();
    const [url, init] = fetch.mock.calls[0] as unknown as [string, RequestInit];
    expect(url).toBe('/api/v1/me/confirm');
    expect(init.method).toBe('POST');
    expect(init.body).toBe('{"password":"x"}');
    expect(new Headers(init.headers).get('X-Obhijatra')).toBe('1');
});

it('turns refusals into errors with a code', async () => {
    vi.stubGlobal('fetch', answer(422, { code: 'invalid', fields: { name: 'name_invalid' } }));
    const e = await call('GET /api/v1/me', {}).catch((e: unknown) => e);
    expect(e).toBeInstanceOf(ApiError);
    expect(e).toMatchObject({ status: 422, code: 'invalid', fields: { name: 'name_invalid' } });
});

it('knows the code of a refusal without a body, as HEAD gets it', async () => {
    const refused = (headers?: HeadersInit) =>
        vi.stubGlobal(
            'fetch',
            vi.fn(async () => new Response(null, { status: 429, ...(headers && { headers }) })),
        );
    refused({ 'X-Obhijatra-Problem': 'too_many_exports' });
    await expect(send('HEAD', '/file')).rejects.toMatchObject({ status: 429, code: 'too_many_exports' });
    // Something between the browser and the server has answered.
    refused();
    await expect(send('HEAD', '/file')).rejects.toMatchObject({ status: 429, code: 'internal' });
});

it('tells a missing connection from an unreadable answer', async () => {
    vi.stubGlobal('fetch', vi.fn().mockRejectedValue(new TypeError('Failed to fetch')));
    await expect(call('GET /api/v1/me', {})).rejects.toMatchObject({ status: 0, code: 'no_connection' });
    vi.stubGlobal(
        'fetch',
        vi.fn(async () => new Response('<html>', { status: 502 })),
    );
    await expect(call('GET /api/v1/me', {})).rejects.toMatchObject({ status: 502, code: 'internal' });
});
