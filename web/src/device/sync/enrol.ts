// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { openSealer } from '../crypto/background';
import { type Bytes, base64url, concat, utf8 } from '../crypto/encoding';
import { type TrustedKey, newSigningKey, sign, verify, verifySelfSigned } from '../crypto/jws';
import { uuid } from '../crypto/random';
import type { AboutDevice } from '../about';
import type { Env } from '../env';
import { DeviceError, isCode } from '../errors';
import type { Database } from '../vault/database';
import type { EnrolmentRow, Granted, RegistrySchema } from '../vault/schema';
import { Client, askOpenly, jsonBody } from './client';
import { type EnrolmentLink, safeOrigin } from './link';
import { type SiteDescriptor, readDescriptor, readEnrolled } from './messages';

/** A code is worthless after this time, whatever the administrator chose. */
const forgetAfterMs = 7 * 24 * 3_600_000;

type About = AboutDevice & { app: string };

export interface DescribedSite {
    descriptor: SiteDescriptor;
    key: TrustedKey;
}

/**
 * Asks a server who it is (contracts/osp-v1.md, section 3, step 1). A fingerprint, from a link or
 * compared by the person, proves the answer; without one it is only a claim.
 */
export async function describeSite(env: Env, url: string, fingerprint: string): Promise<DescribedSite> {
    let message: unknown;
    try {
        message = (await (await askOpenly(env, `${url}/osp/v1/site`)).json(1 << 20)).site;
    } catch (e) {
        // A page of another website, or a server that does not know this protocol.
        const { status = 0 } = e instanceof DeviceError ? e.facts : {};
        throw status === 200 || status === 404 ? new DeviceError('not_supported', { status }, e) : e;
    }
    const read = typeof message === 'string' ? await verifySelfSigned(message, 'site') : null;
    const descriptor = read && readDescriptor(read.payload);
    if (!read || !descriptor) throw new DeviceError('not_supported');
    if (fingerprint && read.key.kid !== fingerprint) throw new DeviceError('wrong_site');
    return { descriptor, key: read.key };
}

/**
 * Trades a code for an account (section 3, steps 2 and 3). The keys and then the server's answer are
 * stored before anything else happens, so a closed tab does not waste the code.
 */
export async function enrol(
    env: Env,
    registry: Database<RegistrySchema>,
    link: EnrolmentLink,
    about: About,
): Promise<{ id: string; granted: Granted }> {
    // The code must not leave this device before somebody has said which server it is for.
    if (!link.fingerprint) throw new DeviceError('not_compared');
    let row = await begin(env, registry, link);
    if (row.granted) return { id: row.id, granted: row.granted };

    let granted: Granted | undefined;
    for (let tries = 0; !granted; tries++) {
        try {
            granted = await ask(env, row, await describeSite(env, link.url, link.fingerprint), about);
        } catch (e) {
            // These keys can never be used with this code any more.
            if (isCode(e, 'code_invalid')) await forget(registry, row.id);
            if (tries > 0 || !isCode(e, 'key_in_use', 'cannot_open')) throw e;
            // The code is still good. The server's sealing keys are asked for again in any case.
            if (e.code === 'key_in_use') row = { ...row, ...(await newKeys()) };
            await store(registry, row);
        }
    }
    await store(registry, { ...row, granted });
    return { id: row.id, granted };
}

const store = (registry: Database<RegistrySchema>, row: EnrolmentRow): Promise<void> =>
    registry.write(['enrolments'], async (tx) => void (await tx.objectStore('enrolments').put(row)));

export const forget = (registry: Database<RegistrySchema>, id: string): Promise<void> =>
    registry.write(['enrolments'], (tx) => tx.objectStore('enrolments').delete(id));

const newKeys = async () => ({ requestKey: await newSigningKey(), recordKey: await newSigningKey() });

/** Takes up an enrolment with the same code that is not finished, or starts one with new keys. */
async function begin(
    env: Env,
    registry: Database<RegistrySchema>,
    link: EnrolmentLink,
): Promise<EnrolmentRow> {
    const fresh: EnrolmentRow = { id: uuid(), ...link, ...(await newKeys()), createdAt: env.now() };
    return registry.write(['enrolments'], async (tx) => {
        const store = tx.objectStore('enrolments');
        for (const old of await store.getAll()) {
            const same = old.code === link.code && old.fingerprint === link.fingerprint;
            if (same) {
                await store.put({ ...old, url: link.url });
                return { ...old, url: link.url };
            }
            if (env.now() - old.createdAt > forgetAfterMs) await store.delete(old.id);
        }
        await store.add(fresh);
        return fresh;
    });
}

async function ask(env: Env, row: EnrolmentRow, site: DescribedSite, about: About): Promise<Granted> {
    const { id, name, url, iat, seal } = site.descriptor;
    const { requestKey, recordKey, code } = row;
    const claims = { v: 1, site: id, code, request_kid: requestKey.kid, record_jwk: recordKey.jwk };
    const body = {
        code,
        request_jwk: requestKey.jwk,
        enrolment: await sign('enrol', claims, recordKey),
        device: { platform: 'web', os: about.os, app: about.app, model: about.model },
    };
    const answer = await new Client(env, row.url, id, requestKey).send({
        method: 'POST',
        path: '/osp/v1/enrol',
        body: jsonBody({ sealed: base64url(await sealed(seal, utf8(JSON.stringify(body)))) }),
    });
    const { enrolled } = await answer.json(1 << 20);
    // Without this check a network that opens TLS could put its own keys in place of ours.
    const payload = typeof enrolled === 'string' ? await verify(enrolled, 'enrolled', site.key.jwk) : null;
    const own = { site: id, j: answer.j, request_kid: requestKey.kid, record_kid: recordKey.kid };
    const read = payload && readEnrolled(payload, own);
    if (!read) throw new DeviceError('wrong_site');
    return {
        device: read.device,
        account: read.account.id,
        person: read.account.name,
        site: id,
        siteName: name,
        siteUrl: safeOrigin(url) ?? '',
        siteKey: site.key,
        siteIat: iat,
        seal,
    };
}

/** Seals something small. */
async function sealed(recipients: string[], plain: Bytes): Promise<Bytes> {
    const sealer = await openSealer(recipients);
    const pieces: Bytes[] = [];
    let left: Bytes | null = plain;
    try {
        await sealer.seal(
            async () => {
                const next = left;
                left = null;
                return next;
            },
            async (piece) => void pieces.push(piece),
        );
    } finally {
        sealer.close();
    }
    return concat(...pieces);
}
