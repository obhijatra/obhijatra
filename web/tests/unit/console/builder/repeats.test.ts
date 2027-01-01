// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { describe, expect, it } from 'vitest';
import { checkFormula, formulaProblems, offers } from '@/console/areas/builder/model/formulas';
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
    const { code, name, example, other, warning } = problem;
    return [warning ? 'warning' : 'mistake', code, name, example, other].filter(Boolean).join(' ');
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
        ['calculate', 'soil_total'],
        ['end_group'],
        ['begin_repeat', 'tree', 'Tree'],
        ['integer', 'fruit', 'Fruit'],
        ['integer', 'grafted', 'Which tree is it grafted from?'],
        ['calculate', 'tree_total'],
        ['begin_repeat', 'branch', 'Branch'],
        ['integer', 'leaf', 'Leaf'],
        ['calculate', 'branch_total'],
        ['end_repeat'],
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
        'max(${size}[../line = ${first}], 0)',
        '${plot}[line = 1]/size + 1',
        '${depth}[position(../..) = count(${plot})] + 1',
        '${plot}[position() = 1]/size + 1',
        '${plot}[position() = 1 and ${size} > 1]/size + 1',
        '${plot}[position() = 1]/tree[position() = 2]/fruit + 1',
    ])('are one or all of them in %s', (text) => {
        expect(onFarm(text)).toBeNull();
    });

    it('are those of the same entry within the repeat', () => {
        expect(onFarm('count(${cow}[${milk} > ${size}])', 'plot_total')).toBe(
            'warning brackets_in_repeat size count(${cow}[${milk} > current()/../size])',
        );
        expect(onFarm('count(${cow}[${milk} > ${fruit}])', 'plot_total')).toBe(
            'warning other_repeat fruit sum(${fruit})',
        );
    });
});

