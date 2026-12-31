// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { createHash } from 'node:crypto';
import { Decrypter, generateHybridIdentity, identityToRecipient } from 'age-encryption';
import { afterEach, describe, expect, it, vi } from 'vitest';
import { aboutDevice } from '@/device/about';
import { openOpener, openSealer, stretchPin } from '@/device/crypto/background';
import { base64url, fromBase64url, utf8 } from '@/device/crypto/encoding';
import { sha256, sha256Base64url, sha256OfPieces } from '@/device/crypto/hash';
import { newSigningKey, publicJwk, sign, thumbprint, verify, verifySelfSigned } from '@/device/crypto/jws';
import { randomBytes } from '@/device/crypto/random';
import { TestKey, check } from './server';
import './shared/crypto';
import './shared/messages';

const nodeHash = (b: Uint8Array | string) => createHash('sha256').update(b).digest('hex');

describe('compared with Node', () => {
    it('writes the same base64url for every length', () => {
        for (let n = 0; n < 70; n++) {
            const bytes = randomBytes(n);
            const written = base64url(bytes);
            expect(written).toBe(Buffer.from(bytes).toString('base64url'));
            expect(fromBase64url(written)).toEqual(bytes);
        }
    });

    it('makes the same hashes', async () => {
        const bytes = randomBytes(60_000);
        expect(await sha256(bytes)).toBe(nodeHash(bytes));
        expect(await sha256('অভিযাত্রা')).toBe(nodeHash('অভিযাত্রা'));
        expect(await sha256Base64url('')).toBe('47DEQpj8HBSa-_TImW-5JCeuQeRkm5NMpJWZG3hSuFU');
        const pieces = async function* () {
            for (let at = 0; at < bytes.length; at += 33_333) yield bytes.subarray(at, at + 33_333);
        };
        expect(await sha256OfPieces(pieces())).toBe(nodeHash(bytes));
    });
});

describe('a worker that lets its page down', () => {
    afterEach(() => vi.unstubAllGlobals());

    const cost = { memory: 64, passes: 1, lanes: 1 };
    const salt = utf8('somesaltsomesalt');

    /** A worker that fails at one kind of message. Returns the messages that it got, and what became of it. */
    function lost(at: string) {
        const got: string[] = [];
        const ended = vi.fn();
        class Lost extends EventTarget {
            constructor() {
                super();
                this.says({ type: 'ready' });
            }
            postMessage(m: { type: string }) {
                got.push(m.type);
                this.says(
                    m.type === at ? { type: 'failed', message: 'error' } : { type: 'done', result: null },
                );
            }
            terminate = ended;
            private says = (data: object) =>
                setTimeout(() => this.dispatchEvent(new MessageEvent('message', { data })));
        }
        vi.stubGlobal('Worker', Lost);
        return { got, ended };
    }

    it.each([
        ['did not get its part of the app', 'get', ['get']],
        ['fails at the PIN', 'stretch', ['get', 'stretch']],
    ])('does not lock anybody out when it %s', async (_, at, messages) => {
        const { got, ended } = lost(at);
        const secret = await stretchPin('580264', salt, cost);
        vi.unstubAllGlobals();
        expect(secret).toEqual(await stretchPin('580264', salt, cost));
        expect(got).toEqual(messages);
        expect(ended).toHaveBeenCalledOnce();
    });

    it('does not stop anybody from finishing a record or reading one', async () => {
        const identity = await generateHybridIdentity();
        const { got, ended } = lost('get');
        const sealer = await openSealer([await identityToRecipient(identity)]);
        const pieces: Uint8Array[] = [];
        const parts = [utf8('hel'), utf8('lo'), null];
        await sealer.seal(
            async () => parts.shift() ?? null,
            async (p) => void pieces.push(p),
        );
        const opener = await openOpener(identity, 1);
        const opened = await opener.open(new Uint8Array(Buffer.concat(pieces)));
        expect(new TextDecoder().decode(opened)).toBe('hello');
        expect(got).toEqual(['get', 'get']);
        expect(ended).toHaveBeenCalledTimes(2);
    });
});

