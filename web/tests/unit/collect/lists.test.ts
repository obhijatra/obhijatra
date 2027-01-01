// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// The page of a shared list: what somebody chose to see of it, and in which order.
import { describe, expect, it, vi } from 'vitest';
import {
    type Entry,
    type Look,
    entriesOf,
    finder,
    firstLook,
    isFirst,
    itemsOf,
    keepLook,
    places,
    readList,
    readLook,
    valuesIn,
} from '@/collect/state/lists';
import { engine } from '@/collect/state/app';
import type { ListItem } from '@/device';
import { Field } from '../device/field';
import type { FakeServer } from '../device/server';

const columns = ['village', 'people', 'constructor'];

/** Households with their village, the number of people, and when they were changed. */
const households: [name: string, village: string, people: string, at: number][] = [
    ['Abdul', 'Char Kalia', '9', 300],
    ['Bokul', 'মিঠাপুর', '১০', 100],
    ['Chaina', 'Char Kalia', '', 400],
    ['Dulal', '', '2', 200],
    ['Ember', 'char kalia', 'many', 0],
    ['Farida', 'Bagmara', '2.5', 250],
];

/** The server has a household as it is above, or with other values. */
function home(s: FakeServer, i: number, other: Record<string, string> = {}): void {
    const [label, village, people, at] = households[i]!;
    const data = { village, people, ...other };
    s.put('entity', `id-${i}`, { list: 'list-1', uuid: `home-${i}`, label, version: 1, owner: '', at, data });
}

async function opened(): Promise<Field> {
    return Field.ready((s) => {
        s.put('list', 'list-1', { project: 'project-1', name: 'homes', title: '', properties: columns });
        households.forEach((_, i) => home(s, i));
        s.addForm('visit', { attachments: [{ name: 'homes.csv', list: 'list-1' }] });
    });
}

const seen = (f: Field, look: Partial<Look>): Promise<Entry[]> =>
    f.do(async () => entriesOf(await f.vault.rows.list('list-1'), { ...firstLook, ...look }));
const names = (entries: Entry[]) => entries.map((e) => e.label).join(' ');

