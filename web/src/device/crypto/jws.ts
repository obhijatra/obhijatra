// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Bytes, base64url, fromBase64url, text, utf8 } from './encoding';
import { sha256, sha256Base64url } from './hash';
import { parseStrictObject } from './json';

/** A public P-256 key. */
export interface Jwk {
    kty: 'EC';
    crv: 'P-256';
    x: string;
    y: string;
}

/** A public key with its ID, once there is a reason to trust it. */
export interface TrustedKey {
    jwk: Jwk;
    kid: string;
}

/** Message kinds; the JWS typ is "obhijatra-<kind>+jws". */
export type Kind = 'site' | 'enrol' | 'enrolled' | 'request' | 'page' | 'package' | 'receipt';

/** A signing key of this device. The private part cannot be exported. */
export interface SigningKey {
    private: CryptoKey;
    jwk: Jwk;
    kid: string;
}

/** The largest signed message accepted, in characters. */
export const maxSigned = 1 << 20;

const algorithm = { name: 'ECDSA', namedCurve: 'P-256' } as const;
const signature = { name: 'ECDSA', hash: 'SHA-256' } as const;

export async function newSigningKey(): Promise<SigningKey> {
    const pair = await crypto.subtle.generateKey(algorithm, false, ['sign', 'verify']);
    const jwk = publicJwk(await crypto.subtle.exportKey('jwk', pair.publicKey));
    if (!jwk) throw new Error('the browser made an unusable key');
    return { private: pair.privateKey, jwk, kid: await thumbprint(jwk) };
}

/** Checks a key from outside and keeps only its public parts. Null if it is not a P-256 key. */
export function publicJwk(v: unknown): Jwk | null {
    const k = (v ?? {}) as Partial<Record<keyof Jwk, unknown>>;
    if (k.kty !== 'EC' || k.crv !== 'P-256' || typeof k.x !== 'string' || typeof k.y !== 'string')
        return null;
    if (fromBase64url(k.x)?.length !== 32 || fromBase64url(k.y)?.length !== 32) return null;
    return { kty: 'EC', crv: 'P-256', x: k.x, y: k.y };
}

/** The key's ID (RFC 7638). */
export const thumbprint = (k: Jwk): Promise<string> =>
    sha256Base64url(`{"crv":"${k.crv}","kty":"${k.kty}","x":"${k.x}","y":"${k.y}"}`);

/** Signs a payload as a compact message of the given kind. */
export async function sign(kind: Kind, payload: object, key: SigningKey): Promise<string> {
    const header = `{"alg":"ES256","kid":"${key.kid}","typ":"obhijatra-${kind}+jws"}`;
    const signed = `${base64url(utf8(header))}.${base64url(utf8(JSON.stringify(payload)))}`;
    const sig = await crypto.subtle.sign(signature, key.private, utf8(signed));
    return `${signed}.${base64url(new Uint8Array(sig))}`;
}

/**
 * The hash by which other messages name this one. It leaves out the signature, because for every
 * ECDSA signature there is a second one that is valid too.
 */
export const signedHash = (message: string): Promise<string> =>
    sha256(message.slice(0, message.lastIndexOf('.')));

/**
 * Checks a message of the given kind against a key that is already trusted and returns its payload.
 * Null covers every way a message can be wrong; callers treat all of them the same.
 */
export async function verify(message: string, kind: Kind, key: Jwk): Promise<Record<string, unknown> | null> {
    const parts = split(message);
    if (!parts) return null;
    try {
        const header = parseStrictObject(text(parts.header));
        if (
            Object.keys(header).length !== 3 ||
            header.alg !== 'ES256' ||
            header.typ !== `obhijatra-${kind}+jws` ||
            header.kid !== (await thumbprint(key))
        )
            return null;
        // importKey refuses points that are not on the curve.
        const trusted = await crypto.subtle.importKey('jwk', { ...key }, algorithm, false, ['verify']);
        const good = await crypto.subtle.verify(signature, trusted, parts.signature, utf8(parts.signed));
        return good ? parseStrictObject(text(parts.payload)) : null;
    } catch {
        return null;
    }
}

/** Checks a message against several trusted keys and says which one signed it. */
export async function verifyAny(
    message: string,
    kind: Kind,
    keys: TrustedKey[],
): Promise<{ payload: Record<string, unknown>; kid: string } | null> {
    for (const { jwk, kid } of keys) {
        const payload = await verify(message, kind, jwk);
        if (payload) return { payload, kid };
    }
    return null;
}

/**
 * Reads a message whose key is inside it, as a site descriptor's is. This proves only that the
 * sender holds that key; the caller must compare the key with one it has reason to trust.
 */
export async function verifySelfSigned(
    message: string,
    kind: Kind,
): Promise<{ payload: Record<string, unknown>; key: TrustedKey } | null> {
    const parts = split(message);
    if (!parts) return null;
    try {
        const jwk = publicJwk(parseStrictObject(text(parts.payload)).jwk);
        const payload = jwk && (await verify(message, kind, jwk));
        return payload ? { payload, key: { jwk, kid: await thumbprint(jwk) } } : null;
    } catch {
        return null;
    }
}

function split(message: string) {
    if (message.length > maxSigned) return null;
    const parts = message.split('.');
    if (parts.length !== 3) return null;
    const [header, payload, sig] = parts.map(fromBase64url) as [Bytes | null, Bytes | null, Bytes | null];
    if (!header || !payload || sig?.length !== 64) return null;
    return { header, payload, signature: sig, signed: `${parts[0]}.${parts[1]}` };
}
