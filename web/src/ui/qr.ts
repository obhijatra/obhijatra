// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { encode, type QrCodeGenerateResult } from 'uqr';

/** The light edge that cameras need around a code, in squares. */
const BORDER = 4;

/** How many squares each side has, with the light edge, and the dark ones as a path. */
export interface QrShape {
    side: number;
    path: string;
}

/**
 * A QR code as a drawing, or null when the text is too long for one. It holds about 2,300 Latin letters, and in an
 * address, where each takes nine signs, 250 Bangla ones.
 */
export function qrShape(text: string): QrShape | null {
    let code: QrCodeGenerateResult;
    try {
        code = encode(text, { ecc: 'M', border: 0 });
    } catch {
        return null;
    }
    // One line per run of dark squares, which leaves no hairlines between them.
    let path = '';
    code.data.forEach((row, y) => {
        for (let x = 0; x < row.length; x++) {
            if (!row[x]) continue;
            const from = x;
            while (row[x + 1]) x++;
            path += `M${from + BORDER} ${y + BORDER}h${x - from + 1}v1h-${x - from + 1}z`;
        }
    });
    return { side: code.size + 2 * BORDER, path };
}
