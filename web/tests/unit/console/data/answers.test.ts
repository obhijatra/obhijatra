// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// @vitest-environment happy-dom

import { afterEach, beforeAll, describe, expect, it } from 'vitest';
import { answersTo, say } from '@/console/areas/data/answers';
import { pairsOf } from '@/console/areas/data/comparing';
import {
    carried,
    choicesOf,
    type Part,
    partText,
    readAsked,
    selectionOf,
    toFilter,
    withPart,
} from '@/console/areas/data/filters';
import { historyOf } from '@/console/areas/data/history';
import { firstAnswers } from '@/console/areas/data/shown';
import { recordTitle } from '@/console/areas/data/titles';
import { fileName } from '@/console/save';
import { d } from '@/console/areas/data/words';
import type { RecordRevision } from '@/lib/api/types.gen';
import { setLocale } from '@/lib/i18n';
import { household as shape, householdWith, twoShapes, unions, visits, worked } from './household';

beforeAll(async () => {
    await setLocale('en');
    await d.load();
});
afterEach(() => setLocale('en'));

const field = (path: string) => shape.field(path)!;
const nobody = () => '';

describe('questions', () => {
    it('are called by the language of the page, with what they stand in', async () => {
        expect(shape.label('visit/water')).toBe('Safe water?');
        expect(shape.fullLabel('member/age')).toBe("Member › Member's age");
        expect(shape.labelAt('member/age', 'member[2]/age')).toBe("Member 2 › Member's age");
        expect(shape.label('start')).toBe('Form opened');
        await setLocale('bn');
        expect(shape.label('visit/water')).toBe('নিরাপদ পানি?');
        expect(shape.label('visit/water', 'English (en)')).toBe('Safe water?');
        expect(shape.labelAt('member/age', 'member[2]/age')).toBe('সদস্য ২ › সদস্যের বয়স');
    });

    it('are told apart from a group or repeat with the same name', async () => {
        expect(twoShapes.label('who#')).toBe('Who (as a question)');
        expect(twoShapes.label('who')).toBe('All who');
        expect(twoShapes.labelAt('tree/size#', 'tree[2]/size#')).toBe('tree 2 › size (as a question)');
        await setLocale('bn');
        expect(twoShapes.label('who#')).toBe('Who (প্রশ্ন হিসেবে)');
        const part: Part = { field: 'tree/size#', op: 'gte', value: '7' };
        expect(readAsked(withPart({}, part)).parts).toEqual([part]);
    });

    it('show a code that a form works out as it is, and a number as people write it', () => {
        const all = householdWith(worked);
        const shown = (text: string) => say(all, all.field('worth')!, text);
        expect('007 0105 12E4 1.50 +880'.split(' ').map(shown)).toEqual('007 0105 12E4 1.50 +880'.split(' '));
        expect('1.0E7 7 1.5'.split(' ').map(shown)).toEqual(['10000000', '7', '1.5']);
    });

    it('show a number that a form works out in Bangla digits, but a code or a very long one as it is', async () => {
        const all = householdWith(worked);
        await setLocale('bn');
        const shown = '105 1.0E7 0105 1.50 12345678901234567'.split(' ').map((x) => say(all, worked, x));
        expect(shown).toEqual(['১০৫', '১০০০০০০০', '0105', '1.50', '12345678901234567']);
        // The result of a division has as many digits as fit, and is no code.
        const divided = '23.437499999999996 -0.6666666666666666 1.2345678901234E8 1.4285714285714285E7'.split(
            ' ',
        );
        expect(divided.map((x) => say(all, worked, x))).toEqual([
            '২৩.৪৩৭৪৯৯৯৯৯৯৯৯৯৯৬',
            '-০.৬৬৬৬৬৬৬৬৬৬৬৬৬৬৬৬',
            '১২৩৪৫৬৭৮৯.০১২৩৪',
            '১৪২৮৫৭১৪.২৮৫৭১৪২৮৫',
        ]);
    });

    it('show a code that stands for several things with all of them', () => {
        const all = householdWith(...unions);
        expect(all.codes('union')).toEqual(['1', '2']);
        expect(choicesOf(all, 'union', [])).toEqual(['1', '2']);
        expect(say(all, all.field('union')!, '1')).toBe('1 (Alpha / Beta)');
        expect(say(all, all.field('union')!, '2')).toBe('Gamma');
        const many = householdWith({
            path: 'place',
            kind: 'value',
            type: 'select1',
            choices: [...'abcdef'].map((c) => ({ value: '7', label: { en: c } })),
        });
        expect(many.choice('place', '7')).toBe('7 (a / b / c / d / e / …)');
        expect(many.choice('place', '8')).toBe('8');
        const part: Part = { field: 'union', op: 'in', value: '1 2' };
        expect(partText(all, part, nobody)).toBe('Union: 1 (Alpha / Beta) or Gamma');
    });

    it('that a table can hold are those with one answer in each record', () => {
        expect(shape.columns.map((f) => f.path)).toEqual([
            'start',
            'name',
            'district',
            'visit/date',
            'visit/age',
            'visit/income',
            'visit/water',
            'visit/crops',
            'place',
            'photo',
            'member',
            'meta/instanceID',
            'meta/instanceName',
        ]);
        expect(shape.firstColumns).toEqual(['name', 'district', 'visit/date', 'visit/age']);
    });
});

