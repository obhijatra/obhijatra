// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Bytes, text } from '../crypto/encoding';
import { sha256 } from '../crypto/hash';
import { parseStrictObject } from '../crypto/json';
import { verifyAny } from '../crypto/jws';
import { DeviceError } from '../errors';
import type { PersonRow } from '../vault/schema';
import { type Page, type Receipt, readPage, readReceipt } from './messages';

// Which answers of a server a device believes. TLS is not enough: some offices open it on the way.

type Known = Pick<PersonRow, 'site' | 'siteKeys' | 'device'> & Partial<Pick<PersonRow, 'laterKeys'>>;

/**
 * Reads a page if the site made exactly this one for this request of this device. Returns also the ID
 * of the key that signed it.
 */
export async function believePage(
    known: Known,
    j: string,
    header: string,
    body: Bytes,
): Promise<{ page: Page; signedBy: string }> {
    const read = await verifyAny(header, 'page', known.siteKeys);
    const proof = read?.payload;
    if (proof?.sha256 !== (await sha256(body)) || proof.j !== j || proof.device !== known.device) {
        throw new DeviceError('bad_page');
    }
    let page: Page | null = null;
    try {
        page = readPage(parseStrictObject(text(body)));
    } catch {
        // Signed, but not a page.
    }
    if (!read || page?.site !== known.site || page.device !== known.device) throw new DeviceError('bad_page');
    return { page, signedBy: read.kid };
}

/**
 * Reads a receipt if the site signed it for exactly this manifest, sent by this device. Null for
 * anything else. The key of a later enrolment at the same site counts here too: the old one may have
 * been stolen or lost, and the outbox of this device still has to be handed in.
 */
export async function believeReceipt(
    known: Known,
    sent: { id: string; hash: string },
    message: string,
): Promise<Receipt | null> {
    const read = await verifyAny(message, 'receipt', [...known.siteKeys, ...(known.laterKeys ?? [])]);
    const receipt = read && readReceipt(read.payload, known.site);
    if (receipt?.device !== known.device) return null;
    return receipt.package === sent.id && receipt.manifest === sent.hash ? receipt : null;
}
