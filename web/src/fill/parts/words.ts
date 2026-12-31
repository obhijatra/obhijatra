// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { appearance } from '@/ui/theme/theme';

let pen: CanvasRenderingContext2D | null | undefined;

/**
 * The width in px of the longest word when written as this element writes, in this weight. Things side by side
 * that have less room than that are better shown as a list. Follows the text size when read in a `computed`.
 */
export function longestWord(texts: readonly string[], like: Element | null, weight = 400): number {
    // Read first, so that a change of the text size measures again.
    const { text } = appearance;
    if (!like || !text) return 0;
    pen ??= document.createElement('canvas').getContext('2d');
    if (!pen) return 0;
    const { fontSize, fontFamily } = getComputedStyle(like);
    pen.font = `${weight} ${fontSize} ${fontFamily}`;
    let longest = 0;
    for (const word of texts.flatMap((t) => t.split(/\s+/))) {
        longest = Math.max(longest, pen.measureText(word).width);
    }
    return Math.ceil(longest);
}
