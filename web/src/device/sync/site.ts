// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type TrustedKey, thumbprint, verifyAny } from '../crypto/jws';
import type { PersonRow } from '../vault/schema';
import type { Vault } from '../vault/vault';
import { safeOrigin } from './link';
import { type Hello, readDescriptor } from './messages';

// How a device follows its server when the server changes its keys, and what it knows of its address
// (contracts/osp-v1.md, "The site item, and changing keys or address"). It cannot follow a move: the
// browser ties keys and records to the address the app was opened from. So it only tells the person.

/** Takes in what the server says about itself. A description that a trusted key did not sign is ignored. */
export async function learnSite(vault: Vault, message: string): Promise<void> {
    const person = await vault.personRow();
    const read = await verifyAny(message, 'site', person.siteKeys);
    const site = read && readDescriptor(read.payload);
    if (!site || site.id !== person.site || site.iat < person.siteIat) return;
    const signer: TrustedKey = { jwk: site.jwk, kid: await thumbprint(site.jwk) };
    if (signer.kid !== read.kid) return;
    let { siteKeys } = person;
    if (site.next_jwk) siteKeys = [signer, { jwk: site.next_jwk, kid: await thumbprint(site.next_jwk) }];
    // The change was called off. When it is the new key that signed, forgetOldKey ends the change.
    else if (signer.kid === siteKeys[0]?.kid) siteKeys = [signer];
    const announced = safeOrigin(site.url) ?? '';
    const { seal, iat } = site;
    await vault.changePerson((row) => ({ ...row, siteKeys, seal, announced, siteIat: iat }));
    await vault.shareSiteKeys();
}

/** Once the new key has signed a page, the old one is worth nothing any more. */
export async function forgetOldKey(vault: Vault, signedBy: string): Promise<void> {
    await vault.changePerson((row) => {
        const newest = row.siteKeys.at(-1);
        return row.siteKeys.length > 1 && newest?.kid === signedBy ? { ...row, siteKeys: [newest] } : row;
    });
}

/** True if the server that answered is the one this person joined. */
export async function isHome(vault: Vault, hello: Hello): Promise<boolean> {
    const { site, siteKeys, laterKeys } = await vault.personRow();
    const trusted = [...siteKeys, ...laterKeys].map((k) => k.kid);
    return hello.site === site && hello.fingerprints.some((f) => trusted.includes(f));
}

/** The address at which the office wants the app to be opened from now on; "" while this one is right. */
export const movedTo = ({ announced, url, firstUrl }: PersonRow): string =>
    announced === url || announced === firstUrl ? '' : announced;
