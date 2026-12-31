// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Item, Outline } from './outline';
import { type Position, rootsOf } from './tree';

// The outline as lines on the screen, and where something goes that is moved over them: by one place with the keys, or
// to wherever it is let go.

/** One line of the outline. */
export interface Line {
    item: Item;
    /** Its place in its group, counted from 1, and how many there are. */
    at: number;
    of: number;
    /** Whether what is in a group is shown below it. Undefined for what holds nothing. */
    open: boolean | undefined;
}

/** Whether questions can be put into it. */
export const holds = (item: Item): boolean => item.kind === 'group' || item.kind === 'repeat';

/** Those that stand beside an item in the same group, with it. */
export const besides = (outline: Outline, item: Item): readonly Item[] =>
    item.parent?.children ?? outline.items;

const parentOf = (item: Item): number | null => item.parent?.id ?? null;

/** The position right behind an item, or at the top of a group, as it is without those that are moving. */
function behind(outline: Outline, item: Item, moving: ReadonlySet<number> = NONE): Position {
    const all = besides(outline, item);
    const next = all.slice(all.indexOf(item) + 1).find((other) => !moving.has(other.id));
    return { parent: parentOf(item), before: next?.id ?? null };
}
function top(group: Item, moving: ReadonlySet<number>): Position {
    return { parent: group.id, before: group.children.find((item) => !moving.has(item.id))?.id ?? null };
}
const NONE: ReadonlySet<number> = new Set();

/**
 * The lines from the top down, without what is in a folded group. With `only`, no more than these and the groups they
 * are in, whether folded or not.
 */
export function linesOf(outline: Outline, folded: ReadonlySet<number>, only?: ReadonlySet<number>): Line[] {
    const lines: Line[] = [];
    const some = (item: Item): boolean => !only || only.has(item.id) || item.children.some(some);
    const add = (items: readonly Item[]) =>
        items.forEach((item, i) => {
            if (!some(item)) return;
            const open = holds(item)
                ? only
                    ? item.children.some(some) || !folded.has(item.id)
                    : !folded.has(item.id)
                : undefined;
            lines.push({ item, at: i + 1, of: items.length, open });
            if (open) add(item.children);
        });
    add(outline.items);
    return lines;
}

/** Where something new goes that belongs to an item: at the end of an open group, else right behind it. */
export function placeFor(outline: Outline, item: Item | undefined, inside: boolean): Position {
    if (!item) return { parent: null, before: null };
    return inside && holds(item) ? { parent: item.id, before: null } : behind(outline, item);
}

export type Way = 'up' | 'down' | 'in' | 'out';

/**
 * One place further. Up and down lead through every place there is: into an open group and out of it again, and past a
 * folded one. In and out change the group at once. Null when there is no further place.
 */
export function step(
    outline: Outline,
    ids: readonly number[],
    way: Way,
    folded: ReadonlySet<number>,
): Position | null {
    const roots = rootsOf(outline, ids);
    const [first, last] = [roots[0], roots.at(-1)];
    if (!first || !last) return null;
    const moving = new Set(roots.map((item) => item.id));
    const enters = (item: Item): boolean => holds(item) && !folded.has(item.id);
    const before = besides(outline, first)[besides(outline, first).indexOf(first) - 1];
    const beside = besides(outline, last);
    const after = beside.slice(beside.indexOf(last) + 1).find((item) => !moving.has(item.id));
    if (way === 'up') {
        if (before && enters(before)) return { parent: before.id, before: null };
        if (before) return { parent: parentOf(first), before: before.id };
        return first.parent && { parent: parentOf(first.parent), before: first.parent.id };
    }
    if (way === 'down') {
        if (after && enters(after)) return top(after, moving);
        if (after) return behind(outline, after, moving);
        return last.parent && behind(outline, last.parent, moving);
    }
    if (way === 'out') return first.parent && behind(outline, first.parent, moving);
    if (before && holds(before)) return { parent: before.id, before: null };
    return after && holds(after) ? top(after, moving) : null;
}

/** Where something lands that is let go between two lines, and how deep the line is drawn that shows it. */
export interface Landing {
    to: Position;
    depth: number;
}

/**
 * Before the line with the number `gap`, as deep as wished where there is a choice: behind the last question of a group
 * it can still be in the group or already behind it. `lines` are those that stay where they are, without `moving`.
 */
export function landing(
    outline: Outline,
    lines: readonly Line[],
    moving: ReadonlySet<number>,
    gap: number,
    wish: number,
): Landing {
    const above = lines[gap - 1];
    if (!above) return { to: { parent: null, before: lines[0]?.item.id ?? null }, depth: 0 };
    const least = lines[gap]?.item.depth ?? 0;
    const most = above.item.depth + (above.open ? 1 : 0);
    const depth = Math.max(least, Math.min(most, wish));
    if (depth > above.item.depth) return { to: top(above.item, moving), depth };
    let item = above.item;
    while (item.depth > depth) item = item.parent!;
    return { to: behind(outline, item, moving), depth };
}
