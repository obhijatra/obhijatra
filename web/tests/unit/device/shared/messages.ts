// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// contracts/vectors/osp.json is one conversation of a device with a server, written by the server's
// tests. These tests show that this device understands it, and what it does not believe.
import { Decrypter } from 'age-encryption';
import { describe, expect, it } from 'vitest';
import vectors from '../../../../../contracts/vectors/osp.json';
import { readContent } from '@/device/crypto/content';
import { type Bytes, base64url, fromBase64url, text, utf8 } from '@/device/crypto/encoding';
import { sha256 } from '@/device/crypto/hash';
import { parseStrictObject } from '@/device/crypto/json';
import { type Jwk, publicJwk, signedHash, thumbprint, verify, verifySelfSigned } from '@/device/crypto/jws';
import { readLink } from '@/device/sync/link';
import { type PageItem, readDescriptor, readEnrolled, readPolicy } from '@/device/sync/messages';
import { believePage, believeReceipt } from '@/device/sync/proof';

const { keys, site, device, account, enrolment } = vectors;

const jwk = (name: 'site' | 'request' | 'record' | 'other') => publicJwk(keys[name]) as Jwk;

const known = { site, device, siteKeys: [{ jwk: jwk('site'), kid: keys.site.kid }] };

async function open(sealed: string): Promise<string> {
    const age = new Decrypter();
    age.addIdentity(keys.seal_identity);
    return text(new Uint8Array(await age.decrypt(fromBase64url(sealed) as Bytes)));
}

const named = <T extends { name: string }>(all: T[]) => all.map((v) => [v.name, v] as const);

describe('a conversation as the server writes it down', () => {
    it('has keys with the thumbprints it says', async () => {
        for (const name of ['site', 'request', 'record', 'other'] as const) {
            expect(await thumbprint(jwk(name))).toBe(keys[name].kid);
        }
    });

    it('begins with a server that says who it is', async () => {
        const read = await verifySelfSigned(vectors.descriptor, 'site');
        expect(read?.key.kid).toBe(keys.site.kid);
        expect(readLink(enrolment.link)).toMatchObject({ fingerprint: keys.site.kid, code: enrolment.code });
        expect(read && readDescriptor(read.payload)).toMatchObject({
            id: site,
            jwk: jwk('site'),
            seal: [keys.seal_recipient],
        });
    });

    it.each(named(vectors.hashes))('has the hash of %s', async (_name, v) => {
        expect(await signedHash(v.message)).toBe(v.sha256);
    });

    it.each(named([...vectors.requests, enrolment.request]))('has a request %s', async (_name, r) => {
        const body = 'body' in r ? (r.body as string) : undefined;
        const claims = await verify(r.message, 'request', jwk('request'));
        expect(claims).toEqual({
            s: site,
            m: r.method,
            u: r.url,
            n: r.nonce,
            j: r.j,
            t: r.time,
            ...(body !== undefined && { b: base64url(bytesOf(await sha256(utf8(body)))) }),
        });
    });

    it('has a sealed enrolment, and an answer that names our own keys', async () => {
        const { sealed } = JSON.parse(enrolment.request.body) as { sealed: string };
        const plain = await open(sealed);
        expect(plain).toBe(enrolment.plain);
        const body = parseStrictObject(plain);
        expect(await verify(body.enrolment as string, 'enrol', jwk('record'))).toEqual({
            v: 1,
            site,
            code: enrolment.code,
            request_kid: keys.request.kid,
            record_jwk: jwk('record'),
        });
        expect(await readAnswer(enrolment.answer)).toMatchObject({ device, account: { id: account } });
    });

    const readAnswer = async (message: string) => {
        const payload = await verify(message, 'enrolled', jwk('site'));
        const own = { request_kid: keys.request.kid, record_kid: keys.record.kid };
        return payload && readEnrolled(payload, { site, j: enrolment.request.j, ...own });
    };

    it.each(named(enrolment.bad_answers))('does not connect with an answer: %s', async (_name, v) => {
        expect(await readAnswer(v.message)).toBeNull();
    });

    it('has a page of the pull', async () => {
        const { j, header, body } = vectors.page;
        const { page, signedBy } = await believePage(known, j, header, utf8(body));
        expect(signedBy).toBe(keys.site.kid);
        expect(page).toMatchObject({ site, device });
        const item = page.items.find((i) => i.kind === 'site');
        if (item) expect(readPolicy(item.data.policy)).toMatchObject(item.data.policy as object);
    });

    it('names a row of a list in one way in the protocol and in another in forms', () => {
        const { items } = JSON.parse(vectors.page.body) as { items: PageItem[] };
        const rows = items.filter((i) => i.kind === 'entity');
        expect(rows.length).toBeGreaterThan(0);
        for (const { id, data } of rows)
            expect([typeof data.uuid, data.uuid === id]).toEqual(['string', false]);
    });

    it.each(named(vectors.bad_pages))('does not apply a page: %s', async (_name, v) => {
        await expect(believePage(known, v.j, v.header, utf8(v.body))).rejects.toMatchObject({
            code: 'bad_page',
        });
    });

    it.each(named(vectors.packages))('has a package: %s', async (_name, p) => {
        expect(await verify(p.manifest, 'package', jwk('record'))).toEqual(p.payload);
        expect(await signedHash(p.manifest)).toBe(p.sha256);
        const sealed = p.sealed as unknown as Record<string, string>;
        const content = await open(sealed[p.payload.content.sha256] as string);
        expect(content).toBe(p.content);
        const read = readContent(content, p.payload.files);
        const plain = p.plain as unknown as Record<string, string>;
        for (const file of read?.files ?? []) {
            if (file.blob === undefined) expect(file.from).toBe(p.payload.replaces);
            else {
                expect(await open(sealed[file.blob] as string)).toBe(plain[file.blob]);
                expect(await sha256(utf8(plain[file.blob] as string))).toBe(file.sha256);
            }
        }
        expect(read?.instance).toContain(p.payload.instance);
    });

    it('has packages that follow each other', () => {
        vectors.packages.forEach((p, i) => {
            expect([p.payload.seq, p.payload.prev]).toEqual([i + 1, vectors.packages[i - 1]?.sha256 ?? '']);
        });
    });

    const second = vectors.packages[1];
    const sent = { id: second?.payload.package ?? '', hash: second?.sha256 ?? '' };

    it.each(named(vectors.receipts))('acts on a receipt: %s', async (_name, v) => {
        const receipt = await believeReceipt(known, sent, v.message);
        expect(receipt).toMatchObject({ package: sent.id, manifest: sent.hash });
        expect(['accepted', 'duplicate', 'quarantined', 'rejected']).toContain(receipt?.status);
    });

    it.each(named(vectors.bad_receipts))('ignores a receipt: %s', async (_name, v) => {
        expect(await believeReceipt(known, sent, v.message)).toBeNull();
    });
});

const bytesOf = (sha: string): Bytes =>
    new Uint8Array((sha.match(/../g) ?? []).map((pair) => Number.parseInt(pair, 16)));
