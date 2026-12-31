// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { checkFormula, offers } from '@/console/areas/builder/model/formulas';
import { book, id, sheet } from './forms';

// What formulas can do with the answers in a repeat. Each of these was put into a form and tried in JavaRosa 7.0.0,
// which collection apps are built on: with one entry of the repeat and with two.

const form = (count = '') =>
    book(
        sheet('survey', 'type | name | label | repeat_count | calculation | default', [
            ['integer', 'first', 'First'],
            ['begin_repeat', 'item', 'Item', count],
            ['integer', 'quantity', 'Quantity'],
            ['decimal', 'price', 'Price'],
            ['text', 'mname', 'Name'],
            ['integer', 'given', 'Given', null, null, '2'],
            ['calculate', 'amount', null, null, '${quantity} * ${price}'],
            ['select_one yn', 'more', 'More?'],
            ['end_repeat'],
            ['calculate', 'total'],
            ['calculate', 'wanted', null, null, 'sum(${quantity})'],
        ]),
        sheet('choices', 'list_name | name | label', [['yn', 'yes', 'Yes']]),
    );
const check = (text: string, of = 'total', column = 'calculation', whole = form()) => {
    const problem = checkFormula(text, whole, id(whole, of), column);
    if (!problem) return null;
    const { code, name, example, warning } = problem;
    return [warning ? 'warning' : 'mistake', code, name, example].filter(Boolean).join(' ');
};

describe('the answers in a repeat', () => {
    it.each([
        'sum(${quantity})',
        'sum((${quantity}))',
        'sum(${quantity}[. > 3])',
        'sum(${quantity}[${price} > 3])',
        'sum(if(${first} > 0, ${quantity}, ${price}))',
        'count(${item})',
        'count(${item}[${price} > ${first}])',
        'count-non-empty(${mname}) + 1',
        'max(${price}) - min(${price})',
        'concat(${mname})',
        "join(', ', ${mname})",
        "concat('Names: ', join(', ', ${mname}))",
        "join(', ', randomize(${mname}))",
        'max(max(${price}), 0)',
        'max(if(${first} > 0, ${price}, 0))',
        'indexed-repeat(${price}, ${item}, 2)',
        'indexed-repeat(${price}, ${item}, count(${item}))',
        'sum(${item}/quantity)',
        '${item}[position() = 1]/quantity',
        'position(${item})',
        'distance(${mname})',
        'checklist(1, 2, ${quantity})',
        'weighted-checklist(1, 20, ${quantity}, ${price})',
        'sum-if(${price}, ${quantity} > 1)',
        "count(instance('yn')/root/item[selected(join(' ', ${more}), name)])",
        "sum(instance('yn')/root/item/name)",
        'sum(${first})',
    ])('are taken together by %s', (text) => {
        expect(check(text)).toBeNull();
    });

    it.each([
        ['max(${quantity} * ${price})', 'quantity max(${quantity})'],
        ['max(${quantity}, 0)', 'quantity max(${quantity})'],
        ['min(0, ${price})', 'price min(${price})'],
        ["concat('Names: ', ${mname})", "mname join(', ', ${mname})"],
        ["concat(${quantity}, ' pieces')", "quantity join(', ', ${quantity})"],
        ["join(', ', ${mname}, ${first})", "mname join(', ', ${mname})"],
        ['${quantity} + 1', 'quantity sum(${quantity})'],
        ['indexed-repeat(${price}, ${item}, ${quantity})', 'quantity sum(${quantity})'],
        ['randomize(${mname})', "mname join(', ', ${mname})"],
        ['${item} > 1', 'item count(${item})'],
        ['string(${item})', 'item count(${item})'],
        ['${item}/quantity > 1', 'quantity sum(${quantity})'],
        ['weighted-checklist(1, 20, ${quantity}, 2)', 'quantity sum(${quantity})'],
        ["count(instance('yn')/root/item[name = ${more}])", "more join(', ', ${more})"],
        ["max(if(${more} = 'yes', ${first}, 2))", "more join(', ', ${more})"],
    ])('are not one answer in %s', (text, said) => {
        expect(check(text)).toBe(`warning other_repeat ${said}`);
        // In the repeat itself it is the one of the same entry.
        expect(check(text, 'amount')).toBeNull();
    });

    it.each([
        ['sum(${quantity} * ${price})', 'answers_calculated sum sum(${amount})'],
        ['sum(${quantity} + 1)', 'answers_calculated sum sum(${amount})'],
        ['sum(-${quantity})', 'answers_calculated sum sum(${amount})'],
        ['sum(coalesce(${quantity}, 0))', 'answers_calculated sum sum(${amount})'],
        ['sum(if(${first} > 0, ${quantity}, 0))', 'answers_calculated sum sum(${amount})'],
        [
            '1 + count-non-empty(number(${mname}))',
            'answers_calculated count-non-empty count-non-empty(${amount})',
        ],
        ['count(5)', 'answers_calculated count count(${amount})'],
        ['position(${item} + 1)', 'answers_calculated position position(..)'],
        ['count(${quantity} > 2)', 'answers_compared count count(${quantity}[. > 2])'],
        ["count((${mname} != 'x'))", "answers_compared count count(${mname}[. != 'x'])"],
        ['sum(2 < ${quantity})', 'answers_compared sum count(${quantity}[. > 2])'],
        ['count(${quantity} > ${price})', 'answers_calculated count count(${amount})'],
    ])('cannot be worked out on the way in %s', (text, said) => {
        expect(check(text)).toBe(`mistake ${said}`);
        // Not with single answers either: the form does not open.
        expect(check(text, 'amount')).toBe(`mistake ${said}`);
    });

    it('is a mistake of a name first', () => {
        expect(check('sum(${quantityy} * 2)')).toBe('mistake reference_unknown quantityy');
    });
});