describe('answers', () => {
    it('are said in words, or as codes', async () => {
        expect(say(shape, field('visit/water'), 'yes')).toBe('Yes');
        expect(say(shape, field('visit/water'), 'yes', { codes: true })).toBe('yes');
        expect(say(shape, field('visit/water'), 'gone')).toBe('gone');
        expect(say(shape, field('visit/crops'), ['rice', 'jute'])).toBe('Rice and Jute');
        expect(say(shape, field('visit/date'), '2026-12-20')).toBe('20 Dec 2026');
        expect(say(shape, field('visit/income'), '10.50')).toBe('10.5');
        expect(say(shape, field('visit/income'), '12345678901234567890.5')).toBe('12345678901234567890.5');
        expect(say(shape, field('place'), { lat: 25.75, lon: 89.25 })).toBe('25.75000, 89.25000');
        expect(say(shape, field('member'), 0)).toBe('None');
        expect(say(shape, field('name'), '')).toBeNull();
        await setLocale('bn');
        expect(say(shape, field('visit/crops'), ['rice', 'jute'])).toBe('ধান এবং পাট');
        expect(say(shape, field('visit/age'), 41)).toBe('৪১');
        // A telephone number is text and stays as it was typed.
        expect(say(shape, field('name'), '01700')).toBe('01700');
    });

    it('in a repeat are found in every entry', () => {
        expect(answersTo(shape, visits[0]!.data!, 'member/age')).toEqual([3, 70]);
        expect(answersTo(shape, visits[2]!.data!, 'member/age')).toEqual([]);
        expect(answersTo(shape, visits[2]!.data!, 'visit/age')).toEqual([41]);
    });
});

