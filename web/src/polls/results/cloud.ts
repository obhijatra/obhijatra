// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { LiveWord } from '@/lib/api/types.gen';

export interface CloudWord extends LiveWord {
    tier: 'top' | 'mid' | 'low';
    /** How large, where the rarest word has 1. */
    size: number;
    /** Where it stands: the largest in the middle. */
    order: number;
}

/** The most frequent words of a cloud with their sizes. */
export function inCloud(words: readonly LiveWord[], most: number): CloudWord[] {
    const shown = words.slice(0, most);
    const [top, least] = [shown[0]?.n ?? 1, shown.at(-1)?.n ?? 1];
    return shown.map((x, i) => {
        // By the area of the letters, so by the root; all the same size when all are as frequent.
        const weight =
            top === least ? 0.35 : (Math.sqrt(x.n) - Math.sqrt(least)) / (Math.sqrt(top) - Math.sqrt(least));
        return {
            ...x,
            tier: weight > 0.66 ? 'top' : weight > 0.2 ? 'mid' : 'low',
            size: 1 + weight * 2,
            order: i % 2 ? i : -i,
        };
    });
}
