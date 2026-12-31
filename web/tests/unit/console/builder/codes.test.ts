// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { changeCode, listsOf } from '@/console/areas/builder/model/choices';
import { sheetOf, valueOf } from '@/console/areas/builder/model/sheets';
import type { Cell, Workbook } from '@/converter/types';
import { book, column, id, sheet } from './forms';

// Another code for a choice goes to all places that mean this choice, and to none that mean something else. What
// can do neither is named: that is what is `left`.

const HEADERS = 'type | name | label | relevant | constraint | default | calculation | choice_filter';
type Row = Partial<Record<string, string>>;
const row = (type: string, name: string, more: Row = {}): Cell[] =>
    HEADERS.split(' | ').map((key) => ({ type, name, label: name, ...more })[key] ?? null);

/** ${a} asks l, ${many} several of l, ${b} asks m, ${text} is a text. l has x and y, m has x and z. */
const form = (...rows: Cell[][]) =>
    book(
        sheet('survey', HEADERS, [
            row('select_one l', 'a'),
            row('select_multiple l', 'many'),
            row('select_one m', 'b'),
            row('text', 'text'),
            ...rows,
        ]),
        sheet('choices', 'list_name | name | label | grp', [
            ['l', 'x', 'X', 'g'],
            ['l', 'y', 'Y', 'h'],
            ['m', 'x', 'X', 'g'],
            ['m', 'z', 'Z', 'x'],
            ['places', 'here', 'Here', 'x'],
            ['places', 'there', 'There', 'x y'],
        ]),
    );
const choice = (from: Workbook, list: string, code: string) =>
    listsOf(from)
        .get(list)!
        .choices.find((x) => x.name === code)!.id;

/** The form after the code x of the list l became another one, and the names of what is left with "x". */
function changed(from: Workbook, to = 'xx', list = 'l', code = 'x') {
    const { book: next, left } = changeCode(from, choice(from, list, code), to);
    const survey = sheetOf(next, 'survey')!;
    const byNumber = new Map(survey.rows.map((its) => [id(next, valueOf(survey, its, 'name')), its]));
    const names = left.spots.map((spot) => `${valueOf(survey, byNumber.get(spot.id!), 'name')}: ${spot.key}`);
    return { next, left: names };
}
/** A condition about ${n} and ${before}, which ask the same list of numbers, and ${typed}, a number that people type. */
const numbers = (relevant: string) =>
    book(
        sheet('survey', HEADERS, [
            row('select_one n', 'n'),
            row('select_one n', 'before'),
            row('integer', 'typed'),
            row('text', 'why', { relevant }),
        ]),
        sheet(
            'choices',
            'list_name | name',
            ['1', '2', '3', '30', 'a-1'].map((code) => ['n', code]),
        ),
    );
/** The same for one condition. */
function rule(text: string, to?: string) {
    const { next, left } = changed(form(row('text', 'why', { relevant: text })), to);
    return [column(next, 'relevant').at(-1), left.length ? 'named' : ''];
}

