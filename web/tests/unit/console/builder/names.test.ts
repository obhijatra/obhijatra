// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import {
    isName,
    nameFrom,
    numbered,
    renameItem,
    takenNames,
    usesOf,
} from '@/console/areas/builder/model/names';
import { sheetOf } from '@/console/areas/builder/model/sheets';
import { book, column, id, idAt, sheet, table } from './forms';

const free = new Set<string>();

describe('a name made from a wording', () => {
    it.each([
        ['How old are you?', 'how_old_are_you'],
        ['  Water —  where from?  ', 'water_where_from'],
        ['What’s your village’s name?', 'whats_your_villages_name'],
        ['How old is ${child_name}?', 'how_old_is_child_name'],
        ['<span style="color:red">**Important:** weight (kg)</span>', 'important_weight_kg'],
        ['Âge de l’enfant, où ?', 'age_de_lenfant_ou'],
        ['Straße', 'strasse'],
        ['How many people live in this household all year round?', 'how_many_people_live_in_this'],
        ['Donaudampfschifffahrtsgesellschaftskapitän', 'donaudampfschifffahrtsgesellscha'],
        ['2nd visit', '_2nd_visit'],
        ['আপনার নাম কী?', 'aponar_nam_ki'],
        ['বয়স কত (বছর)?', 'boyos_kot_bochhor'],
        ['পরিবারের সদস্য ৫ জন', 'poribarer_sodosyo_5_jon'],
        ['যুক্ত অক্ষর, গুরুত্ব ও অংশ', 'jukto_okshor_gurutbo_o_ongsho'],
        ['অ্যাপ', 'ap'],
        ['আপনার বয়স / Your age', 'aponar_boyos_your_age'],
    ])('%s', (wording, name) => {
        expect(nameFrom(wording, free)).toBe(name);
        expect(isName(name)).toBe(true);
    });

    it('is the same however a letter was typed', () => {
        for (const typed of ['ব\u09DFস', 'ব\u09AF\u09BCস']) expect(nameFrom(typed, free)).toBe('boyos');
    });
    it('is the fallback for a wording in letters it cannot read, and for none at all', () => {
        for (const wording of ['', ' ?! ', 'ما اسمك؟', 'آپ کی عمر 5'])
            expect(nameFrom(wording, free)).toMatch(/^question(_5)?$/);
        expect(nameFrom('', free, 'group')).toBe('group');
    });
    it('gets a number when it is taken, in capitals too, and stays short enough', () => {
        expect(nameFrom('Age', new Set(['age']))).toBe('age_2');
        expect(nameFrom('Age', new Set(['AGE', 'age_2']))).toBe('age_3');
        const long = nameFrom('How many people live in this house', free);
        const next = nameFrom('How many people live in this house', new Set([long]));
        expect([long, next]).toEqual(['how_many_people_live_in_this', 'how_many_people_live_in_this_2']);
        const full = 'a'.repeat(32);
        expect(nameFrom(full, new Set([full]))).toBe(`${'a'.repeat(30)}_2`);
        expect(numbered('age_2', new Set(['age', 'age_2']))).toBe('age_3');
    });
});

describe('what can be a name', () => {
    it.each(['age', 'Age_2', '_x', 'a.b-c', 'বয়স', 'নাম_২', 'возраст', 'العمر', 'आयु', '年齢', 'âge'])(
        '%s',
        (name) => expect(isName(name)).toBe(true),
    );
    it.each(['', '2nd', 'my age', '-a', '.a', 'a:b', 'a?', '😀', 'হঠাৎ', '২য়', 'ঽ', 'ā b', 'အသက်'])(
        'not %s',
        (name) => expect(isName(name)).toBe(false),
    );
});

const form = () =>
    book(
        sheet('survey', 'type | name | label::English | relevant | calculation | my notes', [
            ['integer', 'age', 'How old are you?'],
            [
                'text',
                'school',
                'You are ${age}. Which school?',
                '${age} < 18 and ${ages} > 1',
                null,
                'after ${age}',
            ],
            ['calculate', 'old', null, null, '${last-saved#age} + ${age}'],
        ]),
        sheet('choices', 'list_name | name | label', [['l', 'a', 'Older than ${age}']]),
        sheet('settings', 'form_title | instance_name', [['Visit', "concat('x', ${age})"]]),
        sheet('other', 'notes', [['ask ${age} first']], { name: 'Notes' }),
    );