describe('filters', () => {
    const part = (field: string, op: Part['op'], value = ''): Part => ({ field, op, value });

    it('can be kept in an address and read from it', () => {
        const query = withPart(
            withPart({ q: 'rina', state: 'approved', sort: 'name' }, part('name', 'contains', 'a~b')),
            part('@conflict', 'filled'),
        );
        expect(readAsked(query)).toEqual({
            search: 'rina',
            state: 'approved',
            parts: [part('name', 'contains', 'a~b'), part('@conflict', 'filled')],
        });
        expect(Object.keys(carried(query))).toEqual(['q', 'state', 'where']);
        expect(readAsked({ state: 'nonsense', where: ['', 'name', 'name~like~x'] })).toEqual({
            search: '',
            state: null,
            parts: [],
        });
    });

    it('become what the server takes', () => {
        expect(selectionOf(shape, { search: '', state: null, parts: [] })).toEqual({});
        expect(
            selectionOf(shape, {
                search: 'x',
                state: 'received',
                parts: [part('visit/water', 'in', 'yes no'), part('nowhere', 'eq', '1')],
            }),
        ).toEqual({
            search: 'x',
            where: {
                all: [
                    { field: '@review', op: 'eq', value: 'received' },
                    { field: 'visit/water', op: 'in', values: ['yes', 'no'] },
                ],
            },
        });
        // Until a day takes in all of it; days about the record begin at midnight where the person is.
        expect(toFilter(shape, part('visit/date', 'lte', '2026-12-31'))).toEqual({
            field: 'visit/date',
            op: 'lt',
            value: '2027-01-01',
        });
        expect(toFilter(shape, part('@received', 'gte', '2026-12-26'))).toEqual({
            field: '@received',
            op: 'gte',
            value: String(new Date(2026, 11, 26).getTime()),
        });
        expect(toFilter(shape, part('visit/date', 'gte', 'soon'))).toBeNull();
        expect(toFilter(shape, part('visit/age', 'contains', '4'))).toBeNull();
    });

    it('find a number that a form worked out by the Bangla digits it is shown in', () => {
        const all = householdWith(worked);
        const both = (op: Part['op'], ...values: string[]) => ({
            any: values.map((value) => ({ field: 'worth', op, value })),
        });
        expect(toFilter(all, part('worth', 'eq', '১০৫'))).toEqual(both('eq', '১০৫', '105'));
        expect(toFilter(all, part('worth', 'contains', '১.৫'))).toEqual(both('contains', '১.৫', '1.5'));
        expect(toFilter(all, part('worth', 'eq', '105'))).toEqual({ field: 'worth', op: 'eq', value: '105' });
        // Words stay as they were typed, and so does what people answered.
        const words = part('worth', 'contains', 'ওয়ার্ড ৫');
        expect(toFilter(all, words)).toEqual(words);
        expect(toFilter(all, part('name', 'eq', '১০৫'))).toEqual(part('name', 'eq', '১০৫'));
        expect(partText(all, part('worth', 'eq', '১০৫'), nobody)).toContain('১০৫');
    });

    it('are said in words', () => {
        const says = (p: Part) => partText(shape, p, (id) => (id === 'karim' ? 'Karim Ali' : ''));
        expect(says(part('visit/water', 'in', 'yes no'))).toBe('Safe water: Yes or No');
        expect(says(part('visit/age', 'gte', '1000'))).toBe('Age: at least 1,000');
        expect(says(part('visit/date', 'lte', '2026-12-26'))).toBe('Date: until 26 Dec 2026');
        expect(says(part('@account', 'in', 'karim'))).toBe('Collected by: Karim Ali');
        expect(says(part('@files_missing', 'filled'))).toBe('Files are missing');
        expect(says(part('photo', 'empty'))).toBe('Photo: not answered');
        expect(partText(shape, part('@account', 'in', 'x'), nobody)).toBe('Collected by: Nobody known');
    });
});

describe('two versions of a record', () => {
    it('are compared answer by answer, also where an entry was added', () => {
        const before = {
            name: 'Rina',
            visit: { age: 41, income: '10.50', crops: ['rice'] },
            member: [{ name: 'Tuli', age: 3 }],
        };
        const after = {
            name: 'Rina',
            visit: { age: 14, income: '10.5', crops: ['rice', 'fish'] },
            member: [{ name: 'Tuli', age: 3 }, { name: 'Babu' }],
        };
        const pairs = pairsOf(shape, before, after);
        expect(pairs.filter((p) => !p.same).map((p) => [p.at, p.a, p.b])).toEqual([
            ['visit/age', 41, 14],
            ['visit/crops', ['rice'], ['rice', 'fish']],
            ['member[2]/name', undefined, 'Babu'],
        ]);
        // 10.50 and 10.5 are one number.
        expect(pairs.find((p) => p.at === 'visit/income')!.same).toBe(true);
    });
});