// Trees within the plots of a farm, and its cows. Tried in the same way, with two entries of each repeat.
const farm = book(
    sheet('survey', 'type | name | label | calculation', [
        ['integer', 'first', 'First'],
        ['text', 'looked', 'Looked for'],
        ['select_multiple crops', 'crops', 'Crops'],
        ['begin_repeat', 'plot', 'Plot'],
        ['calculate', 'line', null, 'position(..)'],
        ['integer', 'size', 'Size'],
        ['text', 'owner', 'Owner'],
        ['begin_group', 'soil', 'Soil'],
        ['integer', 'depth', 'Depth'],
        ['end_group'],
        ['begin_repeat', 'tree', 'Tree'],
        ['integer', 'fruit', 'Fruit'],
        ['end_repeat'],
        ['calculate', 'plot_total'],
        ['end_repeat'],
        ['begin_repeat', 'cow', 'Cow'],
        ['integer', 'milk', 'Milk'],
        ['end_repeat'],
        ['calculate', 'total'],
    ]),
    sheet('choices', 'list_name | name | label', [
        ['crops', '1', 'Rice'],
        ['crops', '2', 'Jute'],
    ]),
);
const onFarm = (text: string, of = 'total') => check(text, of, 'calculation', farm);

describe('the answers in square brackets', () => {
    it.each([
        // Another repeat, and one within.
        ['count(${plot}[${milk} > 1])', 'milk count(${milk}[. > 1]) > 0'],
        ['count(${plot}[${fruit} > 1])', 'fruit count(${fruit}[. > 1]) > 0'],
        ['sum(${size}[. > ${milk}])', 'milk sum(${milk})'],
        ['sum-if(${size}, ${milk} > 1)', 'milk count(${milk}[. > 1]) > 0'],
        // Several can be left, and only one can stand here.
        ['max(${size}[. > 0], 0)', 'size max(${size}[. > 0])'],
        ["if(${plot}[${size} > 1]/owner = '', 1, 0)", "owner join(', ', ${plot}[${size} > 1]/owner)"],
        ["concat(${owner}[${size} > 1], '!')", "owner join(', ', ${owner}[${size} > 1])"],
        // One plot, and all of its trees.
        ['max(${plot}[position() = 1]/tree/fruit, 0)', 'fruit max(${plot}[position() = 1]/tree/fruit)'],
        ['${fruit}[position(..) = 1] + 1', 'fruit sum(${fruit}[position(..) = 1])'],
        // An answer is always the first one of its entry, so this leaves one for each plot.
        ['${size}[position() = 1] + 1', 'size ${size}[position(..) = 1]'],
        ['${depth}[position() = 2] + 1', 'depth ${depth}[position(../..) = 2]'],
    ])('are several in %s', (text, said) => {
        expect(onFarm(text)).toBe(`warning other_repeat ${said}`);
    });

    it.each([
        'count(${plot}[${size} > ${first}])',
        'count(${tree}[${size} > 1])',
        'count(${fruit}[. < 5])',
        'count(${plot}[count(${fruit}[. < 5]) > 0])',
        'sum(${size}[. > max(${milk})])',
        "join(', ', ${owner}[${size} > 1])",
        // One entry is picked.
        'max(${size}[position(..) = 1], 0)',
        'max(${size}[${line} = ${first}], 0)',
        '${depth}[position(../..) = count(${plot})] + 1',
        '${plot}[position() = 1]/size + 1',
        '${plot}[position() = 1 and ${size} > 1]/size + 1',
        '${plot}[position() = 1]/tree[position() = 2]/fruit + 1',
    ])('are one or all of them in %s', (text) => {
        expect(onFarm(text)).toBeNull();
    });

    it('are those of the same entry within the repeat', () => {
        expect(onFarm('count(${cow}[${milk} > ${size}])', 'plot_total')).toBeNull();
        expect(onFarm('count(${cow}[${milk} > ${fruit}])', 'plot_total')).toBe(
            'warning other_repeat fruit sum(${fruit})',
        );
    });
});

