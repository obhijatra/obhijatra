// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Workbook } from '@/converter/types';
import { listsOf } from '@/console/areas/builder/model/choices';
import { addLanguage } from '@/console/areas/builder/model/languages';
import { outlineOf } from '@/console/areas/builder/model/outline';
import {
    addQuestion,
    canChangeType,
    canMove,
    canWrap,
    changeType,
    duplicateItems,
    moveItems,
    removeItems,
    rowOf,
    setValue,
    setWording,
    unwrap,
    wrapItems,
} from '@/console/areas/builder/model/questions';
import { sheetOf } from '@/console/areas/builder/model/sheets';
import { book, column, drawn, id, idAt, sheet, table } from './forms';

const end = { parent: null, before: null };
const empty = (): Workbook => ({ schema: 'obhijatra-workbook/1', sheets: [] });

/** a, a group g with b and a repeat r with c, and d. */
const nested = () =>
    book(
        sheet('survey', 'type | name | label | relevant', [
            ['text', 'a', 'A'],
            ['begin group', 'g', 'G', '${a} != 1'],
            ['integer', 'b', 'B'],
            ['begin repeat', 'r', 'R'],
            ['select_one yes_no', 'c', 'C', '${b} > 1'],
            ['end repeat', 'r'],
            [null, null, null, null],
            ['end group'],
            ['date', 'd', 'D', '${c} = 1'],
        ]),
        sheet('choices', 'list_name | name | label', [
            ['yes_no', '1', 'Yes'],
            ['yes_no', '0', 'No'],
        ]),
    );

describe('adding', () => {
    it('makes a form out of nothing', () => {
        const first = addQuestion(empty(), 'text', end, { label: 'What is your name?' });
        const group = addQuestion(first.book, 'begin_group', end, { label: 'Your home' });
        const inside = addQuestion(group.book, 'integer', { parent: group.id, before: null });
        const { book: form } = addQuestion(
            inside.book,
            'note',
            { parent: null, before: first.id },
            { label: 'Hello' },
        );
        expect(table(form)).toEqual([
            'type | name | label',
            'note | hello | Hello',
            'text | what_is_your_name | What is your name?',
            'begin_group | your_home | Your home',
            'integer | question',
            'end_group',
        ]);
        expect(rowOf(form, inside.id)).toBe(3);
        expect(rowOf(first.book, inside.id)).toBe(-1);
    });
    it('puts the wording into the main language of the form, or the one that is asked for', () => {
        const form = book(
            sheet('survey', 'type | name | label::English (en) | label::বাংলা (bn)', [
                ['text', 'a', 'A', 'ক'],
            ]),
            sheet('settings', 'default_language', [['বাংলা (bn)']]),
        );
        const one = addQuestion(form, 'text', end, { label: 'আপনার গ্রাম' });
        const two = addQuestion(one.book, 'text', end, { label: 'Your village', language: 'English (en)' });
        expect(table(two.book).slice(2)).toEqual([
            'text | aponar_gram |  | আপনার গ্রাম',
            'text | your_village | Your village',
        ]);
    });
    it('gives a question with choices a list of its own', () => {
        const { book: form, id: it } = addQuestion(nested(), 'select_multiple', end, {
            label: 'Which crops?',
        });
        const { list, other } = outlineOf(form).byId.get(it)!;
        expect(listsOf(form).get(list)!.choices).toHaveLength(2);
        expect(other).toBe(false);
        const shared = addQuestion(form, 'select_one', end, { list: 'yes_no' }).book;
        expect(sheetOf(shared, 'choices')).toBe(sheetOf(form, 'choices'));
        expect(drawn(shared).at(-1)).toBe('select_one yes_no question');
    });
    it('stands before the end of a group, also where empty rows are, and behind the last question', () => {
        const form = nested();
        const inside = addQuestion(form, 'time', { parent: id(form, 'g'), before: null }, { name: 't' }).book;
        expect(drawn(inside)).toEqual([
            'text a',
            'begin_group g',
            '. integer b',
            '. begin_repeat r',
            '. . select_one yes_no c',
            '. time t',
            'date d',
        ]);
        expect(column(inside, 'type').slice(6, 9)).toEqual(['', 'time', 'end group']);
        const open = book(
            sheet('survey', 'type | name', [
                ['begin group', 'g'],
                ['text', 'a'],
            ]),
        );
        expect(
            drawn(addQuestion(open, 'text', { parent: id(open, 'g'), before: null }, { name: 'b' }).book),
        ).toEqual(['begin_group g (open)', '. text a', '. text b']);
    });
    it('calls what the form fills in by itself what it is, and avoids the names of an export', () => {
        const add = (type: string, label = '') =>
            column(addQuestion(empty(), type, end, { label }).book, 'name')[0];
        expect([add('start'), add('start-geopoint'), add('deviceid'), add('calculate')]).toEqual([
            'start',
            'start_geopoint',
            'deviceid',
            'calculation',
        ]);
        expect([add('text', 'Status'), add('text', 'Key')]).toEqual(['status_answer', 'key_answer']);
    });
});

