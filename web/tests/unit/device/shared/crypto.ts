// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// These tests use nothing but what browsers have, so they run both in Node and in a real browser.
import { Decrypter, generateHybridIdentity, identityToRecipient } from 'age-encryption';
import { describe, expect, it } from 'vitest';
import ageVectors from '../../../../../contracts/vectors/age.json';
import contentVectors from '../../../../../contracts/vectors/content.json';
import vectors from '../../../../../contracts/vectors/jws.json';
import { openOpener, openSealer, stretchPin } from '@/device/crypto/background';
import { lockBytes, lockJson, openBytes, openJson } from '@/device/crypto/box';
import { isFileName, NOT_THIS_KEY, plainType, readContent, writeContent } from '@/device/crypto/content';
import { type Bytes, base64url, concat, fromBase64url, hex, text, utf8 } from '@/device/crypto/encoding';
import { sha256 } from '@/device/crypto/hash';
import { parseStrictObject, wholeText } from '@/device/crypto/json';
import {
    type Kind,
    newSigningKey,
    publicJwk,
    sign,
    signedHash,
    thumbprint,
    verify,
} from '@/device/crypto/jws';
import { randomBytes, token, uuid } from '@/device/crypto/random';
import { newDataKey } from '@/device/vault/pin';

describe('base64url', () => {
    it('reads what it writes', () => {
        for (const n of [0, 1, 2, 3, 4, 31, 32, 60_000]) {
            const bytes = randomBytes(n);
            expect(fromBase64url(base64url(bytes))).toEqual(bytes);
        }
        expect(base64url(new Uint8Array([251, 255, 191]))).toBe('-_-_');
    });

    it.each(['A', 'AAAAA', 'AA==', 'A A', 'AA\n', 'A+', 'A/', 'AB', 'AAB', 'é'])('refuses %j', (s) => {
        expect(fromBase64url(s)).toBeNull();
    });
});

describe('strict JSON', () => {
    it.each([
        '{"a":1,"a":2}',
        '{"a":{"b":1,"b":1}}',
        '{"a":[{"b":1,"b":1}]}',
        '{"a":1,"\\u0061":2}',
        '[]',
        'null',
        '"a"',
        '{} {}',
        `${'{"a":'.repeat(65)}1${'}'.repeat(65)}`,
        '{"a":"\\ud83d"}',
        '{"a":"\\ude00\\ud83d"}',
        '{"\\ud83d":1}',
    ])('refuses %s', (s) => {
        expect(() => parseStrictObject(s)).toThrow(SyntaxError);
    });

    it('accepts the same name in different objects, and brackets and quotes inside text', () => {
        const value = { a: { b: 1 }, c: [{ b: 2 }, { b: 3 }], d: '{"b":1,"b":2}', e: '\\"', f: ['b', 'b'] };
        expect(parseStrictObject(JSON.stringify(value))).toEqual(value);
    });

    it('accepts 64 levels, whole pairs, and a backslash before something like an escape', () => {
        const deep = `${'{"a":'.repeat(64)}1${'}'.repeat(64)}`;
        expect(parseStrictObject(deep)).toEqual(JSON.parse(deep));
        expect(parseStrictObject('{"a":"\\ud83d\\ude00","b":"\\\\ud83d"}')).toEqual({
            a: '😀',
            b: '\\ud83d',
        });
    });

    it('makes text whole', () => {
        expect(wholeText('a\ud83db 😀 \ude00\ud83d')).toBe('a\ufffdb 😀 \ufffd\ufffd');
    });
});

