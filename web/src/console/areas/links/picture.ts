// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { codeFor } from '@/ui/use/qr';
import { saveAs } from '../../save';

/** Saves the code as a picture that is large enough for a poster, black on white with the margin that scanners need. */
export function saveCode(text: string, name: string): void {
    const BORDER = 4;
    const code = codeFor(text);
    if (!code) return;
    const { data, size } = code;
    const side = size + 2 * BORDER;
    // Whole dots for each square, so that its edges stay sharp.
    const dot = Math.ceil(1200 / side);
    const canvas = Object.assign(document.createElement('canvas'), { width: side * dot, height: side * dot });
    const pen = canvas.getContext('2d')!;
    pen.fillStyle = '#fff';
    pen.fillRect(0, 0, canvas.width, canvas.height);
    pen.fillStyle = '#000';
    for (const [y, row] of data.entries())
        for (const [x, dark] of row.entries())
            if (dark) pen.fillRect((x + BORDER) * dot, (y + BORDER) * dot, dot, dot);
    canvas.toBlob((png) => png && saveAs(png, `${name}.png`), 'image/png');
}