describe('giving a question another name', () => {
    it('finds every place that uses it', () => {
        const f = form();
        expect(usesOf(f, 'age')).toEqual([
            { id: id(f, 'school'), role: 'survey', row: 1, key: 'label', language: 'English' },
            { id: id(f, 'school'), role: 'survey', row: 1, key: 'relevant', language: null },
            { id: id(f, 'school'), role: 'survey', row: 1, key: 'my notes', language: null },
            { id: id(f, 'old'), role: 'survey', row: 2, key: 'calculation', language: null },
            { role: 'choices', row: 0, key: 'label', language: null },
            { role: 'settings', row: 0, key: 'instance_name', language: null },
        ]);
        expect(usesOf(f, 'school')).toEqual([]);
    });
    it('changes them all in one step, and nothing else', () => {
        const f = form();
        const next = renameItem(f, id(f, 'age'), 'years');
        expect(table(next)).toEqual([
            'type | name | label::English | relevant | calculation | my notes',
            'integer | years | How old are you?',
            'text | school | You are ${years}. Which school? | ${years} < 18 and ${ages} > 1 |  | after ${years}',
            'calculate | old |  |  | ${last-saved#years} + ${years}',
        ]);
        expect(table(next, 'choices')[1]).toBe('l | a | Older than ${years}');
        expect(table(next, 'settings')[1]).toBe("Visit | concat('x', ${years})");
        expect(sheetOf(next, 'other')).toBe(sheetOf(f, 'other'));
        expect(id(next, 'years')).toBe(id(f, 'age'));
        expect(renameItem(next, id(next, 'years'), 'age')).toEqual(f);
        expect(renameItem(f, id(f, 'age'), 'age')).toBe(f);
    });
    it('finds a Bangla name in either spelling', () => {
        const name = 'ব\u09DFস';
        const f = book(
            sheet('survey', 'type | name | relevant', [
                ['integer', name],
                ['text', 'b', '${ব\u09AF\u09BCস} > 5'],
            ]),
        );
        expect(usesOf(f, name)).toHaveLength(1);
        expect(column(renameItem(f, id(f, name), 'age'), 'relevant')).toEqual(['', '${age} > 5']);
    });
    it('writes the text of a formula of Excel in its place, and leaves the other formulas', () => {
        const f = book(
            sheet('survey', 'type | name | relevant | label', [
                ['integer', 'age'],
                [
                    'text',
                    'b',
                    { t: 'text', v: '${age} > 5', f: '="${"&B2&"} > 5"' },
                    { t: 'number', v: '1', f: '=1' },
                ],
            ]),
        );
        const next = renameItem(f, id(f, 'age'), 'years');
        expect(sheetOf(next, 'survey')!.rows[1]!.cells).toEqual([
            'text',
            'b',
            '${years} > 5',
            { t: 'number', v: '1', f: '=1' },
        ]);
    });
    it('leaves the references alone while there is no name', () => {
        const f = form();
        const next = renameItem(f, id(f, 'age'), '');
        expect(column(next, 'name')).toEqual(['', 'school', 'old']);
        expect(column(next, 'relevant')[1]).toBe('${age} < 18 and ${ages} > 1');
    });
    it('changes the name behind the end of a group as well', () => {
        const f = book(
            sheet('survey', 'type | name', [
                ['begin group', 'g'],
                ['end group', 'g'],
            ]),
        );
        expect(table(renameItem(f, id(f, 'g'), 'home'))).toEqual([
            'type | name',
            'begin group | home',
            'end group | home',
        ]);
    });

    const twins = () =>
        book(
            sheet('survey', 'type | name | relevant', [
                ['text', 'age'],
                ['begin_repeat', 'child'],
                ['integer', 'age'],
                ['text', 'toy', '${age} < 5'],
                ['end_repeat'],
                ['text', 'job', '${age} > 5'],
            ]),
        );
    it('follows only what means this one, when two have the name', () => {
        const f = twins();
        const inner = renameItem(f, idAt(f, 2), 'child_age');
        expect(column(inner, 'name')).toEqual(['age', 'child', 'child_age', 'toy', '', 'job']);
        expect(column(inner, 'relevant')).toEqual(['', '', '', '${child_age} < 5', '', '${age} > 5']);
        const outer = renameItem(f, idAt(f, 0), 'my_age');
        expect(column(outer, 'relevant')).toEqual(['', '', '', '${age} < 5', '', '${my_age} > 5']);
    });
    it('takes the name that is there a second time by mistake without what asks for the first', () => {
        const f = book(
            sheet('survey', 'type | name | relevant', [
                ['integer', 'age'],
                ['text', 'job', '${age} > 5'],
                ['integer', 'age'],
            ]),
        );
        expect(column(renameItem(f, idAt(f, 2), 'age_2'), 'relevant')[1]).toBe('${age} > 5');
        expect(column(renameItem(f, idAt(f, 0), 'age_1'), 'relevant')[1]).toBe('${age_1} > 5');
    });
});

it('knows the names that are taken, also within a block of KoboToolbox', () => {
    const f = book(
        sheet('survey', 'type | name', [
            ['begin_score', 's'],
            ['score__row', 'clean'],
            ['end_score'],
            ['text', 'a'],
        ]),
    );
    expect([...takenNames(f)].sort()).toEqual(['a', 'clean', 'data', 'meta', 's']);
});
