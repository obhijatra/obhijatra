// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import type { Cell, Problem, Workbook } from '@/converter/types';
import { checkForm } from '@/console/areas/builder/checks';
import { removeChoices } from '@/console/areas/builder/model/choices';
import { spotOf } from '@/console/areas/builder/model/problems';
import { moveItems } from '@/console/areas/builder/model/questions';
import { idOf, sheetOf } from '@/console/areas/builder/model/sheets';
import { book, id, sheet } from './forms';

const HEADERS = 'type | name | label | relevant | calculation | default | disabled';
const form = (rows: Cell[][], ...more: Workbook['sheets']): Workbook =>
    book(
        sheet('survey', HEADERS, rows),
        sheet('choices', 'list_name | name | label', [
            ['yn', 'yes', 'Yes'],
            ['yn', 'no', 'No'],
        ]),
        ...more,
    );
const visit = form([
    ['select_one yn', 'sick', 'Is anybody sick?'],
    ['text', 'who', 'Who?', "${sick} = 'yes'"],
]);
const found = (its: Workbook, known: Problem[] = []) =>
    checkForm(its, known).map(
        ({ severity, code, at, also = [] }) =>
            `${severity} ${code} ${[at!, ...also].map((x) => `${x.sheet} ${x.cell} ${x.column}`).join(', ')}`,
    );

