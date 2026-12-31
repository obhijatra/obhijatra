// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Workbook } from '@/converter/types';
import { otherCells, setCell } from '@/console/areas/builder/question/columns';
import { readLooks, withExtra, withLook, withOtherLooks } from '@/console/areas/builder/question/looks';
import { fileFor, mediumFor, named, setForAll, setForOne } from '@/console/areas/builder/question/media';
import { needOf } from '@/console/areas/builder/question/need';
import { columnsShown, settingsOf } from '@/console/areas/builder/question/offered';
import {
    otherParameters,
    parameterOf,
    withOtherParameters,
    withParameter,
} from '@/console/areas/builder/question/parameters';
import { canShow, pretend, scaleOf } from '@/console/areas/builder/question/pretend';
import { closeItem, timesOf } from '@/console/areas/builder/question/repeats';
import { isWorkedOut } from '@/console/areas/builder/question/starts';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { textFor } from '@/console/areas/builder/model/questions';
import { infoOf, type TypeInfo, TYPES } from '@/console/areas/builder/model/types';
import { book, drawn, id, idAt, sheet, table } from './forms';

const type = (name: string): TypeInfo => TYPES.get(name)!;
const itemOf = (form: Workbook, name: string) => outlineOf(form).byName.get(name)![0]!;

describe('how a question looks', () => {
    const one = type('select_one');

    it('is one look, what goes with it, and every other word as it is written', () => {
        const looks = readLooks(one, "Minimal w4 ex:org.example.scale(kind='two words') quick");
        expect(looks.main).toBe('minimal');
        expect(looks.others).toContain('w4');
        expect(looks.others).toContain("ex:org.example.scale(kind='two words')");
        expect(readLooks(one, '')).toMatchObject({ main: '', others: '' });
    });

    it('changes one word and leaves the others where they are', () => {
        expect(withLook(one, 'w4 minimal likert2', 'likert')).toBe('w4 likert likert2');
        expect(withLook(one, 'w4 minimal', '')).toBe('w4');
        expect(withLook(one, '', 'likert')).toBe('likert');
        expect(withLook(one, 'w4  MINIMAL', 'minimal')).toBe('w4  MINIMAL');
        expect(withOtherLooks(one, 'w4 minimal', 'w2 mine')).toBe('minimal w2 mine');
        expect(withOtherLooks(one, 'w4 minimal', '')).toBe('minimal');
    });

    it('keeps what was combined only when it goes with the new look too', () => {
        const range = type('range');
        const [first] = range.looks.filter((look) => look.also?.length);
        const extra = first!.also![0]!;
        const both = withExtra(first!.value, extra, true);
        expect(readLooks(range, both).extras).toContainEqual({ value: extra, on: true });
        expect(withExtra(both, extra, false)).toBe(first!.value);
        const alone = range.looks.find((look) => !look.also?.includes(extra) && look.value !== extra)!;
        expect(withLook(range, both, alone.value)).toBe(alone.value);
    });

    it('can be chosen and taken back for every type and every look that it has', () => {
        for (const info of TYPES.values())
            for (const { value } of info.looks) {
                const text = withLook(info, 'w4', value);
                expect(readLooks(info, text), `${info.type} ${text}`).toMatchObject({
                    main: value,
                    others: 'w4',
                });
                expect(withLook(info, text, '')).toBe('w4');
            }
    });
});

describe('the details of a type', () => {
    it('are read however they are separated, as the converter reads them', () => {
        const text = 'start = 1, end=5;step=0.5 Tick_Interval=2';
        expect(['start', 'end', 'step', 'tick_interval', 'seed'].map((x) => parameterOf(text, x))).toEqual([
            '1',
            '5',
            '0.5',
            '2',
            '',
        ]);
    });

    it('change one by one, and the rest of the cell stays as somebody wrote it', () => {
        const text = 'start = 1, end=5;step=0.5';
        expect(withParameter(text, 'end', '7')).toBe('start = 1, end=7;step=0.5');
        expect(withParameter(text, 'end', '5')).toBe(text);
        expect(withParameter(text, 'end', '')).toBe('start = 1;step=0.5');
        expect(withParameter(text, 'start', '')).toBe('end=5;step=0.5');
        expect(withParameter(text, 'seed', '')).toBe(text);
        expect(withParameter('', 'rows', '4')).toBe('rows=4');
        expect(withParameter('rows=4', 'rows', '')).toBe('');
        expect(withParameter('app=a.b', 'max-pixels', '640')).toBe('app=a.b max-pixels=640');
    });

    it('cannot break the cell with a space or an equals sign', () => {
        expect(withParameter('', 'app', 'org example=x')).toBe('app=orgexamplex');
    });

    it('keep what nobody here knows, also what cannot be read', () => {
        const known = ['start', 'end'];
        expect(otherParameters('start=1 mine=2 end=3', known)).toBe('mine=2');
        expect(otherParameters('start=1 what is this', known)).toBe('what is this');
        expect(withParameter('start=1 what is this', 'start', '2')).toBe('start=2 what is this');
        expect(withOtherParameters('start=1 mine=2', known, 'theirs=3')).toBe('start=1 theirs=3');
    });
});

