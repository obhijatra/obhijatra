// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Workbook } from '@/converter/types';
import { listsOf } from '@/console/areas/builder/model/choices';
import { clipFromText, clipOf, clipText, pasteClip } from '@/console/areas/builder/model/clipboard';
import { outlineOf } from '@/console/areas/builder/model/outline';
import { duplicateItems } from '@/console/areas/builder/model/questions';
import { sheetOf } from '@/console/areas/builder/model/sheets';
import { composed } from '@/lib/search';
import { book, column, drawn, id, idAt, sheet, table } from './forms';

const end = { parent: null, before: null };

const source = () =>
    book(
        sheet('survey', 'type | name | label::English (en) | label::Bangla (bn) | relevant | my notes', [
            ['begin_group', 'home', 'Your home', 'আপনার বাড়ি'],
            ['select_one water', 'from', 'Where is your water from?', 'পানি কোথায় পান?', null, 'ask Rina'],
            ['text', 'other', 'Which "one"?\nTell all.', 'কোনটি?', "${from} = '9'"],
            ['end_group'],
            ['text', 'last', 'Thank you', 'ধন্যবাদ'],
        ]),
        sheet('choices', 'list_name | name | label::English (en) | label::Bangla (bn) | near', [
            ['yes_no', '1', 'Yes', 'হ্যাঁ'],
            ['water', { t: 'number', v: '1', f: '=1' }, 'Tube well', 'নলকূপ', 'n'],
            ['water', { t: 'number', v: '9' }, 'Other', 'অন্য'],
        ]),
    );