describe('an answer that is looked up by its number', () => {
    it.each([
        ['indexed-repeat(${first}, ${plot}, 1)', 'first ${first}'],
        ['indexed-repeat(${milk}, ${plot}, ${first})', 'milk indexed-repeat(${milk}, ${cow}, ${first})'],
        ['1 + indexed-repeat(${size}, ${tree}, 1)', 'size indexed-repeat(${size}, ${plot}, 1)'],
        [
            'indexed-repeat(${fruit}, ${cow}, ${first}, ${tree}, 2)',
            'fruit indexed-repeat(${fruit}, ${plot}, ${first}, ${tree}, 2)',
        ],
        ['indexed-repeat(${fruit}, ${cow}, 3)', 'fruit indexed-repeat(${fruit}, ${plot}, 3, ${tree}, 1)'],
    ])('is not in that repeat in %s', (text, said) => {
        expect(onFarm(text)).toBe(`mistake not_in_repeat ${said}`);
        expect(onFarm(text, 'plot_total')).toBe(`mistake not_in_repeat ${said}`);
    });

    it.each([
        'indexed-repeat(${size}, ${plot}, 1)',
        'indexed-repeat(${depth}, ${plot}, ${first})',
        'indexed-repeat(${fruit}, ${plot}, 1, ${tree}, 2)',
        'indexed-repeat(${fruit}, ${tree}, 2, ${plot}, 1)',
        'indexed-repeat(${milk}, ${cow}, count(${cow}))',
    ])('is there in %s', (text) => {
        expect(onFarm(text)).toBeNull();
    });
});

describe('what is looked for among several choices', () => {
    it.each([
        // As a condition of ODK's older forms has it, and as people write it for codes that are numbers.
        ['selected(${crops}, 1)', "selected selected(${crops}, '1')"],
        ['not(selected(${crops}, -99))', "selected selected(${crops}, '-99')"],
        ['selected(${crops}, 1 + 1)', 'selected selected(${crops}, string(1 + 1))'],
        ['selected(${crops}, count(${plot}))', 'selected selected(${crops}, string(count(${plot})))'],
        ['selected(${first}, 1)', 'selected ${first} = 1'],
    ])('cannot be a number, as in %s', (text, said) => {
        expect(onFarm(text)).toBe(`mistake selected_number ${said}`);
    });

    it('cannot be an answer that is a number', () => {
        expect(onFarm('selected(${crops}, ${first})')).toBe(
            'warning selected_number_answer first selected(${crops}, string(${first}))',
        );
        expect(onFarm('selected(${crops}, ${line})', 'plot_total')).toBe(
            'warning selected_number_answer line selected(${crops}, string(${line}))',
        );
        expect(check('selected(${crops}, .)', 'first', 'constraint', farm)).toBe(
            'warning selected_number_answer first selected(${crops}, string(.))',
        );
    });

    it.each([
        "selected(${crops}, '1')",
        'selected(${crops}, "1")',
        'selected(${crops}, ${looked})',
        'selected(${crops}, string(${first}))',
        'selected(${crops}, ${last-saved#first})',
        "count(instance('crops')/root/item[selected(${crops}, name)])",
        'count-selected(${crops}) = 1',
        'selected-at(${crops}, 1)',
    ])('is a text in %s', (text) => {
        expect(onFarm(text)).toBeNull();
    });
});

