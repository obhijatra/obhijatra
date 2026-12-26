// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Spot, worldSize } from '@/fill/map/project';

// Many places on one map: those that would lie on one another are drawn as one mark with their
// number. Tens of thousands are sorted in one go through a grid, without comparing each with each.

/** How close two places may lie, in pixels, before they become one mark. */
export const REACH = 48;
/** How close the middles of two marks may lie, so that no number hides another. */
const APART = 36;

export interface Cluster<T extends { spot: Spot }> {
    /** The middle of the places in it. */
    spot: Spot;
    dots: readonly T[];
}

export function clustersOf<T extends { spot: Spot }>(dots: readonly T[], zoom: number): Cluster<T>[] {
    const size = worldSize(zoom);
    let found = gather(
        dots.map((dot) => ({ spot: dot.spot, dots: [dot] })),
        REACH / size,
    );
    // The middle of a mark can lie nearer to the next one than the places from which it began.
    for (let before = Infinity; found.length < before;) {
        before = found.length;
        found = gather(found, APART / size);
    }
    return found;
}

/** Puts everything into one that lies within reach of the first of them, one after the other. */
function gather<T extends { spot: Spot }>(of: readonly Cluster<T>[], reach: number): Cluster<T>[] {
    const cells = new Map<string, number[]>();
    const cellOf = ({ x, y }: Spot) => [Math.floor(x / reach), Math.floor(y / reach)] as const;
    of.forEach(({ spot }, i) => {
        const key = cellOf(spot).join(' ');
        const there = cells.get(key);
        if (there) there.push(i);
        else cells.set(key, [i]);
    });
    const taken = new Uint8Array(of.length);
    const found: Cluster<T>[] = [];
    of.forEach((first, i) => {
        if (taken[i]) return;
        const near: Cluster<T>[] = [];
        const [cx, cy] = cellOf(first.spot);
        for (let x = cx - 1; x <= cx + 1; x++)
            for (let y = cy - 1; y <= cy + 1; y++)
                for (const j of cells.get(`${x} ${y}`) ?? []) {
                    const { spot } = of[j]!;
                    if (taken[j] || Math.hypot(spot.x - first.spot.x, spot.y - first.spot.y) > reach)
                        continue;
                    taken[j] = 1;
                    near.push(of[j]!);
                }
        const dots = near.length === 1 ? first.dots : near.flatMap((c) => c.dots);
        const middle = (of: (s: Spot) => number) =>
            near.reduce((sum, c) => sum + of(c.spot) * c.dots.length, 0) / dots.length;
        found.push({ spot: { x: middle((s) => s.x), y: middle((s) => s.y) }, dots });
    });
    return found;
}

/** One shape for each group, so that nobody has to tell them apart by their colour. The last is for all others. */
export const SIGNS = [
    'M-7 0a7 7 0 1 0 14 0a7 7 0 1 0-14 0',
    'M0-8.5L8.5 6.5H-8.5Z',
    'M-6.5-6.5H6.5V6.5H-6.5Z',
    'M0-9L9 0L0 9L-9 0Z',
    'M-3-8.5H3V-3H8.5V3H3V8.5H-3V3H-8.5V-3H-3Z',
    'M-8-3L0-8.5L8-3L5 7H-5Z',
    'M-5 0a5 5 0 1 0 10 0a5 5 0 1 0-10 0',
];