describe('the wording of a new question', () => {
    const typed = (form: Workbook, it: number, ...texts: string[]) =>
        texts.reduce((b, text) => setWording(b, it, text, null), form);
    const name = (form: Workbook, it: number) => outlineOf(form).byId.get(it)!.name;

    it('gives it its name as long as somebody types', () => {
        const { book: form, id: it } = addQuestion(empty(), 'text', end);
        expect(name(form, it)).toBe('question');
        const next = typed(form, it, 'Y', 'Yo', 'Your ', 'Your age');
        expect(name(next, it)).toBe('your_age');
        expect(name(typed(next, it, 'Your', ''), it)).toBe('question');
        // After undoing, too.
        expect(name(typed(form, it, 'My'), it)).toBe('my');
    });
    it('no longer changes a name that somebody has given, uses or knows from a published version', () => {
        const added = addQuestion(empty(), 'text', end, { label: 'Your age' });
        const { id: it } = added;
        const given = setValue(added.book, it, 'name', 'years');
        expect(name(typed(given, it, 'Your age today'), it)).toBe('years');

        const again = addQuestion(empty(), 'text', end, { label: 'Your age' });
        const used = addQuestion(again.book, 'text', end, { label: 'You are ${your_age}' });
        expect(name(typed(used.book, again.id, 'Age'), again.id)).toBe('your_age');
        const known = setWording(again.book, again.id, 'Age', null, { published: new Set(['your_age']) });
        expect(name(known, again.id)).toBe('your_age');
        expect(name(typed(again.book, again.id, 'Age'), again.id)).toBe('age');
    });
    it('gives no name that a question of a published version had, however it is typed', () => {
        const published = new Set(['depth']);
        const { book: form, id: it } = addQuestion(empty(), 'text', end);
        const one = setWording(form, it, 'Depth', null, { published });
        expect(name(one, it)).toBe('depth_2');
        expect(name(setWording(one, it, 'Depth of the well', null, { published }), it)).toBe(
            'depth_of_the_well',
        );
    });
    it('comes from the first language and not from the translation', () => {
        const form = book(sheet('survey', 'type | name | label::English (en) | label::বাংলা (bn)', []));
        const { book: added, id: it } = addQuestion(form, 'text', end, { language: 'English (en)' });
        const one = setWording(added, it, 'Village', 'English (en)');
        const two = setWording(one, it, 'গ্রাম', 'বাংলা (bn)');
        expect(table(two)[1]).toBe('text | village | Village | গ্রাম');
        const other = setWording(added, it, 'গ্রাম', 'বাংলা (bn)');
        expect(column(other, 'name')).toEqual(['gram']);
    });
    it('comes from the first language also when that got its name later', () => {
        const { book: form, id: it } = addQuestion(empty(), 'text', end, { label: 'Village' });
        const two = addLanguage(addLanguage(form, 'English (en)'), 'বাংলা (bn)');
        const name = (b: Workbook) => column(b, 'name')[0];
        expect(name(setWording(two, it, 'গ্রাম', 'বাংলা (bn)'))).toBe('village');
        expect(name(setWording(two, it, 'Town', 'English (en)'))).toBe('town');
    });
    it('leaves the names of a form alone that was made elsewhere', () => {
        const form = book(sheet('survey', 'type | name | label', [['text', 'your_age', 'Your age']]));
        expect(column(typed(form, id(form, 'your_age'), 'Age'), 'name')).toEqual(['your_age']);
    });
    it('changes nothing for a text that is there with spaces around it', () => {
        const form = book(sheet('survey', 'type | name | label', [['text', 'a', ' Age ']]));
        expect(setWording(form, id(form, 'a'), 'Age', null)).toBe(form);
        expect(setValue(form, id(form, 'a'), 'hint', '')).toBe(form);
        expect(setValue(form, -5, 'hint', 'x')).toBe(form);
    });
});

