// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Routes } from './types.gen';

/** An answer from the server that is not a success. `code` is what the wording is chosen by. */
export class ApiError extends Error {
    constructor(
        readonly status: number,
        readonly code: string,
        readonly fields: Record<string, string> = {},
        detail = '',
    ) {
        super(detail || code);
        this.name = 'ApiError';
    }
}

type Names<P extends string> = P extends `${string}{${infer N}}${infer R}` ? N | Names<R> : never;
type Params<K extends string> = [Names<K>] extends [never] ? object : { path: Record<Names<K>, string> };
type Body<K extends keyof Routes> = Routes[K]['in'] extends void ? object : { body: Routes[K]['in'] };

export type CallOptions<K extends keyof Routes> = Params<K> &
    Body<K> & {
        query?: Record<string, string | number | boolean | undefined>;
        signal?: AbortSignal;
        /** Set for calls the person did not cause, so that they do not keep a session alive. */
        background?: boolean;
    };

type Loose = {
    path?: Record<string, string>;
    body?: unknown;
    query?: Record<string, string | number | boolean | undefined>;
    signal?: AbortSignal;
    background?: boolean;
};

export function address(route: string, o: Pick<Loose, 'path' | 'query'> = {}): string {
    const path = route
        .slice(route.indexOf(' ') + 1)
        .replace(/\{(\w+)\}/g, (_, n: string) => encodeURIComponent(o.path?.[n] ?? ''));
    const q = new URLSearchParams();
    for (const [k, v] of Object.entries(o.query ?? {})) if (v !== undefined && v !== '') q.set(k, String(v));
    const s = q.toString();
    return s ? `${path}?${s}` : path;
}

/** Turns a failed response into an ApiError. */
export async function problem(res: Response): Promise<ApiError> {
    try {
        const p = (await res.json()) as { code?: string; fields?: Record<string, string>; detail?: string };
        return new ApiError(res.status, p.code ?? 'internal', p.fields, p.detail);
    } catch {
        return new ApiError(res.status, 'internal');
    }
}

/** What is known about a request while it is on its way. */
export interface Asked {
    /** The person did not cause it, so nothing about it may interrupt them. */
    background: boolean;
    /** It carries a file or a large text, so it may take long. */
    heavy: boolean;
}

/**
 * Stands between the pages and the server: `go` sends the request and throws an ApiError when it
 * fails. It may be called again, for example after the person has entered their password.
 */
export type Around = (go: () => Promise<Response>, asked: Asked) => Promise<Response>;

let around: Around = (go) => go();

/** Lets a part of the website watch every request it sends; see console/requests.ts. */
export function watchRequests(a: Around): void {
    around = a;
}

let whose: () => string | undefined = () => undefined;

/** Says with every request whose pages these are; the server refuses it when somebody else has signed in. */
export function sendAs(person: typeof whose): void {
    whose = person;
}

/** Attempts of which nobody knows whether they arrived, by where they were sent. */
const unsure = new Map<string, string>();

/** crypto.randomUUID() is missing where the website is opened without https. */
function randomName(): string {
    const bytes = crypto.getRandomValues(new Uint8Array(16));
    const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
    return hex.replace(/^(.{8})(.{4})(.{4})(.{4})/, '$1-$2-$3-$4-');
}

/**
 * Sends any request to the server's API and returns the raw response; throws ApiError.
 *
 * On a weak connection something can be done while the answer gets lost, and the person tries again. So
 * each request that makes something has a name, and the next one to the same place has the same name
 * until there is an answer. The server does nothing twice under one name: it answers as it did before,
 * or with `arrived_before` when something else is asked for now.
 */
export function send(
    method: string,
    url: string,
    init: RequestInit = {},
    background = false,
): Promise<Response> {
    const headers = new Headers(init.headers);
    headers.set('X-Obhijatra', background ? 'background' : '1');
    const place = `${method} ${url}`;
    const attempt = method === 'POST' ? (unsure.get(place) ?? randomName()) : null;
    unsure.delete(place);
    if (attempt) headers.set('X-Obhijatra-Attempt', attempt);
    const go = async () => {
        const person = whose();
        if (person) headers.set('X-Obhijatra-Person', person);
        let res: Response;
        try {
            res = await fetch(url, { ...init, method, headers, credentials: 'same-origin' });
        } catch (e) {
            if (attempt) unsure.set(place, attempt);
            if (e instanceof DOMException && e.name === 'AbortError') throw e;
            throw new ApiError(0, 'no_connection');
        }
        // From 500 on it can be a proxy that did not wait for the server.
        if (attempt && res.status >= 500) unsure.set(place, attempt);
        if (!res.ok) throw await problem(res);
        return res;
    };
    const heavy = init.body !== undefined && init.body !== null && typeof init.body !== 'string';
    return around(go, { background, heavy });
}

/** Calls one of the server's routes, for example `call('GET /api/v1/me', {})`. */
export async function call<K extends keyof Routes>(
    route: K,
    options: CallOptions<K>,
): Promise<Routes[K]['out']> {
    const o = options as Loose;
    const init: RequestInit = {};
    if (o.signal) init.signal = o.signal;
    if (o.body !== undefined) {
        init.body = JSON.stringify(o.body);
        init.headers = { 'Content-Type': 'application/json' };
    }
    const res = await send(route.slice(0, route.indexOf(' ')), address(route, o), init, o.background);
    return (res.status === 204 ? undefined : await res.json()) as Routes[K]['out'];
}