describe('what the form needs besides what the converter finds', () => {
    it('is nothing for a form that works', () => {
        expect(found(visit)).toEqual([]);
        expect(found(book())).toEqual([]);
    });
    it('is a formula that cannot be read, wherever it stands', () => {
        const its = form(
            [
                ['integer', 'x', 'X'],
                ['calculate', 'half', null, null, '${x} / 2'],
                ['calculate', 'more', null, null, '${x} +'],
                ['calculate', 'excel', null, null, '=${x}*2'],
                ['calculate', 'two', null, null, '${x} 15'],
                ['calculate', 'few', null, null, 'if(${x} < 15, 1)'],
                ['calculate', 'sign', null, '$x > 1', '1'],
                ['calculate', 'off', null, null, '${x} +', null, 'yes'],
            ],
            sheet('settings', 'form_title | instance_name', [['Visit', '${x}, ${half}']]),
            sheet('entities', 'list_name | label | create_if', [['people', '${half} ${x}', '${x} >']]),
        );
        expect(found(its)).toEqual([
            'error expression_operator survey E3 calculation',
            'error expression_unreadable survey E4 calculation',
            'error expression_unreadable survey E5 calculation',
            'error values_joined survey E6 calculation',
            'error function_values_missing survey E7 calculation',
            'error reference_broken survey D8 relevant',
            'error values_joined settings B2 instance_name',
            'error values_joined entities B2 label',
            'error expression_unreadable entities C2 create_if',
        ]);
        expect(spotOf(its, checkForm(its, [])[0]!.at)).toMatchObject({
            id: id(its, 'half'),
            key: 'calculation',
        });
    });
    it('is not said again when the converter says so already', () => {
        const its = form([['calculate', 'half', null, null, '1 / 2']]);
        const known = { code: 'expression_operator', args: {}, at: { sheet: 'survey', row: 2, cell: 'E2' } };
        expect(found(its, [{ ...known, severity: 'error' }])).toEqual([]);
        expect(found(its, [{ ...known, severity: 'warning' }])).toHaveLength(1);
        // On these it has the last word.
        expect(found(form([['text', 'a', 'A', "${gone} = 'x' and foo()"]]))).toEqual([]);
        expect(found(form([['text', 'a', 'A', 'b = 1']]))).toEqual([]);
    });
    it('is a condition or a start value whose choice was deleted, once with all its places', () => {
        const more = form([
            ...sheetOf(visit, 'survey')!.rows.map((row) => row.cells),
            ['text', 'where', 'Where?', "${sick} = 'yes' and ${who} != ''"],
            ['select_one yn', 'again', 'Again?', null, null, 'yes'],
        ]);
        const yes = idOf(sheetOf(more, 'choices')!.rows[0]!);
        expect(found(more)).toEqual([]);
        expect(found(removeChoices(more, [yes]))).toEqual([
            'warning choice_gone survey D3 relevant, survey D4 relevant',
            'warning choice_gone survey F5 default',
        ]);
    });
    it('is a question that was moved behind the one that depends on it', () => {
        const moved = moveItems(visit, [id(visit, 'who')], { parent: null, before: id(visit, 'sick') });
        expect(checkForm(moved, [])).toMatchObject([
            { severity: 'warning', code: 'later', args: { name: 'sick' }, at: { sheet: 'survey', row: 2 } },
        ]);
    });
    it('is no repeat that goes on as long as the last answer says so', () => {
        const again = (times: string) =>
            book(
                sheet('survey', 'type | name | label | repeat_count', [
                    ['begin repeat', 'plant', 'Plant', times],
                    ['text', 'species', 'Which plant?'],
                    ['select_one yn', 'more', 'Is there another plant?'],
                    ['end repeat'],
                ]),
                sheetOf(visit, 'choices')!,
            );
        const seen = 'count(${plant})';
        const last = `indexed-repeat(\${more}, \${plant}, ${seen})`;
        expect(found(again(`if(${seen} = 0 or ${last} = 'yes', ${seen} + 1, ${seen})`))).toEqual([]);
        expect(found(again('count-non-empty(${species}) + 1'))).toEqual([]);
        // These never begin, the second one only in the browser.
        expect(found(again('${more}'))).toEqual(['error inside survey D2 repeat_count']);
        expect(found(again('count-non-empty(${species})'))).toEqual([
            'warning never_begins survey D2 repeat_count',
        ]);
    });
    it('is a formula for all answers of a repeat that no phone can work out', () => {
        const total = (formula: string) =>
            form([
                ['begin_repeat', 'item', 'Item'],
                ['integer', 'n', 'How many?'],
                ['integer', 'price', 'Price'],
                ['end_repeat'],
                ['calculate', 'total', null, null, formula],
                ['integer', 'age', 'How old are you?'],
            ]);
        expect(found(total('sum(${n} * ${price})'))).toEqual([
            'error answers_calculated survey E6 calculation',
        ]);
        expect(found(total('count(${n} > 2)'))).toEqual(['error answers_compared survey E6 calculation']);
        expect(found(total('max(${n}, 0)'))).toEqual(['warning other_repeat survey E6 calculation']);
        expect(found(total('count(${n}[. > 2]) + max(${n})'))).toEqual([]);
        expect(found(total('indexed-repeat(${n}, ${item}, 1)'))).toEqual([]);
        expect(found(total('indexed-repeat(${age}, ${item}, 1)'))).toEqual([
            'error not_in_repeat survey E6 calculation',
        ]);
    });
    it('is a name in square brackets inside another repeat', () => {
        const costly = (formula: string) =>
            form([
                ['begin_repeat', 'member', 'Member'],
                ['begin_repeat', 'illness', 'Illness'],
                ['integer', 'cost', 'What did it cost?'],
                ['end_repeat'],
                ['calculate', 'costly', null, null, formula],
                ['end_repeat'],
            ]);
        expect(found(costly('count(${illness}[${cost} > 5])'))).toEqual([
            'warning brackets_in_repeat survey E6 calculation',
        ]);
        expect(found(costly('count(${illness}[cost > 5])'))).toEqual([]);
    });
    it('is one answer that a formula in the same repeat compares with itself', () => {
        const twice = (formula: string) =>
            form([
                ['begin_repeat', 'member', 'Member'],
                ['text', 'named', 'Name'],
                ['calculate', 'twice', null, null, formula],
                ['end_repeat'],
            ]);
        expect(found(twice('count(${named}[. = ${named}])'))).toEqual([
            'warning brackets_with_itself survey E4 calculation',
        ]);
        expect(found(twice('string-length(${named}[. = ${named}])'))).toEqual([
            'warning brackets_with_itself_unclear survey E4 calculation',
        ]);
        expect(found(twice('count(${member}[named = current()/../named])'))).toEqual([]);
    });
    it('is a number that is looked for among choices', () => {
        const only = (relevant: string) =>
            book(
                sheet('survey', 'type | name | label | relevant', [
                    ['select_multiple yn', 'crops', 'Which crops?'],
                    ['integer', 'n', 'How many?'],
                    ['note', 'thanks', 'Thank you', relevant],
                ]),
                sheet('choices', 'list_name | name | label', [['yn', '1', 'Rice']]),
            );
        expect(found(only("selected(${crops}, '1')"))).toEqual([]);
        expect(found(only('selected(${crops}, 1)'))).toEqual(['error selected_number survey D4 relevant']);
        expect(found(only('selected(${crops}, ${n})'))).toEqual([
            'warning selected_number_answer survey D4 relevant',
        ]);
    });
    it('is no total at the end that the form works out by itself', () => {
        const total = (trigger: string | null) =>
            book(
                sheet('survey', 'type | name | label | relevant | calculation | trigger', [
                    ['integer', 'price', 'Price'],
                    ['note', 'much', 'That is a lot', '${total} > 500'],
                    ['integer', 'total', 'Total', null, '${price} * 2', trigger],
                ]),
            );
        expect(found(total(null))).toEqual([]);
        expect(found(total('${price}'))).toEqual(['warning later survey D3 relevant']);
    });
    it('is found quickly in a long form', () => {
        const rows = Array.from({ length: 1000 }, (_, i): Cell[] => [
            i % 2 ? 'text' : 'select_one yn',
            `q${i}`,
            `Question ${i}`,
            i > 2 ? `\${q${i - (i % 2) - 2}} = 'yes' and string-length(\${q${i - (i % 2) - 1}}) > 2` : null,
        ]);
        const start = performance.now();
        expect(found(form(rows))).toEqual([]);
        // A tenth of a second on a busy machine.
        expect(performance.now() - start).toBeLessThan(1500);
    });
});