describe('a scale', () => {
    it('is drawn with the values of the converter where nothing is written', () => {
        expect(scaleOf('')).toMatchObject({ start: 1, end: 10, step: 1 });
        expect(scaleOf('end=20 step=5')).toMatchObject({ start: 1, end: 20, step: 5 });
    });

    it('is not drawn while its numbers make no sense', () => {
        for (const text of ['start=5 end=5', 'step=0', 'end=ten', 'start=1 end=3 step=9'])
            expect(scaleOf(text)).toBeNull();
    });

    it('is not drawn step by step when somebody has typed a very large end', () => {
        const drawn = pretend({
            type: 'range',
            appearance: 'picker',
            parameters: 'end=1000000',
            marks: [],
        });
        expect(drawn?.appearance.range).toBeNull();
    });
});

it('every type that people answer is drawn as they will see it, or has choices', () => {
    for (const { type: name, asks, answers, family } of TYPES.values())
        if (asks && answers && family !== 'choice' && family !== 'structure')
            expect(canShow(name), name).toBe(true);
});

describe('a picture, a sound or a film', () => {
    const plain = book(
        sheet('survey', 'type | name | label | image', [
            ['text', 'a', 'A', 'a.png'],
            ['text', 'b', 'B'],
        ]),
    );
    const mixed = book(
        sheet('survey', 'type | name | label::English (en) | label::বাংলা (bn) | media::image', [
            ['text', 'a', 'Name', 'নাম', 'a.png'],
        ]),
    );

    it('has one cell in a form without languages', () => {
        expect(mediumFor(plain, itemOf(plain, 'a'), 'image')).toBe('all');
        const next = setForAll(plain, id(plain, 'b'), 'image', 'b.png');
        expect(table(next)).toEqual([
            'type | name | label | image',
            'text | a | A | a.png',
            'text | b | B | b.png',
        ]);
        expect(setForAll(next, id(plain, 'b'), 'image', '')).toEqual(plain);
    });

    it('says when only one language would show it, and can be given to all of them', () => {
        const a = itemOf(mixed, 'a');
        expect(mediumFor(mixed, a, 'image')).toBe('main');
        expect(fileFor(mixed, a, 'image', 'বাংলা (bn)')).toBe('a.png');
        const next = setForAll(mixed, a.id, 'image', 'a.png');
        const now = itemOf(next, 'a');
        expect(mediumFor(next, now, 'image')).toBe('all');
        for (const language of ['English (en)', 'বাংলা (bn)'])
            expect(textFor(next, now, 'image', language)).toBe('a.png');
        expect(textFor(next, now, 'image', null)).toBe('');
    });

    it('can be another one in one language, and the other languages keep theirs', () => {
        const next = setForOne(mixed, itemOf(mixed, 'a'), 'image', 'ক.png', 'বাংলা (bn)');
        const a = itemOf(next, 'a');
        expect(mediumFor(next, a, 'image')).toBe('each');
        expect(fileFor(next, a, 'image', 'English (en)')).toBe('a.png');
        expect(fileFor(next, a, 'image', 'বাংলা (bn)')).toBe('ক.png');
    });

    it('goes to wording without a language as well, when that stands beside a named one', () => {
        const both = book(
            sheet('survey', 'type | name | label | label::বাংলা (bn)', [['text', 'a', 'Name', 'নাম']]),
        );
        const next = setForAll(both, id(both, 'a'), 'image', 'a.png');
        const a = itemOf(next, 'a');
        expect(mediumFor(next, a, 'image')).toBe('all');
        for (const language of [null, 'বাংলা (bn)'])
            expect(textFor(next, a, 'image', language)).toBe('a.png');
        // One that stands in the plain column alone is not seen in the other language.
        const one = setForOne(next, a, 'image', '', 'বাংলা (bn)');
        expect(fileFor(one, itemOf(one, 'a'), 'image', 'বাংলা (bn)')).toBe('');
        expect(fileFor(one, itemOf(one, 'a'), 'image', null)).toBe('a.png');
    });

    it('gets a name of its own when another file has the same', () => {
        const file = (name: string, text: string) => new File([text], name, { lastModified: 1 });
        const there = [
            { name: 'image.jpg', file: file('image.jpg', 'one') },
            { name: 'image_2.jpg' },
            { name: 'plan' },
        ];
        expect(named(file('image.jpg', 'another'), there).name).toBe('image_3.jpg');
        expect(named(file('image.jpg', 'one'), there).name).toBe('image.jpg');
        expect(named(file('plan', 'x'), there).name).toBe('plan_2');
        expect(named(file('new.jpg', 'x'), there).name).toBe('new.jpg');
        // As the cell says it: য় has two spellings, and a cell has no spaces at its ends.
        expect(named(file(' কু\u09af\u09bcা.jpg', 'x'), there).name).toBe('কু\u09dfা.jpg');
    });
});