describe('copying into another form', () => {
    it('brings the questions with their lists, by the languages of that form', () => {
        const s = source();
        const target = book(
            sheet('survey', 'type | name | hint | label::বাংলা (bn)', [['text', 'home', null, 'বাড়ি']]),
            sheet('choices', 'list_name | name | label::বাংলা (bn)', [['water', 'x', 'এক্স']]),
        );
        const { book: next, ids, left } = pasteClip(target, clipOf(s, [id(s, 'home')]), end);
        expect(table(next)).toEqual(
            [
                'type | name | hint | label::বাংলা (bn) | relevant | my notes',
                'text | home |  | বাড়ি',
                'begin_group | home_2 |  | আপনার বাড়ি',
                'select_one water_2 | from |  | পানি কোথায় পান? |  | ask Rina',
                "text | other |  | কোনটি? | ${from} = '9'",
                'end_group',
            ].map(composed),
        );
        expect(table(next, 'choices')).toEqual([
            'list_name | name | label::বাংলা (bn) | near',
            'water | x | এক্স',
            'water_2 | 1 | নলকূপ | n',
            'water_2 | 9 | অন্য',
        ]);
        expect(left).toEqual(['English (en)']);
        expect(ids).toEqual([id(next, 'home_2')]);
        // Once more: the list is there already.
        const again = pasteClip(next, clipOf(s, [id(s, 'from')]), end).book;
        expect(listsOf(again).size).toBe(2);
        expect(drawn(again).at(-1)).toBe('select_one water_2 from_2');
    });
    it('takes over all languages of the first questions, and gives an empty form all its columns', () => {
        const s = source();
        const nothing: Workbook = { schema: 'obhijatra-workbook/1', sheets: [] };
        const next = pasteClip(nothing, clipOf(s, [id(s, 'home'), id(s, 'last')]), end);
        expect(next.left).toEqual([]);
        expect(table(next.book)[0]).toBe(
            'type | name | label::English (en) | label::Bangla (bn) | relevant | my notes',
        );
        expect(listsOf(next.book).get('water')!.choices).toHaveLength(2);
        expect(listsOf(next.book).has('yes_no')).toBe(false);
        // The formula stays behind, its value and its type come along.
        expect(sheetOf(next.book, 'choices')!.rows[0]!.cells[1]).toEqual({ t: 'number', v: '1' });
    });
    it('puts wording without a language into the main one, and the main one into a form without languages', () => {
        const s = source();
        const plain = book(sheet('survey', 'type | name | label', [['text', 'a', 'A']]));
        const down = pasteClip(plain, clipOf(s, [id(s, 'last')]), end);
        expect(table(down.book)).toEqual(['type | name | label', 'text | a | A', 'text | last | Thank you']);
        expect(down.left).toEqual(['Bangla (bn)']);
        const up = pasteClip(s, clipOf(plain, [id(plain, 'a')]), {
            parent: id(s, 'home'),
            before: id(s, 'other'),
        });
        expect(table(up.book)[3]).toBe('text | a | A');
        expect(up.left).toEqual([]);
        expect(sheetOf(up.book, 'survey')!.columns).toHaveLength(6);
    });
    it('shares a list with the same choices and changes two names over', () => {
        const lists = (a: string, b: string) =>
            book(
                sheet('survey', 'type | name | calculation', [
                    [`select_one ${a}`, 'one'],
                    [`select_multiple ${b}`, 'two'],
                    ['calculate', 'c', `count(instance('${a}')/root/item)`],
                ]),
                sheet('choices', 'list_name | name | label', [
                    [a, 'x', 'X'],
                    [b, 'y', 'Y'],
                ]),
            );
        const from = lists('p', 'q');
        const into = lists('q', 'p');
        const all = outlineOf(from).all.map((item) => item.id);
        const next = pasteClip(into, clipOf(from, all), end).book;
        expect(sheetOf(next, 'choices')).toBe(sheetOf(into, 'choices'));
        expect(table(next).slice(4)).toEqual([
            'select_one q | one_2',
            'select_multiple p | two_2',
            "calculate | c_2 | count(instance('q')/root/item)",
        ]);
    });
    it('gives no list a name with an apostrophe', () => {
        const form = (list: string, code: string) =>
            book(
                sheet('survey', 'type | name | label', [[`select_one ${list}`, 'q', 'Q']]),
                sheet('choices', 'list_name | name | label', [[list, code, 'A']]),
            );
        const paste = (from: Workbook, to: Workbook) => {
            const next = pasteClip(to, clipOf(from, [id(from, 'q')]), end).book;
            expect([...listsOf(next).keys()]).toContain(outlineOf(next).all.at(-1)!.list);
            return outlineOf(next).all.at(-1)!.list;
        };
        expect(paste(form("men's", 'a'), form("men's", 'b'))).toBe('mens');
        expect(paste(form('women', 'a'), form("men's", 'a'))).toBe('women');
    });

    it('shares no list of which it has not compared the wording, and none that is still empty', () => {
        const form = (list: string, language: string, ...rows: string[][]) =>
            book(
                sheet('survey', `type | name | label::${language}`, [[`select_one ${list}`, list, 'Q']]),
                sheet(
                    'choices',
                    `list_name | name | label::${language}`,
                    rows.map((cells) => [list, ...cells]),
                ),
            );
        const pasted = (from: Workbook, into: Workbook) =>
            drawn(pasteClip(into, clipOf(from, [outlineOf(from).all[0]!.id]), end).book).at(-1);
        const mood = form('mood', 'French (fr)', ['1', 'Non'], ['2', 'Oui']);
        const crop = form('crop', 'English (en)', ['1', 'Rice'], ['2', 'Jute']);
        expect(pasted(mood, crop)).toBe('select_one mood mood');
        expect(pasted(form('a', 'French (fr)', [], []), form('b', 'French (fr)', [], []))).toBe(
            'select_one a a',
        );
        expect(pasted(form('a', 'French (fr)', [], []), form('a', 'French (fr)', [], []))).toBe(
            'select_one a_2 a_2',
        );
        const same = form('no_yes', 'French (fr)', ['1', 'Non'], ['2', 'Oui']);
        expect(pasted(mood, same)).toBe('select_one no_yes mood');
        // In one form the copy of a question has the list of the question, whatever is in it.
        for (const own of [form('a', 'French (fr)', [], []), form('a', 'French (fr)', ['1'], ['2'])])
            expect(drawn(duplicateItems(own, [id(own, 'a')]).book)).toEqual([
                'select_one a a',
                'select_one a a_2',
            ]);
    });
    it('A picture for all languages goes to all of that form, but not over one of their own', () => {
        const from = book(
            sheet('survey', 'type | name | label | image | image::Bangla (bn)', [
                ['select_one bird', 'which', 'Which?', 'which.png'],
            ]),
            sheet('choices', 'list_name | name | label | image | image::Bangla (bn)', [
                ['bird', 'doyel', 'Magpie', 'doyel.png'],
                ['bird', 'crow', 'Crow', 'crow.png', 'kak.png'],
            ]),
        );
        const into = book(
            sheet('survey', 'type | name | label::English (en) | label::Bangla (bn)', [
                ['text', 'a', 'A', 'ক'],
            ]),
        );
        const once = pasteClip(into, clipOf(from, [id(from, 'which')]), end).book;
        const files = ['which.png', 'which.png'];
        const pictures = (b: Workbook, role: 'survey' | 'choices', row: number) =>
            ['English (en)', 'Bangla (bn)', null].map((x) => column(b, 'image', x, role)[row]);
        expect(pictures(once, 'survey', 1)).toEqual([...files, '']);
        expect(pictures(once, 'choices', 0)).toEqual(['doyel.png', 'doyel.png', '']);
        expect(pictures(once, 'choices', 1)).toEqual(['crow.png', 'kak.png', '']);

        // Also the first questions of an empty form, when they name their languages.
        const named = book(
            sheet('survey', 'type | name | label::English (en) | image', [['text', 'b', 'B', 'b.png']]),
        );
        const first = pasteClip(book(), clipOf(named, [id(named, 'b')]), end).book;
        expect(table(first)[0]).toBe('type | name | label::English (en) | image::English (en)');
        // In a form whose files name no language a copy is like the rest of it.
        const twice = duplicateItems(named, [id(named, 'b')]).book;
        expect(table(twice)[2]).toBe('text | b_2 | B | b.png');
    });
    it('leaves the numbers of KoboToolbox behind, also those of the choices', () => {
        const kobo = book(
            sheet('survey', 'type | name | label | kuid | $xpath', [['select_one abc', 'q', 'Q', 'k', 'q']]),
            sheet('choices', 'list_name | name | label | kuid | $autovalue', [['abc', 'a', 'A', 'b', 'a']]),
        );
        const next = pasteClip(
            book(sheet('survey', 'type | name | label', [])),
            clipOf(kobo, [id(kobo, 'q')]),
            end,
        ).book;
        expect(table(next)).toEqual(['type | name | label', 'select_one abc | q | Q']);
        expect(table(next, 'choices')).toEqual(['list_name | name | label', 'abc | a | A']);
        // Within the form the list is still the same one.
        const twice = duplicateItems(kobo, [id(kobo, 'q')]).book;
        expect(sheetOf(twice, 'choices')).toBe(sheetOf(kobo, 'choices'));
        const pasted = pasteClip(kobo, clipOf(kobo, [id(kobo, 'q')]), end).book;
        expect(sheetOf(pasted, 'choices')).toBe(sheetOf(kobo, 'choices'));
    });
    it('brings lists of KoboToolbox, those of select_one_external and the end that a group lacks', () => {
        const from = book(
            sheet('survey', 'type | name | kobo--score-choices | choice_filter', [
                ['begin_group', 'g'],
                ['begin_score', 's', 'marks'],
                ['score__row', 'clean'],
                ['end_score'],
                ['select_one_external village', 'v', null, 'd=1'],
            ]),
            sheet('choices', 'list_name | name', [
                ['marks', '1'],
                ['none', '2'],
            ]),
            sheet('external_choices', 'list_name | name | d', [
                ['village', 'a', '1'],
                ['town', 'b', '1'],
            ]),
        );
        const next = pasteClip(
            book(sheet('survey', 'type | name', [])),
            clipOf(from, [id(from, 'g')]),
            end,
        ).book;
        expect(drawn(next)).toEqual(['begin_group g', '. begin_score s', '. select_one_external village v']);
        expect(table(next, 'choices')).toEqual(['list_name | name', 'marks | 1']);
        expect(table(next, 'external_choices')).toEqual(['list_name | name | d', 'village | a | 1']);
    });
    it('leaves formulas and merged cells of the form where they belong', () => {
        const s = source();
        const target = book(
            sheet(
                'survey',
                'type | name | label',
                [
                    ['text', 'a', 'A'],
                    ['text', 'b', { t: 'text', v: 'A', f: '=C2' }],
                ],
                { merged: ['A3:A4'] },
            ),
        );
        const next = pasteClip(target, clipOf(s, [id(s, 'last')]), {
            parent: null,
            before: id(target, 'a'),
        }).book;
        expect(sheetOf(next, 'survey')!.rows[2]!.cells[2]).toEqual({ t: 'text', v: 'A', f: '=C3' });
        expect(sheetOf(next, 'survey')!.merged).toEqual(['A4:A5']);
    });
});

