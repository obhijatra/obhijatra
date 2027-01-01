// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { encode, type QrCodeGenerateResult } from 'uqr';

/**
 * The squares of a QR code, or null when the text is too long for one. It holds about 2,300 Latin letters, and in an
 * address, where each takes nine signs, 250 Bangla ones.
 */
export function codeFor(text: string): QrCodeGenerateResult | null {
    try {
        return encode(text, { ecc: 'M', border: 0 });
    } catch {
        return null;
    }
}