describe('signed messages', () => {
    const kind = vectors.kind as Kind;
    const key = publicJwk(vectors.jwk);

    it('has a key in the vectors', () => expect(key).not.toBeNull());

    it.each(vectors.good.map((v) => [v.name, v] as const))('accepts: %s', async (_name, v) => {
        expect(await verify(v.message, kind, key as never)).toEqual(v.payload);
    });

    it.each(vectors.bad.map((v) => [v.name, v] as const))('refuses: %s', async (_name, v) => {
        const own = 'jwk' in v ? v.jwk : undefined;
        // A key that this app would not even take in is refused with everything it signed.
        const used = own ? publicJwk(own) : key;
        expect(used && (await verify(v.message, kind, used))).toBeNull();
    });

    it('signs with a key that cannot be read out', async () => {
        const mine = await newSigningKey();
        const message = await sign('package', { v: 1, name: 'রহিমা' }, mine);
        expect(await verify(message, 'package', mine.jwk)).toEqual({ v: 1, name: 'রহিমা' });
        expect(await verify(message, 'receipt', mine.jwk)).toBeNull();
        expect(mine.private.extractable).toBe(false);
        await expect(crypto.subtle.exportKey('jwk', mine.private)).rejects.toThrow();
    });

    it('gives a message a hash that does not depend on its signature', async () => {
        const mine = await newSigningKey();
        const [a, b] = [await sign('package', { v: 1 }, mine), await sign('package', { v: 1 }, mine)];
        expect(a).not.toBe(b);
        expect(await signedHash(a)).toBe(await signedHash(b));
        expect(await signedHash(a)).toBe(await sha256(a.split('.').slice(0, 2).join('.')));
        expect(await signedHash(a)).not.toBe(await signedHash(await sign('package', { v: 2 }, mine)));
    });

    it('knows the key of the vectors by its thumbprint', async () => {
        const [header] = (vectors.good[0]?.message ?? '').split('.');
        const { kid } = parseStrictObject(text(fromBase64url(header ?? '') as Bytes));
        expect(await thumbprint(key as never)).toBe(kid);
    });
});

describe('the content of a package', () => {
    const read = (v: { content?: string; content_base64?: string }) => {
        try {
            const source = v.content ?? text(fromBase64url(v.content_base64 ?? '') as Bytes);
            return readContent(source, contentVectors.sealed);
        } catch {
            return null;
        }
    };

    it.each(contentVectors.good.map((v) => [v.name, v] as const))('accepts: %s', (_name, v) => {
        expect(read(v)).toEqual({ instance: v.instance, files: v.files ?? [] });
    });

    it.each(contentVectors.bad.map((v) => [v.name, v] as const))('refuses: %s', (_name, v) => {
        expect(read(v)).toBeNull();
    });

    it('is written so that a server accepts it, whatever a browser let people type', () => {
        const blob = { sha256: 'b'.repeat(64), size: 900 };
        const file = { name: 'ছবি.jpg', type: 'image/jpeg', size: 5, sha256: 'a'.repeat(64) };
        const files = [
            { ...file, blob: blob.sha256 },
            { ...file, name: '2.jpg', from: 'uuid:earlier' },
        ];
        const source = writeContent('<a>\ud83d 😀 রহিমা</a>', files, { app: 'web' });
        expect(readContent(source, [blob])).toEqual({ instance: '<a>\ufffd 😀 রহিমা</a>', files });
        const both = writeContent('<a/>', [{ ...file, blob: blob.sha256, from: 'uuid:earlier' }], {});
        expect(readContent(both, [blob])).toBeNull();
    });

    it.each([
        ['image/jpeg', 'image/jpeg'],
        ['audio/webm;codecs=opus', 'audio/webm'],
        ['Text/CSV; charset=utf-8', 'text/csv'],
        ['', ''],
        ['jpeg', ''],
        ['image/jpeg\r\nX: 1', ''],
    ])('names the type %j as %j', (type, plain) => expect(plainType(type)).toBe(plain));

    it.each(['1.jpg', 'ছবি ১.jpg', '😀'.repeat(200)])('allows the file name %s', (name) => {
        expect(isFileName(name)).toBe(true);
    });

    it.each(['', '..', '.a', 'a/b', 'a\\b', 'a\u0000', 'a\u0085', 'a\ud83d', 'a'.repeat(201)])(
        'refuses the file name %j',
        (name) => expect(isFileName(name)).toBe(false),
    );
});

describe('random names', () => {
    it('makes version 4 UUIDs and tokens of 128 bits', () => {
        expect(uuid()).toMatch(/^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/);
        expect(fromBase64url(token())?.length).toBe(16);
        expect(new Set(Array.from({ length: 1000 }, token)).size).toBe(1000);
    });
});