describe('the history of a record', () => {
    const revision = (n: number, base: number, from: unknown, to: unknown): RecordRevision => ({
        revision: n,
        base,
        instance: `uuid:${n}`,
        source: 'web',
        account: 'mina',
        name: 'Mina Roy',
        note: '',
        conflict: false,
        version: 'v1',
        at: n,
        differences:
            n === 1
                ? []
                : [
                      { path: 'visit/age', at: 'visit/age', from, to },
                      { path: 'start', at: 'start', from: '', to: 'x' },
                      { path: 'meta/instanceID', at: 'meta/instanceID', from: '', to: 'x' },
                  ],
        more: false,
        kept: [],
    });
    const revisions = [revision(3, 2, 14, 15), revision(2, 1, 41, 14), revision(1, 0, null, null)];

    it('tells who did what and what changed, without what the app notes by itself', () => {
        const event = (kind: string, data: object) => ({
            kind,
            at: 5,
            account: 'mina',
            name: 'Mina Roy',
            data,
        });
        const steps = historyOf(
            {
                revisions,
                events: [
                    event('corrected', { rev: 2, reason: 'Phoned the family' }),
                    event('reviewed', { state: 'has_issues', note: 'Is the age right?' }),
                    event('received', { source: 'device' }),
                    event('something_new', {}),
                ],
            },
            shape,
        );
        expect(steps.map((s) => [s.title, s.note, s.who])).toEqual([
            ['Corrected on this website', 'Phoned the family', 'Mina Roy'],
            ['Sent back for correction', 'Is the age right?', 'Mina Roy'],
            ['Received from a device', '', 'Mina Roy'],
            ['Changed', '', 'Mina Roy'],
        ]);
        expect(steps[0]!.differences.map((c) => c.path)).toEqual(['visit/age']);
    });

    it('has with a correction what shared lists did not take over, row by row', () => {
        const kept = [
            ['salma', 'head_name', 'Salma', 'Selina'],
            ['salma', 'label', 'Salma', 'Selina'],
            ['tuli', 'age', '', '4'],
        ].map(([row, property, from, to]) => ({
            list: 'l',
            name: 'households',
            row: row!,
            label: row === 'salma' ? 'Salma' : '',
            property: property!,
            from: from!,
            to: to!,
        }));
        const event = { kind: 'edited', at: 5, account: 'mina', name: 'Mina Roy', data: { rev: 2 } };
        const steps = historyOf(
            { revisions: [{ ...revisions[1]!, kept }, revisions[2]!], events: [event] },
            shape,
        );
        expect(steps[0]!.kept.map((r) => [r.name, r.row, r.label, r.changes.length])).toEqual([
            ['households', 'salma', 'Salma', 2],
            ['households', 'tuli', '', 1],
        ]);

        // Once a person has chosen a version, it stands there. The first one has no other place.
        const chosen = (rev: number) => ({ ...event, kind: 'settled', data: { rev } });
        const shown = (events: (typeof event)[]) =>
            historyOf({ revisions: revisions.map((r) => ({ ...r, kept })), events }, shape).map((s) => [
                s.kept.length,
                s.differences.length,
            ]);
        expect(shown([chosen(2), event])).toEqual([
            [2, 0],
            [0, 1],
        ]);
        expect(shown([chosen(1), event])).toEqual([
            [2, 0],
            [2, 1],
        ]);
    });

    it('knows the first answer to a question that was corrected twice', () => {
        expect(firstAnswers(revisions, 3).get('visit/age')).toEqual({ value: 41 });
        expect(firstAnswers(revisions, 1).size).toBe(0);
    });
});

it('names records and files so that people and every system can read them', () => {
    expect(recordTitle({ title: '', instance: 'uuid:00e1-188d053a1045' })).toBe('Record …3a1045');
    expect(fileName('রিনা: "বাড়ি"/১', 'xml')).toBe('রিনা বাড়ি ১.xml');
});
