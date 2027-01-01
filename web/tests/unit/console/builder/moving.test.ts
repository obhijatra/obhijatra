// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Workbook } from '@/converter/types';
import { landing, linesOf, placeFor, step, type Way } from '@/console/areas/builder/model/moving';
import { rootsOf } from '@/console/areas/builder/model/tree';
import { outlineOf } from '@/console/areas/builder/model/outline';
import type { Position } from '@/console/areas/builder/model/questions';

/** A form in short: "a (b c (d)) e" is the question a, a group with b, c and a group with d, and e. */
function form(text: string): Workbook {
    let groups = 0;
    const rows = [...text.replaceAll(' ', '')].map((sign) => ({
        cells: sign === '(' ? ['begin group', `g${++groups}`] : sign === ')' ? ['end group'] : ['text', sign],
    }));
    const columns = [{ header: 'type' }, { header: 'name' }];
    return { schema: 'obhijatra-workbook/1', sheets: [{ name: 'survey', role: 'survey', columns, rows }] };
}
function open(text: string) {
    const outline = outlineOf(form(text));
    const id = (name: string) => outline.byName.get(name)![0]!.id;
    const name = (n: number | null) => (n === null ? null : outline.byId.get(n)!.name);
    return {
        outline,
        id,
        ids: (names: string) => new Set([...names.matchAll(/g\d|\w/g)].map((m) => id(m[0]))),
        /** "in g1 before b", "in the form at the end" */
        say: (to: Position | null) =>
            to &&
            `in ${name(to.parent) ?? 'the form'} ${to.before ? `before ${name(to.before)}` : 'at the end'}`,
    };
}
const FORM = 'a (b c (d)) e';
const shown = (names: string, text = FORM, only?: string) => {
    const { outline, ids } = open(text);
    return linesOf(outline, ids(names), only === undefined ? undefined : ids(only));
};

describe('the lines of the outline', () => {
    it('show everything with its place in its group', () => {
        expect(shown('').map(({ item, at, of, open }) => [item.name, item.depth, at, of, open])).toEqual([
            ['a', 0, 1, 3, undefined],
            ['g1', 0, 2, 3, true],
            ['b', 1, 1, 3, undefined],
            ['c', 1, 2, 3, undefined],
            ['g2', 1, 3, 3, true],
            ['d', 2, 1, 1, undefined],
            ['e', 0, 3, 3, undefined],
        ]);
    });
    it('leave out what is in a folded group', () => {
        expect(shown('g1').map((line) => line.item.name)).toEqual(['a', 'g1', 'e']);
    });
    it('show what somebody looks for with the groups around it, also folded ones', () => {
        expect(shown('g1 g2', FORM, 'd').map((line) => line.item.name)).toEqual(['g1', 'g2', 'd']);
    });
});

it('Of several things of which one is in another, the outer one counts', () => {
    const { outline, ids } = open(FORM);
    expect(rootsOf(outline, [...ids('e d g1')]).map((item) => item.name)).toEqual(['g1', 'e']);
});

describe('where something new goes', () => {
    it.each([
        ['a', false, 'in the form before g1'],
        ['e', false, 'in the form at the end'],
        ['g1', false, 'in the form before e'],
        ['g1', true, 'in g1 at the end'],
        ['g2', false, 'in g1 at the end'],
        ['a', true, 'in the form before g1'],
    ])('%s, inside: %s', (name, inside, there) => {
        const { outline, id, say } = open(FORM);
        expect(say(placeFor(outline, outline.byId.get(id(name)), inside))).toBe(there);
    });
    it('without anything open it is the end of the form', () => {
        expect(placeFor(open(FORM).outline, undefined, true)).toEqual({ parent: null, before: null });
    });
});

describe('one place further', () => {
    it.each<[string, Way, string, string | null]>([
        ['a', 'up', '', null],
        ['a', 'down', '', 'in g1 before b'],
        ['a', 'down', 'g1', 'in the form before e'],
        ['a', 'in', 'g1', 'in g1 before b'],
        ['a', 'out', '', null],
        ['b', 'up', '', 'in the form before g1'],
        ['b', 'down', '', 'in g1 before g2'],
        ['b', 'out', '', 'in the form before e'],
        ['c', 'in', '', 'in g2 before d'],
        ['d', 'down', '', 'in g1 at the end'],
        ['g2', 'down', '', 'in the form before e'],
        ['e', 'up', '', 'in g1 at the end'],
        ['e', 'up', 'g1', 'in the form before g1'],
        ['e', 'in', 'g1', 'in g1 at the end'],
        ['e', 'down', '', null],
        // Several move together and end up beside each other.
        ['b c', 'down', '', 'in g2 before d'],
        ['b c', 'up', '', 'in the form before g1'],
        ['a e', 'up', '', null],
        ['b g2', 'down', '', 'in the form before e'],
        ['b d', 'down', '', 'in g1 at the end'],
    ])('%s %s, folded: %s', (names, way, folded, there) => {
        const { outline, ids, say } = open(FORM);
        expect(say(step(outline, [...ids(names)], way, ids(folded)))).toBe(there);
    });
});

describe('where something lands that is let go', () => {
    const drop = (names: string, gap: number, wish: number, folded = '') => {
        const { outline, ids, say } = open(FORM);
        const moving = ids(names);
        const inside = (item: { id: number; parent: { id: number } | null }): boolean =>
            moving.has(item.id) || (!!item.parent && inside(item.parent as never));
        const lines = linesOf(outline, ids(folded)).filter((line) => !inside(line.item));
        const { to, depth } = landing(outline, lines, moving, gap, wish);
        return `${say(to)}, ${depth}`;
    };
    it.each([
        // The lines that stay for "a" are: g1 b c g2 d e
        ['a', 0, 0, '', 'in the form before g1, 0'],
        ['a', 1, 0, '', 'in g1 before b, 1'],
        ['a', 3, 5, '', 'in g1 before g2, 1'],
        ['a', 5, 0, '', 'in the form before e, 0'],
        ['a', 5, 1, '', 'in g1 at the end, 1'],
        ['a', 5, 9, '', 'in g2 at the end, 2'],
        ['a', 6, 3, '', 'in the form at the end, 0'],
        ['a', 1, 3, 'g1', 'in the form before e, 0'],
        // a g1 g2 d e: the first place in the group is before what stays there
        ['b c', 2, 0, '', 'in g1 before g2, 1'],
        // a g1 b c e
        ['g2', 4, 1, '', 'in g1 at the end, 1'],
    ])('%s before line %i, as deep as %i, folded: %s', (names, gap, wish, folded, there) => {
        expect(drop(names, gap, wish, folded)).toBe(there);
    });
});