describe('the page of a shared list', () => {
    it('shows the columns that were chosen, in the order in which they were chosen', async () => {
        const f = await opened();
        expect((await seen(f, {})).map((e) => [e.label, e.shown])).toContainEqual(['Abdul', []]);
        const two = await seen(f, { columns: ['people', 'village'], group: 'village' });
        expect(two[1]).toEqual({
            uuid: 'home-1',
            label: 'Bokul',
            at: 100,
            shown: ['১০', 'মিঠাপুর'],
            group: 'মিঠাপুর',
        });
        // Every object seems to have something under this name.
        expect((await seen(f, { columns: ['constructor'] })).map((e) => e.shown[0])).toEqual(
            households.map(() => ''),
        );
    });

    it('orders by name, by the last change, or by a column with numbers by their size', async () => {
        const f = await opened();
        expect(names(await seen(f, {}))).toBe('Abdul Bokul Chaina Dulal Ember Farida');
        expect(names(await seen(f, { sort: { by: 'change' } }))).toBe(
            'Chaina Abdul Farida Dulal Bokul Ember',
        );
        // Numbers in either kind of digits, then words, and last what is empty.
        expect(names(await seen(f, { sort: { by: 'column', column: 'people' } }))).toBe(
            'Dulal Farida Abdul Bokul Ember Chaina',
        );
        expect(names(await seen(f, { sort: { by: 'column', column: 'village' } }))).toBe(
            'Farida Abdul Chaina Ember Bokul Dulal',
        );
    });

    it('leaves out what has another value, or any', async () => {
        const f = await opened();
        const only = (value: string) => seen(f, { filter: { column: 'village', value } });
        expect(names(await only('Char Kalia'))).toBe('Abdul Chaina');
        expect(names(await only(''))).toBe('Dulal');
        expect(await only('Nowhere')).toEqual([]);
    });

    it('is searched by name and by the columns that can be seen', async () => {
        const f = await opened();
        const entries = await seen(f, { columns: ['village', 'people'], group: 'village' });
        expect(names(finder(entries, 2)(' CHAR '))).toBe('Abdul Chaina Ember');
        expect(names(finder(entries, 2)('১০'))).toBe('Bokul');
        // A phone has no room for it.
        expect(names(finder(entries, 1)('১০'))).toBe('');
        expect(names(finder(entries, 0)('BO'))).toBe('Bokul');
        expect(finder(entries, 0)('  ')).toBe(entries);
    });

    it('is searched by the names of its groups too, which can be seen as well', async () => {
        const f = await opened();
        const grouped = await seen(f, { columns: ['people'], group: 'village' });
        expect(names(finder(grouped, 1)('char'))).toBe('Abdul Chaina Ember');
        const alone = await seen(f, { columns: ['people'] });
        expect(names(finder(alone, 1)('char'))).toBe('');
    });

    it('is read again when its blocks were merged between the opening and the reading', async () => {
        const f = await opened();
        const { rows } = f.vault;
        await f.do(() => keepLook(f.vault, 'list-1', { ...firstLook, columns: ['people'] }));
        const open = rows.list.bind(rows);
        let merged = false;
        const spy = vi.spyOn(rows, 'list').mockImplementation(async (list) => {
            const view = await open(list);
            if (merged) return view;
            merged = true;
            // Every exchange brings one row and with it one more block, until there are enough to merge.
            for (let people = 20; people < 40; people++) {
                home(f.server, 0, { people: `${people}` });
                await f.engine.sendNow({ overMobileData: true });
            }
            await expect(view.lines(['people'])).rejects.toMatchObject({ code: 'not_found' });
            return view;
        });
        const { size, entries } = await f.do(() => readList(f.vault, 'list-1'));
        expect([size, entries.length, entries[0]]).toMatchObject([6, 6, { label: 'Abdul', shown: ['39'] }]);
        spy.mockRestore();
    });

    it('puts entries into groups with their number, closed until somebody opens one', async () => {
        const f = await opened();
        const entries = await seen(f, { group: 'village', sort: { by: 'change' } });
        const lines = (open: string[]) =>
            itemsOf(entries, 'village', (g) => open.includes(g)).map((i) =>
                i.kind === 'entry' ? i.entry.label : `${i.group.value || '-'}: ${i.group.n}`,
            );
        const closed = ['Bagmara: 1', 'Char Kalia: 2', 'char kalia: 1', 'মিঠাপুর: 1', '-: 1'];
        expect(lines([])).toEqual(closed);
        expect(lines(['Char Kalia', ''])).toEqual([
            ...closed.slice(0, 2),
            'Chaina',
            'Abdul',
            ...closed.slice(2),
            'Dulal',
        ]);
        expect(itemsOf(entries, null, () => false)).toHaveLength(entries.length);
    });

    it('offers the values of a column with the number of entries', () => {
        expect(valuesIn(['10', '', '9', '10', 'b', 'A', ''])).toEqual([
            { value: '9', n: 1 },
            { value: '10', n: 2 },
            { value: 'A', n: 1 },
            { value: 'b', n: 1 },
            { value: '', n: 2 },
        ]);
    });
});

describe('how somebody looks at a list', () => {
    const list = (properties: string[]) => ({ id: 'list-1', properties }) as ListItem & { id: string };

    it('is kept on the device, without columns that the list has lost', async () => {
        const f = await opened();
        expect(isFirst(await f.do(() => readLook(f.vault, list(columns))))).toBe(true);
        const look: Look = {
            columns: ['people', 'village'],
            sort: { by: 'column', column: 'people' },
            filter: { column: 'village', value: 'Char Kalia' },
            group: 'village',
        };
        await f.do(() => keepLook(f.vault, 'list-1', look));
        await f.reopen({ unlock: true });
        expect(await f.do(() => readLook(f.vault, list(columns)))).toEqual(look);
        expect(await f.do(() => readLook(f.vault, { ...list(columns), id: 'list-2' }))).toEqual(firstLook);
        expect(await f.do(() => readLook(f.vault, list(['people'])))).toEqual({
            columns: ['people'],
            sort: look.sort,
            filter: null,
            group: null,
        });
        expect(isFirst(await f.do(() => readLook(f.vault, list([]))))).toBe(true);
    });

    it('and what was looked for is forgotten when the store is locked', async () => {
        const f = await opened();
        engine.value = f.engine;
        places.set('list-1', { search: 'Abdul', open: [], at: null });
        engine.value = null;
        expect(places.size).toBe(0);
    });
});
