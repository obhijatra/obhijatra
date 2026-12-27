// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { describe, expect, it, test } from 'vitest';
import { pairsOf } from '@/console/areas/data/comparing';
import { fits, type Opened, pick, sorted } from '@/console/areas/data/opened/find';
import { readRecord, toValue } from '@/console/areas/data/opened/read';
import { pointsOf, summarise } from '@/console/areas/data/opened/summary';
import type { RecordFilter, RecordSelection } from '@/lib/api/types.gen';
import {
    household,
    householdWith,
    incomes,
    opened,
    TWO_SHAPES,
    twoRead,
    twoShapes,
    unions,
    visits,
    worked,
} from './household';

const ids = (records: readonly Opened[]) => records.map((r) => r.row.id).join('');
const find = (selection: RecordSelection, records = visits) =>
    ids(records.filter((r) => fits(household, r, selection)));

// The conditions and what they find are those of the server's TestFind (package data, find_test.go).
describe('finding opened records as the server finds the others', () => {
    it.each<[RecordFilter, string]>([
        [{}, 'abcd'],
        [{ field: 'visit/age', op: 'eq', value: '41' }, 'ac'],
        [{ field: 'visit/income', op: 'lt', value: '10' }, 'b'],
        [{ field: 'visit/water', op: 'in', values: ['yes', 'maybe'] }, 'ac'],
        [{ field: 'visit/crops', op: 'eq', value: 'rice' }, 'a'],
        [{ field: 'visit/date', op: 'gte', value: '2026-12-21' }, 'b'],
        [{ field: 'place', op: 'filled' }, 'ac'],
        [{ field: 'member', op: 'empty' }, 'cd'],
        [{ field: 'member/age', op: 'gt', value: '60' }, 'a'],
        [{ field: '@account', op: 'eq', value: 'karim' }, 'abcd'],
        [{ field: '@review', op: 'ne', value: 'received' }, ''],
        [{ field: '@received', op: 'lt', value: `${visits[2]!.row.received_at}` }, 'ab'],
        [
            {
                any: [
                    { field: 'name', op: 'eq', value: 'Karim' },
                    {
                        all: [
                            { field: 'district', op: 'eq', value: 'Rangpur' },
                            { field: 'visit/crops', op: 'empty' },
                        ],
                    },
                ],
            },
            'bc',
        ],
    ])('%j finds %j', (where, found) => {
        expect(find({ where })).toBe(found);
    });

    it('searches in the name, the collector and the IDs', () => {
        expect(find({ search: ' UUID:D ' })).toBe('d');
        expect(find({ search: 'karim' })).toBe('abcd');
        expect(find({ search: 'c' })).toBe('c');
        expect(find({ search: 'Rangpur' })).toBe('');
    });

    it('leaves out what is put aside or in the bin unless it is asked for', () => {
        const all = [
            opened('a', {}),
            opened('b', {}, { quarantine: 'bad_record' }),
            opened('c', {}, { deleted_at: 1 }),
        ];
        expect(find({}, all)).toBe('a');
        expect(find({ quarantined: 'only' }, all)).toBe('b');
        expect(find({ quarantined: 'with', deleted: 'with' }, all)).toBe('abc');
        expect(find({ deleted: 'only' }, all)).toBe('c');
    });

    it('finds no answer in a record that could not be opened', () => {
        const closed = { ...opened('x', {}), data: null };
        expect(find({ where: { field: 'name', op: 'filled' } }, [closed])).toBe('');
        expect(find({}, [closed])).toBe('x');
    });

    it('sorts with empty answers last, whichever way', () => {
        expect(ids(sorted(household, visits, 'visit/age', true))).toBe('cabd');
        expect(ids(sorted(household, visits, 'visit/age', false))).toBe('bacd');
        expect(ids(sorted(household, visits, '@received', false))).toBe('abcd');
        // A number, not its text: "9.75" would come after "10.50".
        expect(ids(sorted(household, visits.slice(0, 2), 'visit/income', false))).toBe('ba');
    });

    it('sorts names by the alphabet, also with a letter that has a dot below', () => {
        const named = ['রাশেদ', 'রা\u09dfহান', 'রানা'].map((name, i) => opened('abc'[i]!, { name }));
        expect(ids(sorted(household, named, 'name', false))).toBe('cba');
        expect(ids(sorted(household, named, 'name', true))).toBe('abc');
    });

    it('knows a number however it is written', () => {
        const income = (filter: RecordFilter) =>
            ids(
                sorted(
                    household,
                    incomes.filter((r) =>
                        fits(household, r, { where: { field: 'visit/income', ...filter } }),
                    ),
                    'visit/income',
                    false,
                ),
            );
        expect(income({ op: 'gt', value: '5000000' })).toBe('dab');
        expect(income({ op: 'gte', value: '5.0E6' })).toBe('dab');
        expect(income({ op: 'eq', value: '10000000' })).toBe('a');
        expect(income({ op: 'lt', value: '1' })).toBe('ieh');
        expect(income({ op: 'in', values: ['6000000.5', '.50', '5.00'] })).toBe('hcd');
        expect(ids(sorted(household, incomes, 'visit/income', false))).toBe('iehcdabfgjk');
        expect(ids(sorted(household, incomes, 'visit/income', true))).toBe('badcheikjgf');
        const [sum] = summarise(household, incomes, 0, {
            records: {},
            questions: ['visit/income'],
        }).questions;
        expect(sum).toMatchObject({ answered: 10, other: 3, numbers: { min: -12345678.5, max: 12345678.5 } });
    });

    it('finds a letter that was typed as one character or as two', () => {
        const [one, two] = ['ম\u09dfমনসিংহ', 'ম\u09af\u09bcমনসিংহ'];
        const read = readRecord(
            `<data><district>${two}</district><visit><age>${two}</age><water>${two}</water></visit></data>`,
            household,
            'v1',
        );
        expect(read.data).toEqual({ district: one, visit: { age: one, water: two } });
        const all = [opened('a', read.data), opened('b', { district: 'Rangpur' })];
        for (const value of [one, two]) {
            expect(find({ where: { field: 'district', op: 'eq', value } }, all)).toBe('a');
            for (const part of [value, value.slice(0, 2)])
                expect(find({ where: { field: 'district', op: 'contains', value: part } }, all)).toBe('a');
        }
        // The name of a choice is the form's, letter for letter.
        expect(find({ where: { field: 'visit/water', op: 'eq', value: two } }, all)).toBe('a');
        expect(find({ where: { field: 'visit/water', op: 'eq', value: one } }, all)).toBe('');
    });

    it('takes what a form works out for a number too', () => {
        const all = ['1.0E7', '+5', '007', '12345678901234567', 'none'].map((worth, i) =>
            opened('abcde'[i]!, { worth }),
        );
        const shape = householdWith(worked);
        const worth = (filter: RecordFilter) =>
            ids(all.filter((r) => fits(shape, r, { where: { field: 'worth', ...filter } })));
        expect(worth({ op: 'eq', value: '10000000' })).toBe('a');
        expect(worth({ op: 'in', values: ['10000000', '+5', '007'] })).toBe('abc');
        expect(worth({ op: 'ne', value: '10000000' })).toBe('bcde');
        expect(worth({ op: 'eq', value: '12345678901234568' })).toBe('');
        expect(worth({ op: 'eq', value: '12345678901234567' })).toBe('d');
        expect(worth({ op: 'eq', value: 'none' })).toBe('e');
    });

    it('tells apart two codes that have the same value as numbers', () => {
        const codes = '12E4 1E2 10E1 100 007 7 0105 105 1.50 1.5 +880 880 1.0E2'.split(' ');
        const all = codes.map((worth, i) => opened(String.fromCharCode(97 + i), { worth }));
        const shape = householdWith(worked);
        const worth = (op: string, ...values: string[]) =>
            ids(
                all.filter((r) =>
                    fits(shape, r, { where: { field: 'worth', op, value: values[0]!, values } }),
                ),
            );
        expect(worth('eq', '10E1')).toBe('c');
        expect(worth('eq', '007')).toBe('e');
        expect(worth('eq', '0105')).toBe('g');
        expect(worth('eq', '12E4')).toBe('a');
        expect(worth('eq', '120000')).toBe('');
        expect(worth('eq', '100')).toBe('dm');
        expect(worth('eq', '7')).toBe('f');
        expect(worth('eq', '1.5')).toBe('j');
        expect(worth('eq', '1.50')).toBe('i');
        expect(worth('eq', '880')).toBe('l');
        expect(worth('eq', '.7E1')).toBe('f');
        expect(worth('in', '100', '007', 'none')).toBe('dem');
        expect(worth('ne', '007')).toBe('abcdfghijklm');
        expect(worth('ne', '100')).toBe('abcefghijkl');
    });

    it('gives a table the values that it needs, and only the beginning of a long text', () => {
        const fields = ['name', 'visit/age', 'visit/crops', 'place', 'member'];
        expect(pick(household, visits[0]!.data, fields)).toEqual({
            member: 2,
            name: 'Rina',
            place: { acc: 4.5, alt: 0, lat: 25.75, lon: 89.25 },
            'visit/age': 41,
            'visit/crops': ['rice', 'jute'],
        });
        expect([...String(pick(household, visits[3]!.data, ['name'])['name'])]).toHaveLength(501);
        expect(pick(household, null, fields)).toEqual({});
    });
});