describe('a browser without X25519 of its own', () => {
    afterEach(() => vi.restoreAllMocks());

    it('seals all the same', async () => {
        const identity = await generateHybridIdentity();
        const recipient = await identityToRecipient(identity);
        const { importKey } = crypto.subtle;
        vi.spyOn(crypto.subtle, 'importKey').mockImplementation(((
            ...args: [never, never, never, never, never]
        ) => {
            const [, , algorithm] = args as unknown as [unknown, unknown, { name?: string }];
            if (algorithm.name === 'X25519')
                return Promise.reject(new DOMException('unknown', 'NotSupportedError'));
            return importKey.apply(crypto.subtle, args);
        }) as never);
        const sealer = await openSealer([recipient]);
        const pieces: Uint8Array[] = [];
        let left: Uint8Array<ArrayBuffer> | null = utf8('hello');
        await sealer.seal(
            async () => {
                const next = left;
                left = null;
                return next;
            },
            async (p) => void pieces.push(p),
        );
        const age = new Decrypter();
        age.addIdentity(identity);
        expect(await age.decrypt(new Uint8Array(Buffer.concat(pieces)), 'text')).toBe('hello');
    });
});

describe('signed messages and other software', () => {
    it('signs messages that other software accepts', async () => {
        const mine = await newSigningKey();
        const message = await sign('package', { v: 1, name: 'রহিমা' }, mine);
        expect(check(message, 'package', mine.jwk as never)).toEqual({ v: 1, name: 'রহিমা' });
        expect(message.length).toBeLessThan(500);
        await expect(crypto.subtle.exportKey('jwk', mine.private)).rejects.toThrow();
    });

    it('refuses a message that is too large', async () => {
        const site = TestKey.make();
        const large = site.sign('page', { a: 'x'.repeat(1 << 20) });
        expect(await verify(large, 'page', site.jwk as never)).toBeNull();
    });

    it('names keys as RFC 7638 does', async () => {
        const other = TestKey.make();
        expect(await thumbprint(publicJwk(other.jwk) as never)).toBe(other.kid);
    });

    it('refuses keys that are not on P-256', async () => {
        const good = TestKey.make().jwk;
        expect(publicJwk(good)).toEqual(good);
        for (const bad of [
            null,
            {},
            { ...good, crv: 'P-384' },
            { ...good, kty: 'RSA' },
            { ...good, x: 'AAAA' },
            { ...good, y: 5 },
            { ...good, x: `${good.x as string}=` },
        ]) {
            expect(publicJwk(bad)).toBeNull();
        }
        const site = TestKey.make();
        const offCurve = { ...site.jwk, y: base64url(new Uint8Array(32).fill(1)) };
        expect(await verify(site.sign('page', {}), 'page', offCurve as never)).toBeNull();
        expect(publicJwk({ ...good, d: 'secret' })).toEqual(good);
    });

    it('opens a message that carries its own key only if that key signed it', async () => {
        const site = TestKey.make();
        const own = await verifySelfSigned(site.sign('site', { v: 1, jwk: site.jwk }), 'site');
        expect(own?.key.kid).toBe(site.kid);
        const foreign = site.sign('site', { v: 1, jwk: TestKey.make().jwk });
        expect(await verifySelfSigned(foreign, 'site')).toBeNull();
        expect(await verifySelfSigned(site.sign('site', { v: 1 }), 'site')).toBeNull();
        expect(await verifySelfSigned('nonsense', 'site')).toBeNull();
    });
});

describe('what the server is told about the device', () => {
    it.each([
        [
            'Mozilla/5.0 (iPhone; CPU iPhone OS 18_6 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/26.0 Mobile/15E148 Safari/604.1',
            5,
            'iOS 18',
            'Safari 26',
        ],
        [
            'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15',
            5,
            'iPadOS',
            'Safari 17',
        ],
        [
            'Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/17.4 Safari/605.1.15',
            0,
            'macOS',
            'Safari 17',
        ],
        [
            'Mozilla/5.0 (Linux; Android 10; K) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Mobile Safari/537.36',
            5,
            'Android 10',
            'Chrome 143',
        ],
        [
            'Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/143.0.0.0 Safari/537.36 Edg/143.0.0.0',
            0,
            'Windows',
            'Edge 143',
        ],
        ['Mozilla/5.0 (X11; Linux x86_64; rv:140.0) Gecko/20100101 Firefox/140.0', 0, 'Linux', 'Firefox 140'],
        ['something else', 0, 'unknown', 'unknown'],
    ])('%s', (agent, touch, os, model) => {
        expect(aboutDevice(agent, touch)).toEqual({ os, model });
    });
});