// Tried in a form that is built like this one, as they are and with what is written instead, in the browser and in
// JavaRosa 7.0.0.
describe('names in square brackets for a formula in the same repeat', () => {
    it.each([
        ['plot_total', 'count(${tree}[${fruit} > 5])', 'fruit count(${tree}[fruit > 5])'],
        ['plot_total', 'count(${tree}[${fruit} > ${size}])', 'fruit count(${tree}[fruit > ${size}])'],
        ['plot_total', 'sum(${fruit}[${fruit} > 5])', 'fruit sum(${fruit}[. > 5])'],
        ['plot_total', 'sum(${fruit}[. > ${size}])', 'size sum(${fruit}[. > ../../size])'],
        ['plot_total', 'sum(${tree}[${fruit} > 5]/fruit) + 1', 'fruit sum(${tree}[fruit > 5]/fruit)'],
        ['plot_total', 'count(${tree}[count(${branch}) > 1])', 'branch count(${tree}[count(branch) > 1])'],
        ['plot_total', 'count(${tree}[${fruit} > ${depth}])', 'fruit count(${tree}[fruit > ${depth}])'],
        ['soil_total', 'count(${tree}[${fruit} > 5])', 'fruit count(${tree}[fruit > 5])'],
        ['soil_total', 'count(${tree}[${size} > 5])', 'size count(${tree}[../size > 5])'],
        ['tree_total', 'count(${tree}[${fruit} > 5])', 'fruit count(${tree}[fruit > 5])'],
        ['tree_total', 'count(${tree}[count(${tree}) > 1])', 'tree count(${tree}[count(../tree) > 1])'],
        // The branches of this tree with more leaves than it has fruit.
        ['tree_total', 'count(${branch}[${leaf} > ${fruit}])', 'leaf count(${branch}[leaf > ${fruit}])'],
        ['tree_total', 'sum(${depth}[${fruit} > 1])', 'fruit sum(${depth}[current()/../fruit > 1])'],
        // Two answers to one question: that of the tree that is looked at, and that of the one with the formula.
        [
            'tree_total',
            'count(${tree}[fruit = ${fruit}])',
            'fruit count(${tree}[fruit = current()/../fruit])',
        ],
        [
            'tree_total',
            'sum(${tree}[${fruit} - 1 = fruit]/fruit)',
            'fruit sum(${tree}[current()/../fruit - 1 = fruit]/fruit)',
        ],
        [
            'tree_total',
            'count(${tree}[abs(fruit - ${fruit}) < 4 and ${fruit} > 1])',
            'fruit count(${tree}[abs(fruit - current()/../fruit) < 4 and fruit > 1])',
        ],
        [
            'tree_total',
            'count(${tree}[if(fruit = ${fruit}, 1, 0) = 1])',
            'fruit count(${tree}[if(fruit = current()/../fruit, 1, 0) = 1])',
        ],
        [
            'branch_total',
            'count(${tree}[position() < ${fruit}])',
            'fruit count(${tree}[position() < current()/../../fruit])',
        ],
        [
            'branch_total',
            'count(${branch}[position() - ${leaf} = 1])',
            'leaf count(${branch}[position() - current()/../leaf = 1])',
        ],
        ['branch_total', 'count(${tree}[max(${leaf}) > 4])', 'leaf count(${tree}[max(branch/leaf) > 4])'],
        // The answers of all of its trees.
        ['plot_total', 'sum(${fruit}[. = min(${fruit})])', 'fruit sum(${fruit}[. = min(../../tree/fruit)])'],
        [
            'soil_total',
            'count(${tree}[fruit = max(${fruit})])',
            'fruit count(${tree}[fruit = max(../tree/fruit)])',
        ],
        [
            'tree_total',
            'count(${tree}[fruit = max(${fruit})])',
            'fruit count(${tree}[fruit = max(../tree/fruit)])',
        ],
        // In a group the converter goes by way of that group.
        ['soil_total', 'sum(${fruit}[. > ${depth}])', 'depth sum(${fruit}[. > ../../soil/depth])'],
        // The way that is written there already leads to all trees.
        [
            'tree_total',
            'count(${tree}[${fruit} = max(../tree/fruit)])',
            'fruit count(${tree}[fruit = max(../tree/fruit)])',
        ],
        // It begins with the repeat, so these are the answers of all of its entries.
        [
            'tree_total',
            'count(${tree}/fruit[. > ${fruit}])',
            'fruit count(${tree}/fruit[. > current()/../fruit])',
        ],
        // Of a tree there are several branches, but only one has the formula.
        ['branch_total', 'count(${tree}[fruit > ${leaf}])', 'leaf count(${tree}[fruit > current()/../leaf])'],
        [
            'tree_total',
            'count(${plot}/tree[fruit > ${fruit}])',
            'fruit count(${plot}/tree[fruit > current()/../fruit])',
        ],
        // The place of the own entry says nothing of the one that is looked at, and indexed-repeat() says which it means.
        [
            'tree_total',
            'count(${tree}[${fruit} < position(current()/..)])',
            'fruit count(${tree}[fruit < position(current()/..)])',
        ],
        [
            'tree_total',
            'count(${tree}[${fruit} > indexed-repeat(${fruit}, ${tree}, 1)])',
            'fruit count(${tree}[fruit > indexed-repeat(${fruit}, ${tree}, 1)])',
        ],
        [
            'branch_total',
            'count(${tree}[${fruit} > ${leaf}])',
            'fruit count(${tree}[fruit > current()/../leaf])',
        ],
        // The answers of all branches of the plot, not only of one tree.
        [
            'plot_total',
            'count(${branch}[leaf = max(${leaf})])',
            'leaf count(${branch}[leaf = max(../../tree/branch/leaf)])',
        ],
        // A repeat that stands in no other: the way to it begins at the top of the form, but not that to its answers.
        [
            'plot_total',
            'count(${plot}[owner = ${owner}])',
            'owner count(${plot}[owner = current()/../owner])',
        ],
        [
            'plot_total',
            'sum(${plot}[position() < ${line}]/size)',
            'line sum(${plot}[position() < current()/../line]/size)',
        ],
        [
            'plot_total',
            'count(${plot}[abs(size - ${size}) < 5])',
            'size count(${plot}[abs(size - current()/../size) < 5])',
        ],
        [
            'soil_total',
            'count(${plot}[soil/depth = ${depth}])',
            'depth count(${plot}[soil/depth = current()/../depth])',
        ],
        [
            'tree_total',
            'count(${plot}[owner = ${owner} and ${size} > 5])',
            'owner count(${plot}[owner = current()/../../owner and size > 5])',
        ],
        ['tree_total', 'count(${plot}[size > ${fruit}])', 'fruit count(${plot}[size > current()/../fruit])'],
        ['plot_total', 'count(${plot}[${size} > 5])', 'size count(${plot}[size > 5])'],
        ['plot_total', 'count(${plot}[count(${tree}) > 1])', 'tree count(${plot}[count(tree) > 1])'],
        [
            'plot_total',
            'count(${plot}[size = max(${size})])',
            'size count(${plot}[size = max(../plot/size)])',
        ],
        [
            'tree_total',
            'count(${plot}[size > sum(${size}) div count(${plot})])',
            'size count(${plot}[size > sum(../plot/size) div count(../plot)])',
        ],
        // The entries of another repeat.
        ['tree_total', 'count(${cow}[milk > ${size}])', 'size count(${cow}[milk > current()/../../size])'],
        [
            'tree_total',
            'count(${cow}[milk > count(${tree})])',
            'tree count(${cow}[milk > count(current()/../../tree)])',
        ],
        // On a phone the trees have no answers in a branch.
        ['branch_total', 'count(${tree}[fruit > ${leaf}])', 'leaf count(${tree}[fruit > current()/../leaf])'],
    ])('leads to the wrong answers in %s: %s', (of, text, said) => {
        expect(onFarm(text, of)).toBe(`warning brackets_in_repeat ${said}`);
        expect(onFarm(said.replace(/^\w+ /, ''), of)).toBeNull();
    });

    it.each([
        ['plot_total', 'count(${tree}[fruit > 5])'],
        ['plot_total', 'count(${fruit}[. > 5])'],
        ['plot_total', 'count(${tree}[${size} > 5])'],
        ['plot_total', 'count(${tree}[position() = ${first}])'],
        ['plot_total', 'count(${tree}[fruit = max(${fruit})])'],
        ['plot_total', 'count(${tree}[fruit > sum(${fruit}) div count(${tree})])'],
        ['plot_total', 'count-if(${tree}, ${fruit} > 5)'],
        ['plot_total', 'sum-if(${fruit}, ${fruit} > 5)'],
        ['plot_total', 'indexed-repeat(${fruit}, ${tree}, 1)'],
        ['plot_total', "count(instance('crops')/root/item[selected(${owner}, name)])"],
        ['total', 'count(${tree}[${fruit} > 5])'],
        ['total', 'count(${tree}[${fruit} > ${size}])'],
        ['total', 'count(${tree}[count(${branch}) > 1])'],
        ['total', 'sum(${fruit}[. > ${size}])'],
        ['plot_total', 'count(${plot}[size > ${first}])'],
        ['plot_total', 'count(${plot}[position() = count(${plot})])'],
    ])('leads to the right answers in %s: %s', (of, text) => {
        expect(onFarm(text, of)).toBeNull();
    });

    it.each([
        ['tree_total', 'count(${tree}[fruit > count(${branch})])', 'branch branch current()/../branch'],
        ['tree_total', 'count(${tree}[fruit > sum(${leaf})])', 'leaf branch/leaf current()/../branch/leaf'],
        ['tree_total', 'count(${tree}[${grafted} = ${fruit}])', 'grafted grafted current()/../grafted'],
        ['tree_total', 'count(${tree}[grafted = ${fruit}])', 'fruit fruit current()/../fruit'],
        ['branch_total', 'count(${tree}[${fruit} = ${fruit}])', 'fruit fruit current()/../../fruit'],
        // Behind a function too.
        [
            'tree_total',
            'count(${tree}[count(${branch}) > count(${branch})])',
            'branch branch current()/../branch',
        ],
        ['tree_total', 'count(${tree}[count(${branch}) > ${fruit}])', 'branch branch current()/../branch'],
        ['plot_total', 'count(${plot}[size > ${depth}])', 'depth soil/depth current()/../soil/depth'],
    ])('can mean two answers in %s: %s', (of, text, said) => {
        expect(onFarm(text, of)).toBe(`warning brackets_two_answers ${said}`);
    });

    it('leaves the one that can mean two answers as it is while it puts another right', () => {
        const text =
            'concat(${tree}[position() = ${fruit} - 1]/fruit, sum(${tree}[fruit = ${grafted}]/fruit))';
        const problems = formulaProblems(text, farm, id(farm, 'tree_total'), 'calculation');
        expect(problems.map(({ code, example }) => `${code} ${example}`)).toEqual([
            'brackets_two_answers grafted',
            `brackets_in_repeat ${text.replace('${fruit}', 'current()/../fruit')}`,
        ]);
    });

    it.each([
        ['plot_total', 'count(${owner}[. = ${owner}])', 'owner count(${plot}[owner = current()/../owner])'],
        ['tree_total', 'count(${fruit}[. = ${fruit}])', 'fruit count(${tree}[fruit = current()/../fruit])'],
        [
            'plot_total',
            'sum(${size}[position(..) < ${line}])',
            'size sum(${plot}[position() < current()/../line]/size)',
        ],
        [
            'soil_total',
            'sum(${size}[abs(. - ${size}) < 5 and ../owner != ${looked}])',
            'size sum(${plot}[abs(size - current()/../../size) < 5 and owner != ${looked}]/size)',
        ],
        [
            'plot_total',
            'sum(${depth}[../../owner = ${owner} and position(../..) != ${line}])',
            'depth sum(${plot}[owner = current()/../owner and position() != current()/../line]/soil/depth)',
        ],
        [
            'tree_total',
            'max(${size}[../owner = ${owner}])',
            'size max(${plot}[owner = current()/../../owner]/size)',
        ],
        ['plot_total', 'sum(${size}[. = max(${size})])', 'size sum(${plot}[size = max(../plot/size)]/size)'],
        // The entry before this one.
        [
            'plot_total',
            '${owner}[position(..) = ${line} - 1]',
            'owner ${plot}[position() = current()/../line - 1]/owner',
        ],
        // With the repeat in front, but not behind it.
        [
            'plot_total',
            'count(${plot}/owner[. = ${owner}])',
            'owner count(${plot}[owner = current()/../owner])',
        ],
        // Written with the way that is right behind the repeat.
        [
            'plot_total',
            'count(${owner}[. = current()/../owner])',
            'owner count(${plot}[owner = current()/../owner])',
        ],
    ])('compares one answer with itself in %s: %s', (of, text, said) => {
        expect(onFarm(text, of)).toBe(`warning brackets_with_itself ${said}`);
        expect(onFarm(said.replace(/^\w+ /, ''), of)).toBeNull();
    });

    it('compares one answer with itself, and how to write it is not known', () => {
        // Whether the depth of the other plot is meant or that of this one.
        expect(onFarm('count(${owner}[. = ${owner} and ../size > ${depth}])', 'plot_total')).toBe(
            'warning brackets_with_itself_unclear owner ${plot}[owner = current()/../owner]',
        );
        // Of several plots there is not one name.
        expect(onFarm("${owner}[. = ${owner}] = 'a'", 'plot_total')).toBe(
            'warning brackets_with_itself_unclear owner ${plot}[owner = current()/../owner]',
        );
        // All trees of those plots. On a phone the way from within a tree would lead to this one alone.
        const trees = 'sum(${owner}[. = ${owner}]/../tree/fruit)';
        expect(onFarm(trees, 'plot_total')).toBe(
            'warning brackets_with_itself owner sum(${plot}[owner = current()/../owner]/tree/fruit)',
        );
        expect(onFarm(trees, 'tree_total')).toBe(
            'warning brackets_with_itself_unclear owner ${plot}[owner = current()/../../owner]',
        );
        // Behind a plot a phone knows no way back.
        expect(onFarm('count(${owner}[. = ${owner}]/../../plot)', 'plot_total')).toBe(
            'warning brackets_with_itself_unclear owner ${plot}[owner = current()/../owner]',
        );
        // The example fits the place of both questions.
        expect(onFarm('string-length(${depth}[. > ${depth}])', 'tree_total')).toBe(
            'warning brackets_with_itself_unclear depth ${plot}[soil/depth = current()/../../soil/depth]',
        );
    });

    it('compares one answer with itself in "Accept only if", so that one that stands there twice is accepted', () => {
        const once = (text: string, of = 'owner') => check(text, of, 'constraint', farm);
        expect(once('count(${owner}[. = ${owner}]) <= 1')).toBe(
            'warning brackets_with_itself owner count(${plot}[owner = current()/.])',
        );
        expect(once('count(${owner}[. = ${owner} and position(..) != ${line}]) = 0')).toBe(
            'warning brackets_with_itself owner count(${plot}[owner = current()/. and position() != current()/../line])',
        );
        expect(once('count(${plot}[owner = ${owner}]) <= 1')).toBe(
            'warning brackets_in_repeat owner count(${plot}[owner = current()/.])',
        );
        expect(once('count(${fruit}[. = ${fruit}]) <= 1', 'fruit')).toBe(
            'warning brackets_with_itself fruit count(${tree}[fruit = current()/.])',
        );
        expect(once('count(${size}[. = ${size}]) <= 1')).toBe(
            'warning brackets_with_itself size count(${plot}[size = current()/../size])',
        );
        expect(once('sum(${size}[. = ${size}]/../line) <= 1', 'size')).toBe(
            'warning brackets_with_itself size sum(${plot}[size = current()/.]/line)',
        );
        expect(once('count(${tree}[fruit = ${fruit}]) <= 1', 'fruit')).toBe(
            'warning brackets_in_repeat fruit count(${tree}[fruit = current()/.])',
        );
        expect(once('count(${tree}[${size} > 1]) < .', 'fruit')).toBe(
            'warning brackets_in_repeat size count(${tree}[../size > 1])',
        );
        expect(once('count(${tree}[${fruit} > 1]) <= 1', 'fruit')).toBe(
            'warning brackets_in_repeat fruit count(${tree}[fruit > 1])',
        );
    });

    it.each([
        ['plot_total', 'sum(${size}[. > 5])'],
        ['plot_total', 'sum(${size}[. > ${depth}])'],
        ['plot_total', 'sum(${size}[. > sum(${fruit})])'],
        ['plot_total', "count(${owner}[. = 'a' or . = ${looked}])"],
        ['plot_total', "sum(${size}[${owner} = 'a' and ../soil/depth > 2])"],
        ['plot_total', 'sum(${size}[position(..) = 1])'],
        ['plot_total', 'sum(${size}[position(..) > ${depth}])'],
        ['tree_total', 'sum(${fruit}[position(..) < ${fruit}])'],
    ])('takes one answer on purpose in %s: %s', (of, text) => {
        expect(onFarm(text, of)).toBeNull();
    });

    it.each([
        // In a plot there is not one tree that could be the other.
        ['plot_total', 'count(${tree}[fruit = ${fruit}])'],
        // Right as they are: the way leads through the plot.
        ['soil_total', 'sum(${fruit}[. > ${size}])'],
        // One answer outside of every repeat.
        ['plot_total', 'count(${looked}[${owner} = .])'],
        // The fruit of this tree, or of every tree.
        ['tree_total', 'count(${cow}[milk > max(${fruit})])'],
        ['tree_total', 'count(${plot}[size > max(${fruit})])'],
        ['branch_total', 'count(${tree}[fruit > max(${leaf})])'],
        // The trees of this plot, or of every plot.
        ['tree_total', 'count(${plot}/tree/fruit[. = ${fruit}])'],
        // Among the conditions for a cow, max(${milk}) is only the milk of this one.
        ['plot_total', 'count(${cow}[milk >= max(${milk}) - ${size}])'],
        ['plot_total', 'sum(${cow}[not(max(${cow}/milk) > ${size})]/milk)'],
        ['tree_total', 'count(${tree}[fruit > max(${plot}/tree/fruit) - ${size}])'],
        // A group is no answer that could be the same.
        ['plot_total', 'string-length(${soil}[depth = ${depth}]/depth)'],
        // The number of plots has nothing to do with these [ ].
        ['plot_total', 'indexed-repeat(${fruit}, ${tree}[${fruit} > 1], 1) + count(${plot}[true()])'],
        // On a phone this way to the fruit stays with the tree of the formula.
        ['tree_total', "sum(${plot}[${owner} = 'a']/tree/fruit)"],
    ])('is not guessed at in %s: %s', (of, text) => {
        expect(onFarm(text, of)).toBeNull();
    });

    it('is put right for what is saved to a shared list', () => {
        // The converter writes these further down: in meta/entity/label, and as an attribute of meta/entity.
        const saved = (text: string, column: string) => check(text, 'fruit', column, farm);
        for (const column of ['create_if', 'update_if', 'entity_id', 'label'])
            expect(saved('count(${tree}[fruit = ${fruit}]) = 1', column)).toBe(
                'warning brackets_in_repeat fruit count(${tree}[fruit = current()/../../../fruit])',
            );
        // They stand where all saved answers are together.
        const trees = (saved: string[], disabled: string | null = null) => {
            const to = (name: string) => (saved.includes(name) ? name : null);
            return book(
                sheet('survey', 'type | name | label | save_to | disabled', [
                    ['begin_repeat', 'plot', 'Plot'],
                    ['begin_repeat', 'tree', 'Tree'],
                    ['begin_group', 'one', 'One'],
                    ['text', 'kind', 'Kind', to('kind'), disabled],
                    ['end_group'],
                    ['begin_group', 'two', 'Two'],
                    ['integer', 'age', 'Age', to('age')],
                    ['end_group'],
                    ['end_repeat'],
                    ['end_repeat'],
                ]),
                sheet('entities', 'list_name | label', [['trees', '${age}']]),
            );
        };
        const ages = (whole: ReturnType<typeof trees>) =>
            check('count(${tree}[two/age > ${age}])', 'age', 'create_if', whole);
        expect(ages(trees(['kind', 'age']))).toBe(
            'warning brackets_in_repeat age count(${tree}[two/age > current()/../../../two/age])',
        );
        expect(ages(trees(['age']))).toBe(
            'warning brackets_in_repeat age count(${tree}[two/age > current()/../../../age])',
        );
        // What is switched off does not count.
        expect(ages(trees(['kind', 'age'], 'yes'))).toBe(ages(trees(['age'])));
    });

    it('leaves it to the converter whether the row of a list finds its place', () => {
        // It does when the answers that are saved stand in a group, and does not beside such a repeat.
        const saved = (text: string, column: string) => check(text, 'size', column, farm);
        for (const column of ['create_if', 'update_if', 'label', 'entity_id']) {
            expect(saved('sum(${fruit}) > 3', column)).toBeNull();
            expect(saved('${fruit} > 3', column)).toBe('warning other_repeat fruit sum(${fruit})');
            const names = offers('${', 2, farm, id(farm, 'size'), column).map(({ name }) => name);
            expect(names).toEqual(expect.arrayContaining(['depth', 'tree', 'fruit', 'leaf', 'milk']));
        }
    });

    it('is put right in what is written instead of another formula', () => {
        expect(onFarm("if(${owner}[${fruit} > 1] = '', 1, 0)", 'plot_total')).toBe(
            'warning other_repeat fruit count(${fruit}[. > 1]) > 0',
        );
        expect(onFarm("if(${tree}[${fruit} > 1]/fruit = '', 1, 0)", 'plot_total')).toBe(
            'warning other_repeat fruit sum(${tree}[fruit > 1]/fruit)',
        );
        expect(onFarm("if(${tree}[${fruit} > 1]/fruit = '', 1, 0)", 'tree_total')).toBe(
            'warning other_repeat fruit sum(${tree}[fruit > 1]/fruit)',
        );
        expect(onFarm('count(${fruit} > ${size})', 'plot_total')).toBe(
            'mistake answers_calculated count count(${amount})',
        );
        expect(onFarm('${leaf}[position() = 1] + 1', 'plot_total')).toBe(
            'warning other_repeat leaf sum(${leaf}[position(..) = 1])',
        );
        expect(onFarm('${fruit}[position() = 1] + 1', 'plot_total')).toBe(
            'warning other_repeat fruit ${fruit}[position(..) = 1]',
        );
        expect(onFarm('position(5)', 'soil_total')).toBe(
            'mistake answers_calculated position position(../..)',
        );
    });

    it('is right in a filter of choices for the answers around it', () => {
        // There the converter begins each way at the question itself.
        const filter = (text: string, of: string) => check(text, of, 'choice_filter', farm);
        expect(filter('price < sum(${fruit}[. > ${size}])', 'plot_total')).toBeNull();
        expect(filter('price < sum(${depth}[${fruit} > 1])', 'tree_total')).toBeNull();
        for (const of of ['plot_total', 'tree_total']) {
            expect(filter('price < count(${tree}[${fruit} > ${size}])', of)).toBe(
                'warning brackets_in_repeat fruit count(${tree}[fruit > ${size}])',
            );
            expect(filter('price < count(${tree}[fruit > ${size}])', of)).toBeNull();
        }
        const most = 'price < count(${tree}[fruit = max(${fruit})])';
        expect(filter(most, 'plot_total')).toBeNull();
        expect(filter(most, 'tree_total')).toBe(
            'warning brackets_in_repeat fruit count(${tree}[fruit = max(../tree/fruit)])',
        );
        expect(filter('price < count(${tree}[fruit > ${fruit}])', 'tree_total')).toBeNull();
        expect(filter('price < sum(${tree}[position() = count(${tree})]/fruit)', 'tree_total')).toBeNull();
        expect(filter('price < count(${tree}[abs(fruit - ${fruit}) < 2])', 'tree_total')).toBeNull();
        // Both of them are the answers of the tree with the question, so the condition says nothing of the others.
        expect(filter('price < count(${tree}[${fruit} = ${grafted}])', 'tree_total')).toBe(
            'warning brackets_two_answers fruit fruit current()/../fruit',
        );
        expect(filter('price < count(${tree}[fruit = ${grafted}])', 'tree_total')).toBeNull();
        expect(filter('price < count(${tree}[fruit > ${fruit} + ${grafted}])', 'tree_total')).toBeNull();
    });

    it('is put right for how many times a repeat comes', () => {
        const times = (text: string) => check(text, 'tree', 'repeat_count', farm);
        const instead = 'count(${tree}[fruit > 1]) + 1';
        expect(times('count(${tree}[${fruit} > 1])')).toBe(`warning never_begins ${instead}`);
        expect(times(instead)).toBeNull();
        expect(times('count(${tree}[${fruit} > 1]) + 1')).toBe(
            'warning brackets_in_repeat fruit count(${tree}[fruit > 1])',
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
        ['indexed-repeat(${cow}, ${cow}, 1)', 'cow count(${cow})'],
        ['indexed-repeat(${tree}, ${cow}, 1)', 'tree count(${tree})'],
    ])('is not in that repeat in %s', (text, said) => {
        expect(onFarm(text)).toBe(`mistake not_in_repeat ${said}`);
        expect(onFarm(text, 'plot_total')).toBe(`mistake not_in_repeat ${said}`);
    });

    it('is a repeat in which the formula stands', () => {
        // From inside, count(${plot}) is 1 on a phone.
        expect(onFarm('indexed-repeat(${plot}, ${plot}, 1)', 'plot_total')).toBe(
            'mistake not_in_repeat plot count(../../plot)',
        );
        expect(onFarm('indexed-repeat(${plot}, ${plot}, 1)')).toBe(
            'mistake not_in_repeat plot count(${plot})',
        );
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
