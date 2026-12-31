// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { setTimeout as pause } from 'node:timers/promises';
import { setFlagsFromString } from 'node:v8';
import { runInNewContext } from 'node:vm';
import { expect, it } from 'vitest';
import type { Workbook } from '@/converter/types';
import { listsOf } from '@/console/areas/builder/model/choices';
import { takenNames } from '@/console/areas/builder/model/names';
import { newest } from '@/console/areas/builder/model/newest';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { withValue } from '@/console/areas/builder/model/sheets';
import { book, sheet } from './forms';

// Undoing keeps many states of a form. What was worked out of each must not stay with them.

setFlagsFromString('--expose-gc');
const collect = runInNewContext('gc') as () => void;

it('works out the same thing once, also when others came in between and somebody still has it', () => {
    let times = 0;
    const of = newest((key: { n: number }) => ({ double: key.n * 2, time: ++times }));
    const keys = [1, 2, 3, 4, 5].map((n) => ({ n }));
    const first = of(keys[0]!);
    keys.forEach(of);
    expect(of(keys[0]!)).toBe(first);
    expect(times).toBe(5);
});

it.each<[string, (form: Workbook) => object]>([
    ['the outline', outlineOf],
    ['the lists', listsOf],
    ['the names', takenNames],
])('An older state of a form does not keep %s', async (_, read) => {
    const states = [
        book(
            sheet('survey', 'type | name | hint', [['select_one a', 'q']]),
            sheet('choices', 'list_name | name | label', [['a', 'x', 'X']]),
        ),
    ];
    for (const text of ['1', '2', '3', '4']) {
        const next = withValue(states.at(-1)!, 'survey', 0, 'hint', text);
        states.push(withValue(next, 'choices', 0, 'label', text));
    }
    const known = states.map((form) => new WeakRef(read(form)));
    await pause(1);
    collect();
    expect(known.map((x) => !!x.deref())).toEqual([false, false, true, true, true]);
    expect(states).toHaveLength(5);
});
