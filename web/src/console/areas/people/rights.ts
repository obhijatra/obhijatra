// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Cap, Info } from '@/lib/api/types.gen';

// Rights that hang together: most are useless without others.

/** A right and all that it is useless without. */
export function withNeeds(catalogue: readonly Info[], cap: Cap, found = new Set<Cap>()): Set<Cap> {
    found.add(cap);
    for (const n of catalogue.find((c) => c.id === cap)?.needs ?? [])
        if (!found.has(n)) withNeeds(catalogue, n, found);
    return found;
}

/** What is chosen after one was switched on, with all that it needs, or off, with all that needs it. */
export function turned(catalogue: readonly Info[], chosen: readonly Cap[], cap: Cap, on: boolean): Cap[] {
    const now = new Set(chosen);
    if (on) for (const c of withNeeds(catalogue, cap)) now.add(c);
    else for (const c of chosen) if (withNeeds(catalogue, c).has(cap)) now.delete(c);
    return catalogue.map((c) => c.id).filter((c) => now.has(c));
}