describe('columns that have no field', () => {
    const form = book(
        sheet('survey', 'type | name | Caption | label | my notes | kuid |  | bind::esri:length', [
            ['text', 'a', 'One', 'Two', 'ask Rina', 'k1', 'stray', '9'],
            ['text', 'b', '', 'Three', '', 'k2', '', ''],
        ]),
    );
    const others = (name: string) => {
        const item = itemOf(form, name);
        const info = infoOf(item);
        const settings = settingsOf(item, info, (column) => !!textFor(form, item, column));
        return otherCells(form, item, columnsShown(item, info, settings));
    };

    it('are shown with what stands in them, also a second one for the same thing', () => {
        expect(others('a').map(({ header, text }) => [header, text])).toEqual([
            ['label', 'Two'],
            ['my notes', 'ask Rina'],
            ['kuid', 'k1'],
            ['', 'stray'],
            ['bind::esri:length', '9'],
        ]);
        // The wording of the second question stands in the column that is shown as its wording.
        expect(others('b').some(({ text }) => text === 'Three')).toBe(false);
    });

    it('can be written, and nothing else changes', () => {
        const next = setCell(form, 1, 4, 'পরে জিজ্ঞাসা করুন');
        expect(table(next)[2]).toBe('text | b |  | Three | পরে জিজ্ঞাসা করুন | k2');
        expect(next.sheets[0]!.rows[0]).toBe(form.sheets[0]!.rows[0]);
        expect(setCell(form, 1, 4, '')).toBe(form);
    });
});

it('whether an answer is needed is read as the converter reads it', () => {
    for (const text of ['', 'no', 'No', 'false', 'FALSE', 'false()']) expect(needOf(text), text).toBe('no');
    for (const text of ['yes', 'Yes', 'true', 'TRUE', 'true()']) expect(needOf(text), text).toBe('yes');
    for (const text of ['${a} = 1', '1', 'হ্যাঁ']) expect(needOf(text), text).toBe('rule');
});

it('an answer at the start is a text or worked out, as the converter sees it', () => {
    const texts = ['Dhaka', '2026-01-01', 'a b', '12', '-3.5', 'ঢাকা (উত্তর)', '08:30', 'a-b', '017-222'];
    for (const text of texts) expect(isWorkedOut(text), text).toBe(false);
    for (const text of [
        'today()',
        '1+1',
        "concat('a', 'b')",
        '${a}',
        '${বয়স} + 1',
        'a - b',
        '+880',
        '7 div 2',
    ])
        expect(isWorkedOut(text), text).toBe(true);
});

describe('a repeat', () => {
    it('is asked as often as people need, a number of times, or as a formula says', () => {
        expect(['', '3', '${n}', '1 + 1'].map(timesOf)).toEqual(['people', 'fixed', 'formula', 'formula']);
    });
});

describe('a group without an end', () => {
    it('ends behind the last question in it', () => {
        const form = book(
            sheet('survey', 'type | name | label', [
                ['begin repeat', 'people', 'People'],
                ['begin_group', 'home', 'Home'],
                ['text', 'roof', 'Roof'],
                ['end_group'],
                ['text', 'last', 'Last'],
            ]),
        );
        expect(outlineOf(form).byName.get('people')![0]!.closed).toBe(false);
        const next = closeItem(form, id(form, 'people'));
        expect(outlineOf(next).all.every((item) => item.closed)).toBe(true);
        expect(table(next).slice(1, 6)).toEqual(table(form).slice(1));
        expect(table(next)).toHaveLength(7);
        expect(closeItem(next, id(next, 'people'))).toBe(next);
    });

    it('gets the right word where the wrong one stands', () => {
        const form = book(
            sheet('survey', 'type | name | label', [
                ['begin_repeat', 'people', 'People'],
                ['text', 'one', 'One'],
                ['end_group'],
                ['text', 'last', 'Last'],
            ]),
        );
        const first = outlineOf(form).all[0]!;
        const next = closeItem(form, first.id);
        expect(first.closed).toBe(false);
        expect(table(next).slice(1)).toEqual([
            'begin_repeat | people | People',
            'text | one | One',
            'end_repeat',
            'text | last | Last',
        ]);
        expect(drawn(next)[0]).toBe('begin_repeat people');
    });

    it('leaves a question as it is', () => {
        const form = book(sheet('survey', 'type | name', [['text', 'a']]));
        expect(closeItem(form, idAt(form, 0))).toBe(form);
        expect(closeItem(form, -1)).toBe(form);
    });
});