describe('another type', () => {
    const form = () =>
        book(
            sheet(
                'survey',
                'type | name | label | appearance | parameters | choice_filter | required | constraint | mine',
                [
                    [
                        'select one from yes_no or other',
                        'a',
                        'A',
                        'w2 columns-3 minimal my-look',
                        'randomize=true;x=1',
                        'k = 1',
                        'yes',
                        '. != 2',
                        'm',
                    ],
                    ['int', 'n', 'N', ' thousands-sep  w1', null, null, 'yes', '. > 2'],
                    ['select_one_from_file towns.csv', 'f', 'F', 'minimal', 'value=code'],
                    ['image', 'p', 'P', 'new-front', 'max-pixels=1024'],
                ],
            ),
            sheet('choices', 'list_name | name | label', [['yes_no', 'y', 'Yes']]),
        );
    const row = (b: Workbook, at: number) => table(b)[at + 1];

    it('keeps what still makes sense', () => {
        const f = form();
        const a = id(f, 'a');
        expect(row(changeType(f, a, 'select_multiple'), 0)).toBe(
            "select_multiple yes_no or_other | a | A | w2 columns-3 minimal my-look | randomize=true;x=1 | k = 1 | yes | not(selected(., '2')) | m",
        );
        expect(row(changeType(f, a, 'rank'), 0)).toBe(
            "rank yes_no | a | A | w2 my-look | randomize=true;x=1 | k = 1 | yes | not(selected(., '2')) | m",
        );
        expect(row(changeType(f, a, 'text'), 0)).toBe(
            'text | a | A | w2 my-look | x=1 |  | yes | . != 2 | m',
        );
        expect(row(changeType(f, a, 'note'), 0)).toBe('note | a | A | w2 my-look | x=1 |  |  |  | m');
        expect(row(changeType(f, id(f, 'n'), 'decimal'), 1)).toBe(
            'decimal | n | N | thousands-sep  w1 |  |  | yes | . > 2',
        );
        expect(row(changeType(f, id(f, 'p'), 'video'), 3)).toBe('video | p | P | new-front');
        expect(row(changeType(f, id(f, 'f'), 'select_multiple_from_file'), 2)).toBe(
            'select_multiple_from_file towns.csv | f | F | minimal | value=code',
        );
    });
    it('keeps the meaning of the rules that ask for one of its choices, and the way back does so too', () => {
        const rules = [
            ["${a} = 'x'", "selected(${a}, 'x')"],
            ["${a} != 'x' and ${n} = 2", "not(selected(${a}, 'x')) and ${n} = 2"],
            ["not(${a}='x' or 'y' = ${last-saved#a})", null],
            ["if(${a} = 2, 'yes', 'no')", "if(selected(${a}, '2'), 'yes', 'no')"],
            // Nothing that asks for one of them.
            ["${a} = '' or ${a} = ${n} or ${n} = 'x' or 1 + ${a} = 2 or ${a} = 'x' + 1", null],
        ];
        const f = book(
            sheet('survey', 'type | name | relevant | choice_filter', [
                ['select_one yes_no', 'a'],
                ['integer', 'n'],
                ...rules.map(([rule], i) => ['text', `t${i}`, rule!]),
                ['select_one towns', 'town', null, "zone = ${a} and name != 'x'"],
                ['select_one_external towns', 'far', null, 'zone = ${a}'],
            ]),
            sheet('choices', 'list_name | name | zone', [['yes_no', 'x']]),
            sheet('settings', 'instance_name', [["if(${a} = 'x', 1, 2)"]]),
            sheet('entities', 'list_name | create_if', [['people', "'x' = ${a}"]]),
        );
        const many = changeType(f, id(f, 'a'), 'select_multiple');
        const others = ["not(selected(${a}, 'x') or selected(${last-saved#a}, 'y'))", rules[4]![0]];
        expect(column(many, 'relevant').slice(2, 7)).toEqual(rules.map(([, to]) => to ?? others.shift()));
        expect(column(many, 'choice_filter')[7]).toBe("selected(${a}, zone) and name != 'x'");
        // There an app looks only for what is equal.
        expect(column(many, 'choice_filter')[8]).toBe('zone = ${a}');
        expect(column(many, 'instance_name', null, 'settings')).toEqual(["if(selected(${a}, 'x'), 1, 2)"]);
        expect(column(many, 'create_if', null, 'entities')).toEqual(["selected(${a}, 'x')"]);

        const one = changeType(many, id(many, 'a'), 'select_one');
        expect(column(one, 'relevant').slice(2, 7)).toEqual([
            "${a} = 'x'",
            "${a} != 'x' and ${n} = 2",
            "not(${a} = 'x' or ${last-saved#a} = 'y')",
            "if(${a} = '2', 'yes', 'no')",
            rules[4]![0],
        ]);
        expect(column(one, 'choice_filter')[7]).toBe("zone = ${a} and name != 'x'");
        // The same number of answers, or another kind of question: the rules stay for a person to look at.
        expect(column(changeType(many, id(many, 'a'), 'rank'), 'relevant')).toEqual(column(many, 'relevant'));
        expect(column(changeType(f, id(f, 'a'), 'text'), 'relevant')).toEqual(column(f, 'relevant'));
    });
    it('gives a list where one is needed, and takes no file for a list', () => {
        const f = form();
        const { list } = outlineOf(changeType(f, id(f, 'n'), 'select_one')).byName.get('n')![0]!;
        expect(list).toBeTruthy();
        expect(listsOf(changeType(f, id(f, 'n'), 'select_one')).get(list)!.choices).toHaveLength(2);
        expect(row(changeType(f, id(f, 'n'), 'select_one', 'yes_no'), 1)).toMatch(/^select_one yes_no \| n/);
        expect(outlineOf(changeType(f, id(f, 'f'), 'select_one')).byName.get('f')![0]!.list).not.toBe(
            'towns.csv',
        );
        expect(row(changeType(f, id(f, 'a'), 'select_one_from_file'), 0)).toMatch(
            /^select_one_from_file \| a/,
        );
    });
    it('does nothing for the type it has, however that is written', () => {
        const f = form();
        expect(changeType(f, id(f, 'n'), 'integer')).toBe(f);
        expect(changeType(f, id(f, 'a'), 'select_one')).toBe(f);
    });
    it('turns a group into a repeat and back', () => {
        const f = nested();
        const g = id(f, 'g');
        const repeat = changeType(f, g, 'begin_repeat');
        expect(column(repeat, 'type')).toEqual([
            'text',
            'begin_repeat',
            'integer',
            'begin repeat',
            'select_one yes_no',
            'end repeat',
            '',
            'end_repeat',
            'date',
        ]);
        const counted = setValue(repeat, g, 'repeat_count', '3');
        expect(column(changeType(counted, g, 'begin_group'), 'repeat_count')[1]).toBe('');
        expect(canChangeType(outlineOf(f).byId.get(g)!, 'text')).toBe(false);
        expect(changeType(f, g, 'text')).toBe(f);
        expect(changeType(f, id(f, 'a'), 'begin_group')).toBe(f);
    });
});

