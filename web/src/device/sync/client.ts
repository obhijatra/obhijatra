// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Bytes, concat, text, utf8 } from '../crypto/encoding';
import { sha256Base64url } from '../crypto/hash';
import { parseStrictObject } from '../crypto/json';
import { type SigningKey, sign } from '../crypto/jws';
import { token } from '../crypto/random';
import type { Env } from '../env';
import { DeviceError, type DeviceErrorCode, isCode } from '../errors';
import { type Hello, readHello } from './messages';

/** Where finished requests are reported; the connection check learns from them. */
export interface Witness {
    request(at: number, ok: boolean): void;
    transfer(at: number, bytes: number, ms: number): void;
}

export interface Request {
    method: 'GET' | 'POST' | 'PATCH';
    path: string;
    body?: Bytes;
    type?: string;
    headers?: Record<string, string>;
    /** Statuses besides 2xx that the caller deals with. */
    expect?: number[];
    signal?: AbortSignal;
}

const helloTimeoutMs = 8000;
/** A body from which nothing has come for this long is given up. */
const stallMs = 30_000;
/** Requests may take this long, plus the time their bodies need at the slowest useful speed. */
const baseTimeoutMs = 30_000;
const slowestBytesPerMs = 2;
/** A nonce lives for 10 minutes; leave a margin. */
const nonceLifeMs = 8 * 60_000;

const refusals: DeviceErrorCode[] = [
    'nonce_expired',
    'bad_signature',
    'unknown_device',
    'device_revoked',
    'account_disabled',
    'code_invalid',
    'too_many_attempts',
    'key_in_use',
    'cannot_open',
];

/** Speaks to one server in signed requests (contracts/osp-v1.md, sections 1 and 2). */
export class Client {
    /** Milliseconds by which this device's clock differs from the server's, if that is worth a word. */
    clockSkew: number | undefined;

    private nonce: { value: string; at: number } | undefined;

    constructor(
        private readonly env: Env,
        private readonly url: string,
        private readonly site: string,
        private readonly key: SigningKey,
        private readonly witness?: Witness,
    ) {}

    /** Asks the server who it is. Also the probe of the connection check. */
    async hello(): Promise<Hello> {
        const hello = await sayHello(this.env, this.url);
        this.remember(hello.nonce);
        return hello;
    }

    /**
     * Sends a signed request. A nonce that has expired is replaced once. Throws a DeviceError for
     * every answer that is neither 2xx nor expected.
     */
    async send(r: Request): Promise<Answer> {
        if (!this.nonce || this.env.now() - this.nonce.at > nonceLifeMs) await this.hello();
        try {
            return await this.once(r);
        } catch (e) {
            if (!isCode(e, 'nonce_expired')) throw e;
            return this.once(r);
        }
    }

    private async once(r: Request): Promise<Answer> {
        const j = token();
        const claims = {
            s: this.site,
            m: r.method,
            u: r.path,
            n: this.nonce?.value ?? '',
            j,
            t: this.env.now(),
            ...(r.body && { b: await sha256Base64url(r.body) }),
        };
        const headers: Record<string, string> = {
            ...r.headers,
            'Obhijatra-Request': await sign('request', claims, this.key),
        };
        if (r.body) headers['Content-Type'] = r.type ?? 'application/json';
        const size = r.body?.length ?? 0;
        const timeout = baseTimeoutMs + size / slowestBytesPerMs;
        const start = this.env.elapsed();
        let res: Response;
        try {
            const init = { method: r.method, headers, body: r.body ?? null };
            res = await request(this.env, this.url + r.path, init, timeout, r.signal);
        } catch (e) {
            this.witness?.request(this.env.now(), false);
            throw e;
        }
        this.remember(res.headers.get('Obhijatra-Nonce'));
        const skew = Number(res.headers.get('Obhijatra-Clock-Skew') ?? Number.NaN);
        this.clockSkew = Number.isFinite(skew) ? skew : undefined;
        if (res.ok || r.expect?.includes(res.status)) {
            this.witness?.request(this.env.now(), true);
            this.witness?.transfer(this.env.now(), size, this.env.elapsed() - start);
            return new Answer(this.env, res, j, this.witness);
        }
        const error = await refusal(new Answer(this.env, res, j));
        // A refusal in the server's own words shows that the connection works. Anything else may come
        // from a login page or a proxy on the way.
        this.witness?.request(this.env.now(), error.code !== 'server_error');
        throw error;
    }

    private remember(nonce: string | null): void {
        if (nonce) this.nonce = { value: nonce, at: this.env.now() };
    }
}

/** Asks for something that needs no identity. */
export async function askOpenly(env: Env, url: string): Promise<Answer> {
    const answer = new Answer(env, await request(env, url, { method: 'GET' }, helloTimeoutMs), '');
    if (answer.status !== 200) throw await refusal(answer);
    return answer;
}