describe('sealing', () => {
    async function sealed(plain: Bytes, recipients: string[], readSize = 1 << 20) {
        const sealer = await openSealer(recipients);
        const pieces: Uint8Array[] = [];
        let at = 0;
        const result = await sealer.seal(
            async () => {
                if (at >= plain.length) return null;
                const piece = plain.slice(at, at + readSize);
                at += readSize;
                return piece;
            },
            async (piece) => {
                pieces.push(piece.slice());
            },
        );
        sealer.close();
        return { result, pieces, bytes: concat(...pieces) };
    }

    const open = async (identity: string, bytes: Bytes): Promise<Bytes> => {
        const age = new Decrypter();
        age.addIdentity(identity);
        return new Uint8Array(await age.decrypt(bytes));
    };

    it.each([
        ['nothing', 0, 1 << 20],
        ['one byte', 1, 1 << 20],
        ['exactly one age chunk', 65_536, 1 << 20],
        ['odd pieces', 3_000_001, 77_777],
    ])('opens again: %s', async (_name, size, readSize) => {
        const identity = await generateHybridIdentity();
        const plain = new Uint8Array(size).map((_, i) => i % 251);
        const s = await sealed(plain, [await identityToRecipient(identity)], readSize);
        expect(s.result.plain).toEqual({ sha256: await sha256(plain), size });
        expect(s.result.sealed).toEqual({ sha256: await sha256(s.bytes), size: s.bytes.length });
        // Every piece but the last is full, because their places are computed from their size.
        for (const p of s.pieces.slice(0, -1)) expect(p.length).toBe(1 << 20);
        expect(await sha256(await open(identity, s.bytes))).toBe(await sha256(plain));
    });

    it.each(ageVectors.good.map((v) => [v.name, v] as const))('opens the vector: %s', async (_name, v) => {
        const plain = await open(ageVectors.identity, fromBase64url(v.sealed) as Bytes);
        // Compared by hash: a test runner that prints two long texts takes for ever.
        const wanted = ('text' in v ? (v.text ?? '') : '').repeat(('times' in v ? v.times : 1) ?? 1);
        expect(await sha256(plain)).toBe(await sha256(wanted));
    });

    it.each(ageVectors.bad.map((v) => [v.name, v] as const))('refuses the vector: %s', async (_name, v) => {
        await expect(open(ageVectors.identity, fromBase64url(v.sealed) as Bytes)).rejects.toThrow();
    });

    it('seals to the recipient of the vectors', async () => {
        const s = await sealed(utf8('hello'), [ageVectors.recipient]);
        expect(text(await open(ageVectors.identity, s.bytes))).toBe('hello');
    });

    it('seals to every recipient given, and to nobody else', async () => {
        const [a, b, c] = await Promise.all([1, 2, 3].map(() => generateHybridIdentity()));
        const to = await Promise.all([a, b].map((i) => identityToRecipient(i as string)));
        const s = await sealed(utf8('hello'), to);
        expect(text(await open(a as string, s.bytes))).toBe('hello');
        expect(text(await open(b as string, s.bytes))).toBe('hello');
        await expect(open(c as string, s.bytes)).rejects.toThrow();
    });

    it('refuses recipients that are not hybrid', async () => {
        const classic = 'age1ql3z7hjy54pw3hyww5ayyfg7zqgvc7w3j2elw8zmrj2kg5sfn9aqmcac8p';
        await expect(sealed(utf8('hello'), [classic])).rejects.toThrow('hybrid');
    });

    it('passes on a failure to write', async () => {
        const sealer = await openSealer([await identityToRecipient(await generateHybridIdentity())]);
        const full = () => Promise.reject(new Error('full'));
        await expect(sealer.seal(once(utf8('hello')), full)).rejects.toThrow('full');
    });

    it('passes on a failure to read', async () => {
        const sealer = await openSealer([await identityToRecipient(await generateHybridIdentity())]);
        const broken = () => Promise.reject(new Error('unreadable'));
        await expect(sealer.seal(broken, async () => {})).rejects.toThrow('unreadable');
    });
});