// The same questions and results as in the server's TestSummary.
test('totals of opened records are those that the server would give', () => {
    const questions = [
        'visit/water',
        'visit/crops',
        'visit/age',
        'visit/income',
        'visit/date',
        'name',
        'member/age',
    ];
    const sum = summarise(household, visits, 0, { records: {}, questions });
    expect(sum).toMatchObject({
        total: 4,
        quarantined: 0,
        conflicts: 0,
        reviews: { received: 4 },
        days: [{ day: '2026-12-26', count: 4 }],
        collectors: [{ account: 'karim', name: 'Karim Ali', count: 4 }],
    });
    const [water, crops, age, income, date, name, member] = sum.questions;
    expect(water).toMatchObject({
        answered: 3,
        empty: 1,
        choices: [
            { value: 'yes', count: 2 },
            { value: 'no', count: 1 },
        ],
    });
    expect(crops).toMatchObject({ answered: 2, choices: [{ count: 1 }, { count: 1 }, { count: 1 }] });
    expect(age!.numbers).toMatchObject({ min: 7, max: 41, median: 41, approximate: false });
    expect(age!.numbers!.mean).toBeCloseTo(29.67, 2);
    expect(income!.numbers).toMatchObject({ min: 9.75, max: 10.5, median: 10.125 });
    expect(date).toMatchObject({ kind: 'dates', first: '2026-12-20', last: '2026-12-21', empty: 2 });
    expect(name).toEqual({
        path: 'name',
        kind: 'answers',
        answered: 4,
        empty: 0,
        choices: [],
        other: 0,
        numbers: null,
        first: '',
        last: '',
    });
    expect(member).toMatchObject({ answered: 3, numbers: { max: 70 } });
    expect(pointsOf(household, visits, 'place').map((p) => [p.id, p.lat, p.lon])).toEqual([
        ['a', 25.75, 89.25],
        ['c', 25.5, 89.5],
    ]);
});

