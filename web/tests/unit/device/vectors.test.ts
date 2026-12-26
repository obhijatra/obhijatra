// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// contracts/vectors/web.json holds what this app really sends, made with test keys, so that the
// server's own tests can check it. After a change of the app's messages:
//
//     UPDATE_VECTORS=1 npx vitest run tests/unit/device/vectors.test.ts
import { readFileSync, writeFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { describe, expect, it } from 'vitest';
import { Decrypter } from 'age-encryption';
import { Field, noNetwork } from './field';
import { check, openPackage, sha256, signedHash } from './server';

const path = fileURLToPath(new URL('../../../../contracts/vectors/web.json', import.meta.url));

type Json = Record<string, unknown>;

interface Request {
    name: string;
    method: string;
    path: string;
    headers: Record<string, string>;
    /** Exactly as sent: text for JSON, base64url for anything else. */
    body?: string;
    body_base64url?: string;
}

interface Package {
    xml: string;
    files: { name: string; type: string; text: string; from?: string }[];
    manifest: string;
    payload: Json;
    /** The sealed content and files, base64url, in the order of the manifest. */
    content: string;
    sealed_files: string[];
}

interface Vectors {
    about: string;
    site: { id: string; jwk: Json; fingerprint: string; identity: string; recipient: string };
    device: { id: string; account: string; code: string; request_jwk: Json; record_jwk: Json };
    /** What the sealed body of the request "enrol" says. */
    enrolment: Json;
    requests: Request[];
    packages: Package[];
}

const about =
    'What the web app sends, made by web/src/device with test keys. A server must accept all of it. ' +
    'contracts/osp-v1.md and contracts/crypto-v1.md.';

const form = '7b0e4c1a-93d5-4f0c-8a56-2f1f6b1d9e01';
const version = '7b0e4c1a-93d5-4f0c-8a56-2f1f6b1d9e02';

/** A record as the form engine writes it. */
const xml = (name: string, replaces?: string) => (instance: string) =>
    '<data xmlns:orx="http://openrosa.org/xforms" id="household" version="2026122601">' +
    `<name>${name}</name><photo>photo.jpg</photo><second>ছবি.jpg</second><orx:meta>` +
    `<orx:instanceID>${instance}</orx:instanceID>` +
    `${replaces ? `<orx:deprecatedID>${replaces}</orx:deprecatedID>` : ''}</orx:meta></data>`;

/** Opens the sealed body of an enrolment. */
async function openEnrolment(body: string, identity: string): Promise<Json> {
    const age = new Decrypter();
    age.addIdentity(identity);
    const { sealed } = JSON.parse(body) as { sealed: string };
    const plain = await age.decrypt(new Uint8Array(Buffer.from(sealed, 'base64url')));
    return JSON.parse(Buffer.from(plain).toString()) as Json;
}

/**
 * A person joins, sends a record with a photo and corrects it, while someone writes down every
 * request. The photo of the correction does not go again; the new one does.
 */
async function make(): Promise<Vectors> {
    const f = await Field.empty();
    f.server.addForm(form, { version_id: version });
    const requests: Request[] = [];
    f.between((next) => (tab, url, init) => {
        const headers = Object.fromEntries(new Headers(init.headers));
        const body = init.body ? Buffer.from(init.body as Uint8Array) : undefined;
        const isJson = headers['content-type'] === 'application/json';
        const where = url.slice(f.server.url.length);
        const [, , , name = ''] = where.split(/[/?]/);
        requests.push({
            name: init.method === 'PATCH' ? 'piece' : name,
            method: init.method ?? '',
            path: where,
            headers,
            ...(body &&
                (isJson ? { body: body.toString() } : { body_base64url: body.toString('base64url') })),
        });
        return next(tab, url, init);
    });
    await f.join('0b8f4a52-6c55-4a1e-9a52-3f1f0f6f2a11');
    const listen = f.world.network;
    f.world.network = noNetwork;
    const files = { 'photo.jpg': 'a made-up photo', 'ছবি.jpg': '' };
    const first = await f.record({ form, version, xml: xml('রহিমা &amp; Karim'), files });
    f.world.network = listen;
    await f.sync();
    f.world.network = noNetwork;
    const second = await f.record({
        form,
        version,
        xml: xml('রহিমা &amp; Selim', first.instance),
        files: { 'ছবি.jpg': 'taken again' },
        corrects: first.id,
    });
    f.world.network = listen;
    await f.sync();

    const [device] = f.server.devices.values();
    const packages = [...f.server.packages.values()].map((p): Package => {
        const blob = (d: Json) => p.blobs.get(d.sha256 as string)?.bytes.toString('base64url') ?? '';
        const record = f.server.records.get(p.payload.instance as string);
        return {
            xml: record?.xml ?? '',
            files:
                record?.files.map((x) => ({
                    name: x.name,
                    type: x.type,
                    text: x.bytes.toString(),
                    ...(x.from !== undefined && { from: x.from }),
                })) ?? [],
            manifest: p.manifest,
            payload: p.payload,
            content: blob(p.payload.content as Json),
            sealed_files: (p.payload.files as Json[]).map(blob),
        };
    });
    expect(packages.map((p) => p.payload.instance)).toEqual([first.instance, second.instance]);
    const enrol = requests.find((r) => r.name === 'enrol')?.body ?? '';
    const enrolment = await openEnrolment(enrol, f.server.identity);
    // One of each kind is enough, and only those that are signed.
    const seen = new Set(['hello', 'site']);
    return {
        about,
        site: {
            id: f.server.id,
            jwk: f.server.key.jwk,
            fingerprint: f.server.key.kid,
            identity: f.server.identity,
            recipient: f.server.recipient,
        },
        device: {
            id: device?.id ?? '',
            account: device?.account ?? '',
            code: enrolment.code as string,
            request_jwk: device?.request ?? {},
            record_jwk: device?.record ?? {},
        },
        enrolment,
        requests: requests.filter((r) => !seen.has(r.name) && seen.add(r.name)),
        packages,
    };
}

/** The names in a value at every level, whatever their values are. */
function shape(v: unknown): unknown {
    if (Array.isArray(v)) return v.map(shape);
    if (typeof v !== 'object' || v === null) return typeof v;
    return Object.fromEntries(Object.entries(v).map(([k, x]) => [k, shape(x)]));
}

/** The ID of the key that signed a request, as it says itself. */
const keyOf = (r: Request) =>
    (
        JSON.parse(
            Buffer.from((r.headers['obhijatra-request'] ?? '').split('.')[0] ?? '', 'base64url').toString(),
        ) as Json
    ).kid;

describe('contracts/vectors/web.json', () => {
    if (process.env.UPDATE_VECTORS) {
        it('is written', async () => {
            writeFileSync(path, `${JSON.stringify(await make(), null, 2)}\n`);
        });
    }

    const read = () => JSON.parse(readFileSync(path, 'utf8')) as Vectors;

    it('has requests that are signed as the contract says', async () => {
        const v = read();
        expect(v.requests.map((r) => r.name).sort()).toEqual(
            ['blobs', 'checkin', 'enrol', 'packages', 'piece', 'pull'].sort(),
        );
        for (const r of v.requests) {
            const claims = check(r.headers['obhijatra-request'] ?? '', 'request', v.device.request_jwk);
            expect(claims).toMatchObject({
                s: v.site.id,
                m: r.method,
                u: r.path,
                n: expect.any(String),
                t: expect.any(Number),
            });
            expect(claims?.j).toMatch(/^[A-Za-z0-9_-]{22}$/);
            const body = r.body ?? (r.body_base64url && Buffer.from(r.body_base64url, 'base64url'));
            const hash = body && Buffer.from(sha256(body), 'hex').toString('base64url');
            expect(claims?.b).toBe(hash);
        }
        const body = v.requests.find((r) => r.name === 'enrol')?.body ?? '';
        expect(body).not.toContain(v.device.code);
        expect(await openEnrolment(body, v.site.identity)).toEqual(v.enrolment);
        expect(v.enrolment).toMatchObject({ code: v.device.code, request_jwk: v.device.request_jwk });
        expect(check(v.enrolment.enrolment as string, 'enrol', v.device.record_jwk)).toMatchObject({
            site: v.site.id,
            code: v.device.code,
            request_kid: v.requests[0] && keyOf(v.requests[0]),
            record_jwk: v.device.record_jwk,
        });
    });

    it('has packages that the server can open', async () => {
        const v = read();
        for (const [i, p] of v.packages.entries()) {
            expect(check(p.manifest, 'package', v.device.record_jwk)).toEqual(p.payload);
            expect(p.payload).toMatchObject({
                site: v.site.id,
                device: v.device.id,
                account: v.device.account,
                seq: i + 1,
                prev: i === 0 ? '' : signedHash(v.packages[i - 1]?.manifest ?? ''),
            });
            const sealed = [p.content, ...p.sealed_files].map((b) => Buffer.from(b, 'base64url'));
            const record = await openPackage(p.payload, v.site.identity, (sha) => {
                return sealed.find((b) => sha256(b) === sha) as Buffer;
            });
            expect(record.xml).toBe(p.xml);
            expect(record.files.map(({ from }) => from)).toEqual(p.files.map(({ from }) => from));
            const sent = record.files.filter((x) => x.from === undefined);
            expect(sent.map((x) => x.bytes.toString())).toEqual(
                p.files.filter((x) => x.from === undefined).map((x) => x.text),
            );
        }
        expect(v.packages[1]?.files.map((x) => x.from).sort()).toEqual([
            v.packages[0]?.payload.instance,
            undefined,
        ]);
        expect(v.packages[1]?.payload.replaces).toBe(v.packages[0]?.payload.instance);
    });

    it('still looks like what the app sends', async () => {
        const [old, now] = [read(), await make()];
        const plain = (v: Vectors) => ({
            enrolment: shape(v.enrolment),
            requests: v.requests.map((r) => [r.name, shape(r.headers), r.body && shape(JSON.parse(r.body))]),
            packages: v.packages.map((p) => ({
                ...p,
                // Instances are new every time.
                xml: p.xml.replace(/uuid:[0-9a-f-]{36}/g, 'uuid:…'),
                files: p.files.map((x) => ({ ...x, from: x.from === undefined ? '' : 'earlier' })),
                manifest: '',
                content: '',
                sealed_files: [],
                payload: shape(p.payload),
            })),
        });
        expect(plain(now)).toEqual(plain(old));
    });
});
