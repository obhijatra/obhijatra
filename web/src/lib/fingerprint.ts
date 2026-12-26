// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

const LETTERS = 'abcdefghijklmnopqrstuvwxyz234567';

/**
 * The short text by which people compare the public key of a form (contracts/osp-v1.md, section 4),
 * for example "k7qd 2m4x p3ab 6wzt n5hc". Everything that shows a key shows this same text.
 */
export async function fingerprintOf(recipient: string): Promise<string> {
    const sum = new Uint8Array(await crypto.subtle.digest('SHA-256', new TextEncoder().encode(recipient)));
    let text = '';
    // Base32: five bits for each letter. Twenty letters need the first 100 bits.
    for (let bit = 0; bit < 100; bit += 5) {
        const two = (sum[bit >> 3]! << 8) | sum[(bit >> 3) + 1]!;
        text += LETTERS[(two >> (11 - (bit & 7))) & 31];
    }
    return text.match(/.{4}/g)!.join(' ');
}