test('a code that stands for several things has one bar', () => {
    const records = ['1', '1', '2', '3'].map((union, i) => opened(`${i}`, { union }));
    const [sum] = summarise(householdWith(...unions), records, 0, {
        records: {},
        questions: ['union'],
    }).questions;
    expect(sum).toMatchObject({
        choices: [
            { value: '1', count: 2 },
            { value: '2', count: 1 },
        ],
        other: 1,
    });
});

describe('reading an opened record', () => {
    const xml = (inside: string) =>
        `<data id="household" version="1" xmlns:orx="http://openrosa.org/xforms">${inside}` +
        '<orx:meta><orx:instanceID>uuid:a</orx:instanceID><orx:instanceName> Rina </orx:instanceName></orx:meta></data>';

    it('gives groups, repeats and kinds of answers as the server stores them', () => {
        const read = readRecord(
            xml(
                '<name> রিনা </name><district/><visit><age> 41 </age><income>10.50</income><crops>rice  jute</crops></visit>' +
                    '<place>25.75 89.25 0 4.5</place><member><name>Tuli</name></member><member><age>70</age></member>',
            ),
            household,
            'v1',
        );
        expect(read).toMatchObject({ instance: 'uuid:a', title: 'Rina', flags: [] });
        expect(read.data).toEqual({
            // Spaces around a typed answer are part of it.
            name: ' রিনা ',
            visit: { age: 41, income: '10.50', crops: ['rice', 'jute'] },
            place: { lat: 25.75, lon: 89.25, alt: 0, acc: 4.5 },
            member: [{ name: 'Tuli' }, { age: 70 }],
            meta: { instanceID: 'uuid:a', instanceName: ' Rina ' },
        });
    });

    it('marks what does not fit the form, and keeps it', () => {
        const read = readRecord(
            xml('<visit><age>many</age><water>perhaps</water></visit><shoe>42</shoe>'),
            household,
            'v1',
        );
        expect(read.data).toMatchObject({ visit: { age: 'many', water: 'perhaps' } });
        expect(read.flags).toEqual([
            { path: 'visit/age', code: 'type' },
            { path: 'visit/water', code: 'choice' },
            { path: 'shoe', code: 'unknown' },
        ]);
    });

    it.each([
        ['int', '-7', -7],
        ['int', '7.5', null],
        ['int', '99999999999999999999', null],
        ['decimal', '1e3', '1e3'],
        ['decimal', 'ten', null],
        ['decimal', '1.0E7', '1.0E7'],
        ['decimal', '1.0E308', null],
        ['decimal', '1'.repeat(101), null],
        ['geopoint', '1 2 1e300', null],
        ['date', '2026-02-30', null],
        ['date', '2026-12-26', '2026-12-26'],
        ['time', '24:00', null],
        ['time', '09:15:00.000+06:00', '09:15:00.000+06:00'],
        ['dateTime', '2026-12-26T09:15:00.000+06:00', '2026-12-26T09:15:00.000+06:00'],
        ['dateTime', '2026-12-26', null],
        ['boolean', 'true', 'true'],
        ['geopoint', '91 0', null],
        ['geopoint', '25.1 89.2', { lat: 25.1, lon: 89.2 }],
        ['geotrace', '25.1 89.2 0 0', null],
        [
            'geotrace',
            '25.1 89.2; 25.2 89.3;',
            [
                { lat: 25.1, lon: 89.2 },
                { lat: 25.2, lon: 89.3 },
            ],
        ],
    ])('reads %s %j as %j', (type, text, value) => {
        expect(toValue(type, text)).toEqual(value);
    });
});