describe('moving and removing', () => {
    it.each([
        [
            'd',
            'g',
            'b',
            [
                'text a',
                'begin_group g',
                '. date d',
                '. integer b',
                '. begin_repeat r',
                '. . select_one yes_no c',
            ],
        ],
        [
            'a d',
            'r',
            null,
            [
                'begin_group g',
                '. integer b',
                '. begin_repeat r',
                '. . select_one yes_no c',
                '. . text a',
                '. . date d',
            ],
        ],
        [
            'r',
            null,
            'a',
            ['begin_repeat r', '. select_one yes_no c', 'text a', 'begin_group g', '. integer b', 'date d'],
        ],
        [
            'g a',
            null,
            null,
            [
                'date d',
                'text a',
                'begin_group g',
                '. integer b',
                '. begin_repeat r',
                '. . select_one yes_no c',
            ],
        ],
        [
            'b g',
            null,
            null,
            [
                'text a',
                'date d',
                'begin_group g',
                '. integer b',
                '. begin_repeat r',
                '. . select_one yes_no c',
            ],
        ],
        [
            'b',
            'r',
            'c',
            [
                'text a',
                'begin_group g',
                '. begin_repeat r',
                '. . integer b',
                '. . select_one yes_no c',
                'date d',
            ],
        ],
    ] as const)('puts %s into %s before %s', (names, parent, before, after) => {
        const f = nested();
        const of = (name: string | null) => (name === null ? null : id(f, name));
        const ids = names.split(' ').map((name) => id(f, name));
        const to = { parent: of(parent), before: of(before) };
        expect(canMove(f, ids, to)).toBe(true);
        const next = moveItems(f, ids, to);
        expect(drawn(next)).toEqual(after);
        expect(ids.map((it) => outlineOf(next).byId.get(it)!.name)).toEqual(names.split(' '));
        expect(sheetOf(next, 'survey')!.rows).toHaveLength(9);
        expect(sheetOf(next, 'choices')).toBe(sheetOf(f, 'choices'));
    });
    it('is the same form when nothing changes its place', () => {
        const f = nested();
        const [a, g, d] = ['a', 'g', 'd'].map((name) => id(f, name)) as [number, number, number];
        expect(moveItems(f, [a], { parent: null, before: g })).toBe(f);
        expect(moveItems(f, [a], { parent: null, before: a })).toBe(f);
        expect(moveItems(f, [a, g], { parent: null, before: a })).toBe(f);
        expect(moveItems(f, [d], end)).toBe(f);
        expect(moveItems(f, [], end)).toBe(f);
    });
    it('puts nothing into itself, into a question or into a wrong place', () => {
        const f = nested();
        const [a, b, g, r] = ['a', 'b', 'g', 'r'].map((name) => id(f, name)) as [
            number,
            number,
            number,
            number,
        ];
        for (const [ids, to] of [
            [[g], { parent: r, before: null }],
            [[g], { parent: g, before: b }],
            [[b], { parent: a, before: null }],
            [[a], { parent: r, before: b }],
            [[a], { parent: 987_654, before: null }],
            [[a], { parent: null, before: 987_654 }],
        ] as const) {
            expect(canMove(f, ids, to)).toBe(false);
            expect(moveItems(f, ids, to)).toBe(f);
        }
    });
    it('leaves a group where it is that would swallow what comes after it', () => {
        const f = book(
            sheet('survey', 'type | name', [
                ['text', 'a'],
                ['begin group', 'g'],
                ['begin repeat', 'r'],
                ['end repeat'],
            ]),
        );
        expect(drawn(f)).toEqual(['text a', 'begin_group g (open)', '. begin_repeat r']);
        expect(canMove(f, [id(f, 'g')], { parent: null, before: id(f, 'a') })).toBe(false);
        expect(canMove(f, [id(f, 'r')], { parent: null, before: id(f, 'a') })).toBe(true);
        expect(canWrap(f, [id(f, 'g')])).toBe(false);
    });
    it('removes groups with everything in them, and leaves the choices', () => {
        const f = nested();
        const next = removeItems(f, [id(f, 'g'), id(f, 'c'), id(f, 'd')]);
        expect(drawn(next)).toEqual(['text a']);
        expect(sheetOf(next, 'choices')).toBe(sheetOf(f, 'choices'));
        expect(removeItems(f, [])).toBe(f);
        expect(drawn(removeItems(f, [id(f, 'a'), id(f, 'c')]))).toEqual([
            'begin_group g',
            '. integer b',
            '. begin_repeat r',
            'date d',
        ]);
    });
    it('moves many scattered questions of a long form quickly', () => {
        const rows = Array.from({ length: 1000 }, (_, i) => ['text', `q${i}`]);
        const f = book(sheet('survey', 'type | name', rows));
        const ids = rows.flatMap((_, i) => (i % 2 ? [idAt(f, i)] : []));
        const start = performance.now();
        const next = moveItems(f, ids, { parent: null, before: idAt(f, 0) });
        expect(performance.now() - start).toBeLessThan(1500);
        expect(column(next, 'name').slice(0, 2)).toEqual(['q1', 'q3']);
        expect(column(next, 'name').slice(498, 502)).toEqual(['q997', 'q999', 'q0', 'q2']);
    });
});

