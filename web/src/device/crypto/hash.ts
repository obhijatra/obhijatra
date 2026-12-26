// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Bytes, base64url, hex, utf8 } from './encoding';

async function digest(data: Bytes | string): Promise<Bytes> {
    const bytes = typeof data === 'string' ? utf8(data) : data;
    return new Uint8Array(await crypto.subtle.digest('SHA-256', bytes));
}

/** SHA-256 in lower-case hex, the form used in every contract. */
export const sha256 = async (data: Bytes | string): Promise<string> => hex(await digest(data));

export const sha256Base64url = async (data: Bytes | string): Promise<string> => base64url(await digest(data));

/** SHA-256 of pieces of any total size, in constant memory. */
export async function sha256OfPieces(pieces: AsyncIterable<Uint8Array>): Promise<string> {
    const { createSHA256 } = await import('./hashing');
    const hasher = await createSHA256();
    for await (const piece of pieces) hasher.update(piece);
    return hasher.digest('hex');
}