// The same records, conditions and findings as in the server's TestFindQuestionsThatBecameGroups.
describe('a name that was a question in one version and a group in another', () => {
    const [a, b] = [opened('a', twoRead.a), opened('b', twoRead.b)];

    it('is read as what it was', () => {
        expect(readRecord(TWO_SHAPES.a, twoShapes, 'v2').data).toEqual(twoRead.a);
        expect(readRecord(TWO_SHAPES.b, twoShapes, 'v3').data).toEqual(twoRead.b);
    });

    it.each<[RecordFilter, string]>([
        [{ field: 'who#', op: 'filled' }, 'a'],
        [{ field: 'who#', op: 'eq', value: 'Rina' }, 'a'],
        [{ field: 'who#', op: 'ne', value: 'Rina' }, 'b'],
        [{ field: 'who#', op: 'contains', value: 'kar' }, ''],
        [{ field: 'who', op: 'filled' }, 'b'],
        [{ field: 'who', op: 'empty' }, 'a'],
        [{ field: 'who/name', op: 'eq', value: 'Karim' }, 'b'],
        [{ field: 'kids#', op: 'eq', value: 'none' }, 'b'],
        [{ field: 'kids', op: 'filled' }, 'a'],
        [{ field: 'kids/age', op: 'gt', value: '4' }, 'a'],
        [{ field: 'place#', op: 'filled' }, 'a'],
        [{ field: 'place/lat', op: 'filled' }, 'b'],
        [{ field: 'tree/size#', op: 'eq', value: '7' }, 'a'],
        [{ field: 'tree/size/tall', op: 'eq', value: '7' }, 'b'],
    ])('%j finds %j', (where, found) => {
        expect(ids([a, b].filter((r) => fits(twoShapes, r, { where })))).toBe(found);
    });

    it('is sorted, listed and summed up apart', () => {
        expect(ids(sorted(twoShapes, [b, a], 'who#', false))).toBe('ab');
        expect(ids(sorted(twoShapes, [a, b], 'kids#', false))).toBe('ba');
        const paths = ['who', 'who#', 'kids', 'kids#', 'place#', 'place/lat'];
        expect(pick(twoShapes, a.data, paths)).toEqual({
            'who#': 'Rina',
            kids: 2,
            'place#': { lat: 25.5, lon: 89.5 },
        });
        expect(pick(twoShapes, b.data, paths)).toEqual({
            who: 1,
            'kids#': ['none', 'all'],
            'place/lat': 'north',
        });
        const questions = ['who#', 'who/name', 'kids#', 'kids/age', 'tree/size#', 'tree/size/tall'];
        const sums = summarise(twoShapes, [a, b], 0, { records: {}, questions }).questions;
        expect(sums.map((q) => q.answered)).toEqual([1, 1, 1, 2, 2, 1]);
        expect(pointsOf(twoShapes, [a, b], 'place#')).toMatchObject([{ id: 'a', lat: 25.5 }]);
    });

    it('is compared answer by answer', () => {
        const after = readRecord(
            '<data><who><name>Rina</name></who><kids>all</kids></data>',
            twoShapes,
            'v3',
        ).data;
        const pairs = pairsOf(twoShapes, { ...a.data, tree: [] }, after);
        expect(pairs.map((p) => p.at)).toEqual([
            'who#',
            'who[1]/name',
            'kids#',
            'kids[1]/age',
            'kids[2]/age',
            'place#',
        ]);
    });
});