describe('groups around questions', () => {
    it('come and go without a trace', () => {
        const f = nested();
        const ids = [id(f, 'b'), id(f, 'r')];
        expect(canWrap(f, ids)).toBe(true);
        const { book: next, id: it } = wrapItems(f, ids, 'repeat');
        expect(drawn(next)).toEqual([
            'text a',
            'begin_group g',
            '. begin_repeat repeat',
            '. . integer b',
            '. . begin_repeat r',
            '. . . select_one yes_no c',
            'date d',
        ]);
        expect(unwrap(next, it)).toEqual(f);
        expect(drawn(unwrap(f, id(f, 'g')))).toEqual([
            'text a',
            'integer b',
            'begin_repeat r',
            '. select_one yes_no c',
            'date d',
        ]);
        expect(unwrap(f, id(f, 'a'))).toBe(f);
    });
    it('go only around neighbours', () => {
        const f = nested();
        const of = (...names: string[]) => names.map((name) => id(f, name));
        expect(canWrap(f, of('a', 'd'))).toBe(false);
        expect(canWrap(f, of('a', 'b'))).toBe(false);
        expect(canWrap(f, of('a', 'g', 'c'))).toBe(true);
        expect(canWrap(f, [])).toBe(false);
        expect(wrapItems(f, of('a', 'd'), 'group')).toEqual({ book: f, id: -1 });
    });
});