describe('how many times a repeat comes', () => {
    const count = (text: string) => check(text, 'item', 'repeat_count');

    it.each([
        'sum(${quantity})',
        'max(${quantity})',
        'min(${price})',
        'count-non-empty(${mname})',
        'number(max(${quantity}))',
        'round(sum(${quantity}) div 2, 0)',
        '(count-non-empty(${mname}) + 1) div 2',
        "string-length(join('', ${mname}))",
        "count-selected(join(' ', ${mname}))",
        'if(count-non-empty(${mname}) > 3, 4, 0)',
        'sum(${item}/quantity)',
        '${wanted}',
        "count(${more}[. = 'yes'])",
        "count(${item}[${more} = 'yes'])",
        "count-if(${item}, ${more} = 'yes')",
        'indexed-repeat(${quantity}, ${item}, 1)',
        "if(selected(join(' ', ${more}), 'yes'), 5, 0)",
    ])('%s never begins in the browser', (text) => {
        // Apps that are built on JavaRosa let people come to the first entry, so this is no mistake.
        expect(count(text)).toMatch(/^warning never_begins/);
    });

    it.each([
        ['sum(${quantity})', 'count-non-empty(${quantity}) + 1'],
        ['${wanted}', 'count-non-empty(${quantity}) + 1'],
        // To count all answers would go on after a "no".
        ["count(${more}[. = 'yes'])", "count(${more}[. = 'yes']) + 1"],
        ["count(${item}[${more} = 'yes'])", "count(${item}[${more} = 'yes']) + 1"],
    ])('%s can begin as %s', (text, instead) => {
        expect(count(text)).toBe(`warning never_begins ${instead}`);
        expect(count(instead)).toBeNull();
    });

    it('is never led from one message into the next', () => {
        const said = "mistake answers_compared count count(${more}[. = 'yes'])";
        expect(count("count(${more} = 'yes')")).toBe(`${said} + 1`);
        // An empty answer is one of these, so the repeat begins.
        expect(count("count(${more} != 'yes')")).toBe(
            "mistake answers_compared count count(${more}[. != 'yes'])",
        );
        expect(count("count(${more}[. != 'yes'])")).toBeNull();
        // Elsewhere it is the number.
        expect(check("count(${more} = 'yes')")).toBe(said);
    });

    it('is worked out in front of the repeat', () => {
        expect(count('max(${quantity}[. > 0], 0)')).toBe(
            'warning other_repeat quantity max(${quantity}[. > 0])',
        );
    });

    it.each([
        '3',
        '0',
        '${first}',
        '${first} + sum(${quantity})',
        'count(${item})',
        'count(${mname})',
        'count-non-empty(${mname}) + 1',
        'max(1, sum(${quantity}))',
        'coalesce(max(${quantity}), 1)',
        'if(count(${item}) = 0, 1, count(${item}))',
        "if(indexed-repeat(${more}, ${item}, count(${item})) = 'yes', count(${item}) + 1, count(${item}))",
        "if(selected(join(' ', ${more}), 'no'), count(${item}), count(${item}) + 1)",
        // There before anybody has answered.
        'sum(${given})',
        'max(${amount})',
        // As many as there are entries, or as another question says.
        "count(${more}[. = ''])",
        'count(${item}[position() = 1])',
        "count(${item}[${more} = 'yes' or ${first} > 0])",
        "count(${more}[. = 'yes']) + ${first}",
    ])('%s is no reason to say so', (text) => {
        expect(count(text)).toBeNull();
    });

    it('does not go round in circles', () => {
        const circle = book(
            sheet('survey', 'type | name | label | calculation', [
                ['begin_repeat', 'item', 'Item'],
                ['integer', 'n', 'N'],
                ['end_repeat'],
                ['calculate', 'c', null, '${d} + sum(${n})'],
                ['calculate', 'd', null, '${c}'],
            ]),
        );
        expect(checkFormula('${c}', circle, id(circle, 'item'), 'repeat_count')).toBeNull();
    });

    it('offers an answer from inside only where all of them are taken together', () => {
        const whole = form();
        const names = (marked: string) =>
            offers(
                marked.replace('|', ''),
                marked.indexOf('|'),
                whole,
                id(whole, 'item'),
                'repeat_count',
            ).map(({ name }) => name);
        expect(names('${|')).toEqual(['first', 'total', 'wanted']);
        expect(names('sum(${quantity}) + ${|')).toEqual(['first', 'total', 'wanted']);
        expect(names('if(${|')).toEqual(['first', 'total', 'wanted']);
        expect(names('sum(${qu|')).toEqual(['quantity']);
        expect(names("join(' ', ${mn|")).toEqual(['mname']);
        expect(names('count(${item}[${pr|')).toEqual(['price']);
        expect(names('1 + count-non-empty(${mn|}) + 1')).toEqual(['mname']);
        expect(names('sum(${mor|')).toEqual(['more']);
    });
});