describe('copying as text', () => {
    it('gives a table for a spreadsheet, which is read back as the same questions', () => {
        const s = source();
        const clip = clipOf(s, [id(s, 'home')]);
        const text = clipText(clip);
        expect(text.split('\n').slice(0, 2)).toEqual([
            'type\tname\tlabel::English (en)\tlabel::Bangla (bn)\trelevant\tmy notes',
            'begin_group\thome\tYour home\tআপনার বাড়ি\t\t',
        ]);
        expect(text).toContain('"Which ""one""?\nTell all."');
        const into = book(sheet('survey', 'type | name', []));
        const [direct, read] = [clip, clipFromText(text.replaceAll('\n', '\r\n'))!].map(
            (c) => pasteClip(into, c, end).book,
        );
        expect(table(read!)).toEqual(table(direct!));
        expect(table(read!, 'choices')).toEqual(table(direct!, 'choices'));
        expect(clipFromText(JSON.stringify(clip))).not.toEqual(clip);
        expect(pasteClip(into, JSON.parse(JSON.stringify(clip)), end).book).toEqual(direct);
    });
    it('reads the columns of a spreadsheet under other names and in another order', () => {
        const clip = clipFromText(
            'Caption\tCommand\tRelevance\tmine\nHow old?\tint\t1 = 1\tx\n\n\tnote\t\t',
        )!;
        const form = pasteClip(book(sheet('survey', 'type | name | label', [])), clip, end).book;
        expect(table(form)).toEqual([
            'type | name | label | relevant | mine',
            'int | how_old | How old? | 1 = 1 | x',
            'note',
        ]);
    });
    it('reads rows that were copied without their headers', () => {
        const clip = clipFromText('begin group\tg\tHome\t\ninteger\tage\tHow old?\tyes\nend group\t\t\t')!;
        const form = pasteClip(book(sheet('survey', 'type | name | label', [])), clip, end).book;
        expect(drawn(form)).toEqual(['begin_group g', '. integer age']);
        expect(column(form, 'label')).toEqual(['Home', 'How old?', '']);
    });
    it('makes a question of each line, without the numbers and dots before them', () => {
        const text =
            '1. What is your name?\r\n২।\tআপনার বয়স কত?\n\n • Village\n(c) House 2\n3 cows or more?\n';
        const { book: form, ids } = pasteClip(source(), clipFromText(text)!, end);
        expect(table(form).slice(6)).toEqual(
            [
                'text | what_is_your_name | What is your name?',
                'text | aponar_boyos_kot | আপনার বয়স কত?',
                'text | village | Village',
                'text | house_2 | House 2',
                'text | _3_cows_or_more | 3 cows or more?',
            ].map(composed),
        );
        expect(ids).toHaveLength(5);
    });
    it('gives two equal lines two names', () => {
        const form = pasteClip(
            book(sheet('survey', 'type | name | label', [])),
            clipFromText('Age\nAge')!,
            end,
        ).book;
        expect(column(form, 'name')).toEqual(['age', 'age_2']);
    });
    it.each(['', '  \n\t\n', '1.\n2.', 'list_name\tname\tlabel\nl\ta\tA', 'type\tname\tlabel'])(
        'finds no question in %j',
        (text) => {
            expect(clipFromText(text)).toBeNull();
        },
    );
});

it('does nothing with nothing', () => {
    const form = source();
    const clip = clipOf(form, []);
    expect(pasteClip(form, clip, end)).toEqual({ book: form, ids: [], left: [] });
    expect(clipOf({ schema: 'obhijatra-workbook/1', sheets: [] }, [1]).rows.rows).toEqual([]);
});

it('copies 500 questions quickly', () => {
    const rows = Array.from({ length: 1000 }, (_, i) => [
        'text',
        `q${i}`,
        `Question ${i}`,
        `\${q${i ? i - 1 : 0}} != ''`,
    ]);
    const form = book(sheet('survey', 'type | name | label | relevant', rows));
    const ids = Array.from({ length: 500 }, (_, i) => idAt(form, i));
    const start = performance.now();
    const next = pasteClip(form, clipOf(form, ids), end);
    expect(performance.now() - start).toBeLessThan(1000);
    expect(column(next.book, 'relevant').at(-1)).toBe("${q498_2} != ''");
});