describe('copies', () => {
    it('stand behind the last one, with names of their own and references among them', () => {
        const f = nested();
        const { book: next, ids } = duplicateItems(f, [id(f, 'a'), id(f, 'g')]);
        expect(table(next).slice(9)).toEqual([
            'text | a_2 | A',
            'begin group | g_2 | G | ${a_2} != 1',
            'integer | b_2 | B',
            'begin repeat | r_2 | R',
            'select_one yes_no | c_2 | C | ${b_2} > 1',
            'end repeat | r_2',
            'end group',
            'date | d | D | ${c} = 1',
        ]);
        expect(ids).toEqual([id(next, 'a_2'), id(next, 'g_2')]);
        expect(sheetOf(next, 'choices')).toBe(sheetOf(f, 'choices'));
        expect(removeItems(next, ids)).toEqual(f);
        expect(drawn(duplicateItems(next, [id(next, 'c')]).book)).toContain('. . select_one yes_no c_3');
    });
    it('of a question that fills a shared list do not fill it a second time', () => {
        const f = book(
            sheet('survey', 'type | name | save_to', [['text', 'a', 'title']]),
            sheet('entities', 'list_name | label', [['trees', '${a}']]),
        );
        expect(column(duplicateItems(f, [id(f, 'a')]).book, 'save_to')).toEqual(['title', '']);
    });
    it('of what is unknown here are whole', () => {
        const f = book(
            sheet('survey', 'type | name | $kuid | kobo--score-choices | odd', [
                ['begin_score', 's', 'x1', 'marks'],
                ['score__row', 'clean', 'x2', null, 'o'],
                ['end_score', null, 'x3'],
                ['speed violations count', 'v', 'x4', null, 'p'],
            ]),
        );
        expect(table(duplicateItems(f, [idAt(f, 0), idAt(f, 3)]).book).slice(5)).toEqual([
            'begin_score | s_2 |  | marks',
            'score__row | clean_2 |  |  | o',
            'end_score',
            'speed violations count | v_2 |  |  | p',
        ]);
    });
});
