// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Field } from '@/lib/api/types.gen';
import { type Data, entriesOf, isEmpty, isPlace } from './answers';
import { type Shape, sortOf } from './shape';

// Two states of a record side by side.

export interface Pair {
    readonly field: Field;
    /** The place of the answer, such as member[2]/age. */
    readonly at: string;
    readonly a: unknown;
    readonly b: unknown;
    readonly same: boolean;
}

/** Whether two answers say the same. A form that is saved again may write 5650 as 5650.0. */
export function sameAnswer(field: Field, a: unknown, b: unknown): boolean {
    if (isEmpty(a) || isEmpty(b)) return isEmpty(a) && isEmpty(b);
    if (sortOf(field) === 'number') return Number(a) === Number(b);
    if (isPlace(a) && isPlace(b))
        return (['lat', 'lon', 'alt', 'acc'] as const).every((k) => Number(a[k] ?? 0) === Number(b[k] ?? 0));
    if (Array.isArray(a) && Array.isArray(b))
        return a.length === b.length && a.every((v, i) => sameAnswer(field, v, b[i]));
    return a === b;
}

/** Every answer that either state has, in the order of the form. */
export function pairsOf(shape: Shape, a: Data, b: Data, path = '', above = ''): Pair[] {
    return shape.inside(path).flatMap((field): Pair[] => {
        if (field.path === 'meta' || field.meta) return [];
        const name = field.path.split('/').at(-1)!;
        const at = above ? `${above}/${name}` : name;
        const [x, y] = [a[name], b[name]];
        if (field.kind === 'value') {
            if (isEmpty(x) && isEmpty(y)) return [];
            return [{ field, at, a: x, b: y, same: sameAnswer(field, x, y) }];
        }
        const [xs, ys] = [entriesOf(x), entriesOf(y)];
        if (field.kind === 'group') return pairsOf(shape, xs[0] ?? {}, ys[0] ?? {}, field.path, at);
        return Array.from({ length: Math.max(xs.length, ys.length) }, (_, i) =>
            pairsOf(shape, xs[i] ?? {}, ys[i] ?? {}, field.path, `${at}[${i + 1}]`),
        ).flat();
    });
}