describe('another code for a choice', () => {
    it('leaves alone what a calculation looks up in a column of the list', () => {
        const look = "instance('district')/root/item[name = ${district}]/division";
        const start = book(
            sheet('survey', HEADERS, [
                row('select_one district', 'district'),
                row('calculate', 'division', { calculation: look }),
                row('text', 'why', { relevant: "${division} = 'dhaka'" }),
            ]),
            sheet('choices', 'list_name | name | label | division', [
                ['district', 'dhaka', 'Dhaka', 'dhaka'],
                ['district', 'gazipur', 'Gazipur', 'dhaka'],
                ['district', 'khulna', 'Khulna', 'khulna'],
            ]),
        );
        const { next, left } = changed(start, 'dhk', 'district', 'dhaka');
        expect(column(next, 'relevant')[2]).toBe("${division} = 'dhaka'");
        expect(column(next, 'division', undefined, 'choices')).toEqual(['dhaka', 'dhaka', 'khulna']);
        expect(left).toEqual([]);
        // The same words follow where the column has the codes of the list.
        const own = "instance('district')/root/item[name = ${district}]/name";
        const names = book(
            sheet('survey', HEADERS, [
                row('select_one district', 'district'),
                row('calculate', 'division', { calculation: own }),
                row('text', 'why', { relevant: "${division} = 'dhaka'" }),
            ]),
            sheetOf(start, 'choices')!,
        );
        const other = changed(names, 'dhk', 'district', 'dhaka');
        expect(column(other.next, 'relevant')[2]).toBe("${division} = 'dhk'");
        expect(other.left).toEqual([]);
    });

    it('leaves alone the rules about a question that only looks something up in the list', () => {
        const start = form(
            row('select_one m', 'second', {
                choice_filter: "grp = instance('l')/root/item[name = ${a}]/grp",
            }),
            row('text', 'why', { relevant: "${second} = 'x'" }),
        );
        const { next, left } = changed(start);
        expect(column(next, 'relevant').at(-1)).toBe("${second} = 'x'");
        expect(left).toEqual([]);
    });

    it.each([
        // Through what gives an answer as it is.
        ["string(${a}) = 'x'", "string(${a}) = 'xx'"],
        ["coalesce(${a}, '') = 'x' and ${a} != 'x'", "coalesce(${a}, '') = 'xx' and ${a} != 'xx'"],
        ["coalesce(${a}, 'x') = 'x'", "coalesce(${a}, 'xx') = 'xx'"],
        ["selected-at(${many}, 0) = 'x'", "selected-at(${many}, 0) = 'xx'"],
        ["if(${b} = 'x', ${a}, '') = 'x'", "if(${b} = 'x', ${a}, '') = 'xx'"],
        ["(${a}) = ('x')", "(${a}) = ('xx')"],
        ["selected(${many}, 'x')", "selected(${many}, 'xx')"],
        ["selected('x z', ${a})", "selected('xx z', ${a})"],
        ["${many} = 'y x'", "${many} = 'y xx'"],
        ["jr:choice-name('x', '${a}') = 'x'", "jr:choice-name('xx', '${a}') = 'x'"],
        ["choice-label(${a}, 'x') = 'x'", "choice-label(${a}, 'xx') = 'x'"],
        ["item-present(' ', ${many}, 'x')", "item-present(' ', ${many}, 'xx')"],
        ["count(instance('l')/root/item[name = 'x']) = 1", "count(instance('l')/root/item[name = 'xx']) = 1"],
        ["${last-saved#a} = 'x'", "${last-saved#a} = 'xx'"],
        // About something else.
        ["${b} = 'x'", null],
        ["${text} = 'x' and ${a} = 'y'", null],
        ["string(${b}) = 'x' or ${a} = 'y'", null],
        ["count(instance('m')/root/item[name != 'x']) = 1 or ${a} = 'y'", null],
        ["instance('m')/root/item[name = 'x']/grp = 'g' and ${a} = 'y'", null],
        ["instance('l')/root/item[name = ${a}]/grp = 'x'", null],
        ["if(${a} = 'y', 'x', 'z') = 'x'", null],
        ["concat(${b}, 'x') = 'x' and ${a} = 'y'", null],
        ["string-length(${a}) > 0 and ${text} != 'x'", null],
        ["contains(${text}, 'x') and ${a} = 'y'", null],
    ])('%s follows, or stays because it means something else', (before, after) => {
        expect(rule(before)).toEqual([after ?? before, '']);
    });

    it.each([
        // The answer is only a part of what is compared.
        "concat(${a}, '-', ${b}) = 'x-z'",
        "regex(${a}, '^x$')",
        // The code of two lists, or of a list and of something else.
        "if(${text} = '', ${a}, ${b}) = 'x'",
        "coalesce(${text}, ${a}) = 'x'",
        '${a} = ${b}',
        // Looked up in a file that has the codes too.
        "pulldata('prices', 'price', 'crop', ${a}) > 5",
        "instance('prices')/root/item[crop = ${a}]/price > 5",
    ])('%s is named, because it cannot follow', (text) => {
        expect(rule(text)).toEqual([text, 'named']);
    });

    it('is no reason to name a comparison that comes out as before', () => {
        expect(rule("contains(${many}, 'x')", 'x2')).toEqual(["contains(${many}, 'x')", '']);
        expect(rule("contains(${many}, 'x')", 'q')).toEqual(["contains(${many}, 'x')", 'named']);
        const start = (relevant: string) =>
            book(
                sheet('survey', HEADERS, [row('select_one n', 'n'), row('text', 'why', { relevant })]),
                sheet('choices', 'list_name | name', [
                    ['n', '1'],
                    ['n', '4'],
                    ['n', '-99'],
                ]),
            );
        const after = (text: string, code: string, to: string) => {
            const { next, left } = changed(start(text), to, 'n', code);
            return [column(next, 'relevant')[1], left.length ? 'named' : ''];
        };
        expect(after('${n} >= 3', '4', '5')).toEqual(['${n} >= 3', '']);
        expect(after('${n} >= 3', '4', '2')).toEqual(['${n} >= 3', 'named']);
        // Numbers, with and without quotes.
        expect(after('${n} = -99', '-99', '-88')).toEqual(['${n} = -88', '']);
        expect(after('${n} = -99', '-99', 'none')).toEqual(["${n} = 'none'", '']);
        expect(after("${n} != 4 or ${n} = '4'", '4', '04')).toEqual(["${n} != '04' or ${n} = '04'", '']);
    });

    it.each([
        // Phones take a number there only as a text.
        ['selected(${n}, 1)', "selected(${n}, '5')"],
        ['selected(${n}, (1)) or ${n} = 1', "selected(${n}, ('5')) or ${n} = 5"],
        ['selected(${n}, if(${n} = 1, 1, 2))', "selected(${n}, if(${n} = 5, '5', 2))"],
        ["item-present(' ', ${n}, 1)", "item-present(' ', ${n}, '5')"],
    ])('%s has the number in quotes afterwards', (before, after) => {
        const { next, left } = changed(numbers(before), '5', 'n', '1');
        expect([column(next, 'relevant').at(-1), left]).toEqual([after, []]);
    });

    it.each([
        // The list of ${b} has z.
        ["coalesce(${b}, ${a}) = 'y'", 'z', 'named'],
        ["coalesce(${b}, ${a}) = 'x'", 'z', ''],
        ['${a} = ${b}', 'z', 'named'],
        ['selected(${many}, ${b})', 'z', 'named'],
        ["instance('m')/root/item[name = ${a}]/label = 'Z'", 'z', 'named'],
        ['${a} = ${b}', 'q', ''],
        // The rule itself has the new code, for a choice that was not there.
        ["${a} = 'z'", 'z', 'named'],
        ["selected('x z', ${a})", 'z', 'named'],
        ["${a} = 'z'", 'q', ''],
        ["${b} = 'z' or ${text} = 'z'", 'z', ''],
    ])('%s when y becomes %s, which may stand there already', (text, to, named) => {
        const { next, left } = changed(form(row('text', 'why', { relevant: text })), to, 'l', 'y');
        expect([column(next, 'relevant').at(-1), left.length ? 'named' : '']).toEqual([text, named]);
    });

    it('is named where it becomes the same as another fixed value', () => {
        const text = "if(${b} = 'z', 'q', ${a}) = 'x'";
        expect(rule(text, 'q')).toEqual(["if(${b} = 'z', 'q', ${a}) = 'q'", 'named']);
        expect(rule(text, 'xx')).toEqual(["if(${b} = 'z', 'q', ${a}) = 'xx'", '']);
    });

    it('is named where a column that follows has the new code already', () => {
        const start = form(
            row('select_one m', 'second', { choice_filter: 'grp = ${a}' }),
            row('text', 'why', { relevant: "count(instance('m')/root/item[grp = 'x']) = 1" }),
        );
        const { next, left } = changed(start, 'g');
        expect(column(next, 'grp', undefined, 'choices').slice(2, 4)).toEqual(['g', 'g']);
        expect(column(next, 'relevant').at(-1)).toBe("count(instance('m')/root/item[grp = 'g']) = 1");
        expect(left).toEqual(['second: choice_filter', 'why: relevant']);
    });

    it('is named where a filter compares it with a list that has the new code', () => {
        const start = form(
            row('select_one m', 'second', { choice_filter: 'name != ${a}' }),
            row('select_one l', 'third', { choice_filter: 'name != ${a}' }),
        );
        expect(changed(start, 'z', 'l', 'y').left).toEqual(['second: choice_filter']);
        expect(changed(start, 'yy', 'l', 'y').left).toEqual([]);
    });

    it.each([
        // By its size, with a number between the two, or one that nobody knows.
        ['${n} < ${before}', '3', '0', 'named'],
        ['${n} < ${before}', '3', '4', ''],
        ['${n} < ${before}', '1', '2.5', 'named'],
        ['${n} > ${typed}', '3', '4', 'named'],
        ['${n} >= ${typed}', '3', '03', ''],
        ['count-selected(${n}) >= ${n}', '3', '4', 'named'],
        ['${typed} > 2', '3', '4', ''],
        // By a piece of it.
        ["substr(${n}, 0, 1) = '3'", '30', '40', 'named'],
        ["substr(${n}, 0, 1) = '3'", '30', '35', ''],
        ["substr(${n}, -1) = '0'", '30', '40', ''],
        ['substr(${n}, 0, ${typed}) = 3', '30', '40', 'named'],
        ['substr(${n}, 0, 1) = ${before}', '30', '40', 'named'],
        ['substr(${n}, 0, 1) = ${typed}', '30', '40', 'named'],
        ["substring-before(${n}, '-') = 'a'", 'a-1', 'b-1', 'named'],
        // Nothing is left of it then, which is the same as no answer.
        ["substring-before(${n}, '-') = ${before}", 'a-1', 'b1', 'named'],
        ["substring-before(${n}, '-') = ${before}", 'a-1', 'b-1', ''],
        ["substring-after(${n}, '-') = '1'", 'a-1', 'b-1', ''],
        ["translate(${n}, 'a', 'c') = 'c-1'", 'a-1', 'b-1', 'named'],
        ["translate(${n}, 'a', 'c') = 'c-1'", 'a-1', 'c-1', ''],
        // By how long it is.
        ['string-length(${n}) = 2', '30', '300', 'named'],
        ['string-length(${n}) = 2', '30', '40', ''],
        ['string-length(${n}) > 0', '30', '300', ''],
        ['string-length(${n}) = string-length(${before})', '30', '300', 'named'],
        ['string-length(${n}) = string-length(${before})', '30', '40', ''],
        ['string-length(${typed}) = 2', '30', '300', ''],
    ])('%s when %s becomes %s', (text, from, to, named) => {
        const { next, left } = changed(numbers(text), to, 'n', from);
        expect([column(next, 'relevant').at(-1), left.length ? 'named' : '']).toEqual([text, named]);
    });

    it('is named where a piece of it is looked up in another list', () => {
        const left = (filter: string, to: string) => {
            const start = book(
                sheet('survey', HEADERS, [
                    row('select_one upazila', 'upazila'),
                    row('calculate', 'piece', { calculation: 'substr(${upazila}, 0, 2)' }),
                    row('select_one district', 'district', { choice_filter: filter }),
                ]),
                sheet('choices', 'list_name | name', [
                    ['upazila', '3012'],
                    ['upazila', '4010'],
                    ['district', '30'],
                    ['district', '40'],
                ]),
            );
            return changed(start, to, 'upazila', '3012').left;
        };
        for (const filter of ['name = substr(${upazila}, 0, 2)', 'name = ${piece}']) {
            expect(left(filter, '4030')).toEqual(['district: choice_filter']);
            expect(left(filter, '3099')).toEqual([]);
        }
    });

    it('is named where several answers or a cell with several codes are as long as the new code says', () => {
        const left = (filter: string, to: string) =>
            changed(form(row('select_one places', 'where', { choice_filter: filter })), to, 'l', 'y').left;
        // One of the places has "x y".
        for (const answer of ['${a}', '${many}']) {
            expect(left(`string-length(grp) = ${answer}`, '3')).toEqual(['where: choice_filter']);
            expect(left(`string-length(grp) = ${answer}`, '4')).toEqual([]);
        }
        expect(left('string-length(${many}) = ${a}', '3')).toEqual(['where: choice_filter']);
    });

    it('goes into the columns that have the codes of the list, and into what is compared with these', () => {
        const start = (filter: string, more: Row = {}) =>
            form(row('select_one places', 'where', { choice_filter: filter, ...more }));
        const cells = (from: Workbook) => column(from, 'grp', undefined, 'choices').slice(-2);
        const one = changed(start("grp = ${a} or grp = 'x'"));
        expect(cells(one.next)).toEqual(['xx', 'x y']);
        expect(column(one.next, 'choice_filter').at(-1)).toBe("grp = ${a} or grp = 'xx'");
        const several = changed(start('selected(grp, ${a})'));
        expect(cells(several.next)).toEqual(['xx', 'xx y']);
        expect([one.left, several.left]).toEqual([[], []]);
        // Not where the same column has the codes of another list too.
        const both = changed(start('grp = ${a} or grp = ${b}'));
        expect(cells(both.next)).toEqual(['x', 'x y']);
        expect(both.left).toEqual(['where: choice_filter']);
    });

    it('is named where a filter compares the codes of two lists', () => {
        const start = form(
            row('select_one m', 'second', { choice_filter: 'name = ${a}' }),
            row('select_one m', 'third', { choice_filter: 'not(selected(${many}, name))' }),
            row('select_one l', 'fourth', { choice_filter: 'name != ${a}' }),
            row('select_one_from_file villages.csv', 'fifth', { choice_filter: 'district = ${a}' }),
        );
        expect(changed(start).left).toEqual([
            'second: choice_filter',
            'third: choice_filter',
            'fifth: choice_filter',
        ]);
        // The other list never had this code.
        expect(changed(start, 'yy', 'l', 'y').left).toEqual(['fifth: choice_filter']);
    });

    it('goes into what a question with this list is given', () => {
        const start = form(
            row('select_one l', 'given', { calculation: "if(${text} = 'x', 'x', 'y')" }),
            row('select_multiple l', 'begins', { default: 'y x' }),
            row('select_one m', 'other', { default: 'x' }),
            row('text', 'words', { default: 'x', calculation: "if(${a} = 'y', 'x', '')" }),
        );
        const { next, left } = changed(start);
        expect(column(next, 'calculation').slice(-4)).toEqual([
            "if(${text} = 'x', 'xx', 'y')",
            '',
            '',
            "if(${a} = 'y', 'x', '')",
        ]);
        expect(column(next, 'default').slice(-3)).toEqual(['y xx', 'x', 'x']);
        expect(left).toEqual([]);
    });

    it('reaches a rule through a calculation that passes the answer on', () => {
        const start = (calculation: string) =>
            form(row('calculate', 'c', { calculation }), row('text', 'why', { relevant: "${c} = 'x'" }));
        const after = (calculation: string) => {
            const { next, left } = changed(start(calculation));
            return [column(next, 'relevant').at(-1), left];
        };
        expect(after("coalesce(${a}, '')")).toEqual(["${c} = 'xx'", []]);
        expect(after("if(${a} = 'y', 'x', '')")).toEqual(["${c} = 'x'", []]);
        // Either the answer or a text of its own.
        expect(after("if(${b} = 'z', ${a}, 'x')")).toEqual(["${c} = 'x'", ['why: relevant']]);
        // Round in circles.
        expect(after('coalesce(${c}, ${a})')).toEqual(["${c} = 'xx'", []]);
    });

    it('takes no time in a form that puts a text together step by step', () => {
        // Each step asks twice for the one before it. Twenty of them once took fifteen seconds.
        const crops = Array.from({ length: 40 }, (_, i) => `k${i}`);
        const steps = crops.map((code, i) => {
            const before = i ? `\${c${i - 1}}` : "''";
            const calculation = `if(selected(\${crops}, '${code}'), concat(${before}, ' ', '${code}'), ${before})`;
            return row('calculate', `c${i}`, { calculation });
        });
        const start = (rows: Cell[][]) =>
            book(
                sheet('survey', HEADERS, [
                    row('select_multiple crop', 'crops'),
                    ...rows,
                    row('text', 'why', { relevant: "${c39} != '' and selected(${crops}, 'k0')" }),
                ]),
                sheet(
                    'choices',
                    'list_name | name',
                    crops.map((code) => ['crop', code]),
                ),
            );
        const began = performance.now();
        // Also the other way round, where each is asked for before it is known, and in a circle.
        const circle = row('calculate', 'c0', { calculation: 'concat(${c39}, ${c39}, ${c38}, ${c38})' });
        for (const rows of [steps, steps.toReversed(), [circle, ...steps.slice(1)]]) {
            const { next, left } = changed(start(rows), 'rice', 'crop', 'k0');
            expect(column(next, 'relevant').at(-1)).toBe("${c39} != '' and selected(${crops}, 'rice')");
            expect(left).toEqual([]);
        }
        expect(performance.now() - began).toBeLessThan(2000);
    });

    it('knows choices that come from the answers to each other', () => {
        const start = form(
            row('select_one ${d}', 'c'),
            row('select_one ${c}', 'd', { relevant: "${c} = 'x'" }),
        );
        expect(changed(start).left).toEqual([]);
    });

    it('is written with straight quotes, as the converter reads it', () => {
        expect(rule("${a} = 'x'", 'it’s')).toEqual(['${a} = "it\'s"', '']);
        expect(rule("${a} = 'x'", '‘q’')).toEqual(['${a} = "\'q\'"', '']);
        expect(rule('${a} = ‘x’ or ${a} = “x”', 'z')).toEqual(['${a} = \'z\' or ${a} = "z"', '']);
        // The old one can have a curly one in the list, and a straight one in the rule.
        const start = book(
            sheet('survey', HEADERS, [
                row('select_one n', 'n'),
                row('text', 'why', { relevant: '${n} = "it\'s"' }),
            ]),
            sheet('choices', 'list_name | name', [['n', 'it’s']]),
        );
        expect(column(changed(start, 'its', 'n', 'it’s').next, 'relevant')[1]).toBe('${n} = "its"');
    });

    it('with both kinds of quotes is written with concat(), and found again', () => {
        const start = form(
            row('text', 'why', { relevant: '${a} = \'x\' and selected(${many}, "x")' }),
            row('select_one l', 'again', { choice_filter: "name != 'x'" }),
        );
        const { next, left } = changed(start, '5\'6"');
        const both = "concat('5', \"'\", '6\"')";
        expect(column(next, 'relevant').at(-2)).toBe(`\${a} = ${both} and selected(\${many}, ${both})`);
        expect(column(next, 'choice_filter').at(-1)).toBe(`name != ${both}`);
        expect(left).toEqual([]);
        const back = changed(next, 'x', 'l', '5\'6"');
        expect(column(back.next, 'relevant').at(-2)).toBe("${a} = 'x' and selected(${many}, 'x')");
    });

    it('is named in a formula that nobody can read', () => {
        expect(rule("${a} == 'x'")).toEqual(["${a} == 'x'", 'named']);
        expect(rule("${b} == 'x'")).toEqual(["${b} == 'x'", '']);
    });

    it('goes into the rules of the blocks of KoboToolbox', () => {
        const start = book(
            sheet('survey', 'type | name | relevant | kobo--score-choices', [
                ['begin_score', 'block', null, 'l'],
                ['score__row', 'first'],
                ['score__row', 'second'],
                ['end_score'],
                ['text', 'why', "${first} = 'x'"],
            ]),
            sheet('choices', 'list_name | name', [
                ['l', 'x'],
                ['l', 'y'],
            ]),
        );
        const { book: next, left } = changeCode(start, choice(start, 'l', 'x'), 'xx');
        expect(column(next, 'relevant')[4]).toBe("${first} = 'xx'");
        expect(left.spots).toEqual([]);
    });
});