export async function sayHello(env: Env, url: string): Promise<Hello> {
    const answer = await askOpenly(env, `${url}/osp/v1/hello`);
    const hello = readHello(await answer.json(4096));
    if (!hello) throw new DeviceError('server_error', { status: answer.status });
    if (!hello.osp.includes(1)) throw new DeviceError('not_supported');
    return hello;
}

/** Fetches with a time limit, which ends when the head of the answer is here; bodies have their own. */
async function request(
    env: Env,
    url: string,
    init: RequestInit,
    timeoutMs: number,
    signal?: AbortSignal,
): Promise<Response> {
    const stop = new AbortController();
    const cancel = () => stop.abort();
    signal?.addEventListener('abort', cancel);
    const done = new AbortController();
    void env.sleep(timeoutMs, done.signal).then(() => {
        if (!done.signal.aborted) stop.abort();
    });
    try {
        if (signal?.aborted) stop.abort();
        return await env.fetch(url, {
            ...init,
            signal: stop.signal,
            cache: 'no-store',
            credentials: 'omit',
            redirect: 'error',
            referrerPolicy: 'no-referrer',
        });
    } catch (e) {
        throw new DeviceError('no_connection', { status: 0 }, e);
    } finally {
        done.abort();
        signal?.removeEventListener('abort', cancel);
    }
}

/** A server's answer whose body has not been read yet. */
export class Answer {
    readonly status: number;
    readonly headers: Headers;

    constructor(
        private readonly env: Env,
        private readonly response: Response,
        /** The "j" of the request, which a page must repeat. */
        readonly j: string,
        private readonly witness?: Witness,
    ) {
        this.status = response.status;
        this.headers = response.headers;
    }

    /** The body as it arrives. */
    async *pieces(): AsyncGenerator<Uint8Array> {
        const reader = this.response.body?.getReader();
        if (!reader) return;
        const start = this.env.elapsed();
        let size = 0;
        try {
            for (;;) {
                const next = await this.orStall(reader.read());
                if (next.done) break;
                size += next.value.length;
                yield next.value;
            }
            this.witness?.transfer(this.env.now(), size, this.env.elapsed() - start);
        } catch (e) {
            if (e instanceof DeviceError) throw e;
            throw new DeviceError('no_connection', { status: 0 }, e);
        } finally {
            // Also stops the transfer when the reader has had enough. Nothing waits for it.
            void reader.cancel().catch(() => {});
        }
    }

    /** The whole body, if it is not larger than limit. */
    async bytes(limit: number): Promise<Bytes> {
        const parts: Uint8Array[] = [];
        let size = 0;
        for await (const piece of this.pieces()) {
            size += piece.length;
            if (size > limit) throw new DeviceError('server_error', { status: this.status });
            parts.push(piece);
        }
        return concat(...parts);
    }

    async json(limit: number): Promise<Record<string, unknown>> {
        const body = await this.bytes(limit);
        try {
            return parseStrictObject(text(body));
        } catch (e) {
            throw new DeviceError('server_error', { status: this.status }, e);
        }
    }

    private async orStall<T>(read: Promise<T>): Promise<T> {
        const arrived = new AbortController();
        const stalled = this.env.sleep(stallMs, arrived.signal).then(() => {
            if (arrived.signal.aborted) return new Promise<never>(() => {});
            throw new DeviceError('no_connection', { status: 0 });
        });
        try {
            return await Promise.race([read, stalled]);
        } finally {
            arrived.abort();
        }
    }
}

async function refusal(answer: Answer): Promise<DeviceError> {
    const waitMs = retryAfter(answer.headers.get('Retry-After'));
    let code: unknown;
    try {
        code = (await answer.json(64 << 10)).code;
    } catch {
        // Not one of the server's own answers.
    }
    const facts = {
        status: answer.status,
        ...(waitMs !== undefined && { waitMs }),
        ...(typeof code === 'string' && { reason: code }),
    };
    // Too many requests, a slow connection, or a server at its limit: none of it is about this request.
    if ([408, 429, 503].includes(answer.status)) {
        return new DeviceError(code === 'too_many_attempts' ? code : 'busy', facts);
    }
    const known = refusals.find((c) => c === code);
    if (known) return new DeviceError(known, facts);
    return new DeviceError(
        typeof code === 'string' && answer.status < 500 ? 'refused' : 'server_error',
        facts,
    );
}

function retryAfter(value: string | null): number | undefined {
    const seconds = Number(value ?? Number.NaN);
    return Number.isFinite(seconds) && seconds >= 0 ? seconds * 1000 : undefined;
}

export const jsonBody = (value: unknown): Bytes => utf8(JSON.stringify(value));