describe('opening', () => {
    it.each(ageVectors.good.map((v) => [v.name, v] as const))('opens the vector: %s', async (_name, v) => {
        const opener = await openOpener(ageVectors.identity);
        const plain = await opener.open(fromBase64url(v.sealed) as Bytes);
        opener.close();
        const wanted = ('text' in v ? (v.text ?? '') : '').repeat(('times' in v ? v.times : 1) ?? 1);
        expect(await sha256(plain)).toBe(await sha256(wanted));
    });

    it.each(ageVectors.bad.map((v) => [v.name, v] as const))('refuses the vector: %s', async (_name, v) => {
        const opener = await openOpener(ageVectors.identity);
        await expect(opener.open(fromBase64url(v.sealed) as Bytes)).rejects.toThrow();
        opener.close();
    });

    it('opens more files at once than there are workers, each with its own content', async () => {
        const sealer = await openSealer([ageVectors.recipient]);
        const files: Bytes[] = [];
        for (let i = 0; i < 7; i++) {
            const pieces: Uint8Array[] = [];
            await sealer.seal(once(utf8(`file ${i}`)), async (piece) => void pieces.push(piece.slice()));
            files.push(concat(...pieces));
        }
        sealer.close();
        const opener = await openOpener(ageVectors.identity, 2);
        const plain = await Promise.all(files.map((f) => opener.open(f)));
        opener.close();
        expect(plain.map(text)).toEqual(files.map((_, i) => `file ${i}`));
    });

    it('says that a file was sealed to another key, and goes on with the next', async () => {
        const mine = await generateHybridIdentity();
        const sealer = await openSealer([await identityToRecipient(mine)]);
        const pieces: Uint8Array[] = [];
        await sealer.seal(once(utf8('hello')), async (piece) => void pieces.push(piece.slice()));
        sealer.close();
        const other = await openOpener(ageVectors.identity);
        await expect(other.open(concat(...pieces))).rejects.toThrow(NOT_THIS_KEY);
        other.close();
        const opener = await openOpener(mine);
        expect(text(await opener.open(concat(...pieces)))).toBe('hello');
        opener.close();
    });
});

function once(bytes: Bytes) {
    let left: Bytes | null = bytes;
    return async () => {
        const next = left;
        left = null;
        return next;
    };
}

describe('Argon2id', () => {
    it('gives the result of the reference implementation', async () => {
        // echo -n password | argon2 somesaltsomesalt -id -t 2 -k 19456 -p 1, checked with Go's argon2 package
        const out = await stretchPin('password', utf8('somesaltsomesalt'), {
            memory: 19_456,
            passes: 2,
            lanes: 1,
        });
        expect(hex(out)).toBe('2b5dc4054886ec957ef59c73b661c54dd6fb274590b278f657c6d96aac8fa6d1');
    });
});

describe('boxes', () => {
    it('open only in their own place', async () => {
        const key = await newDataKey();
        const box = await lockJson(key, 'here', { answer: 42 });
        expect(await openJson(key, 'here', box)).toEqual({ answer: 42 });
        await expect(openJson(key, 'there', box)).rejects.toMatchObject({ code: 'damaged' });
        await expect(openJson(await newDataKey(), 'here', box)).rejects.toMatchObject({ code: 'damaged' });
        for (const at of [0, 12, box.length - 1]) {
            const changed = box.slice();
            changed[at] = (changed[at] as number) ^ 1;
            await expect(openBytes(key, 'here', changed)).rejects.toMatchObject({ code: 'damaged' });
        }
        await expect(openBytes(key, 'here', box.slice(0, 5))).rejects.toMatchObject({ code: 'damaged' });
    });

    it('never use the same nonce twice', async () => {
        const key = await newDataKey();
        const boxes = await Promise.all(Array.from({ length: 200 }, () => lockBytes(key, 'here', utf8('a'))));
        expect(new Set(boxes.map((b) => hex(b.subarray(0, 12)))).size).toBe(200);
    });
});
