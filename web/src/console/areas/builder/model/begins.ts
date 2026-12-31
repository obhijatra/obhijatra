// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import type { Expression } from '@/engine/xpath';
import { FILLED_IN_BY_THE_FORM, hasAnswer, isInside, type Item, outlineOf } from './outline';
import { bare, literal, type Scan, scan } from './scan';
import { sheetOf, valueOf } from './sheets';

// Whether a repeat ever begins whose number of entries comes from its own answers. The number is worked out once before
// anybody has answered: with one entry that is still empty. If that gives nothing, there is never a first one to fill
// in, and so never an answer. That is so in the browser; apps built on JavaRosa let people fill in a first entry at
// 0 as well (conformance/differences.md).

/** Undefined for what depends on other answers, or on more than is looked at here. */
type Known = number | string | boolean | undefined;

/** Calculations that ask for each other, as deep as anybody would build them. */
const DEEPEST = 10;

/**
 * How the number could be written instead, when it comes from answers inside alone and is less than one without them.
 * Null for a repeat that begins, and for a number that depends on more than that.
 */
export function neverBegins(book: Workbook, own: Item, text: string): string | null {
    const survey = sheetOf(book, 'survey')!;
    const { byName } = outlineOf(book);
    const cell = (item: Item, key: string) => valueOf(survey, survey.rows[item.row], key);
    let asked: string | null = null;
    /** Whether entries are counted for which a condition holds. */
    let isChosen = false;
    /** The answer in front of the [ ] that is looked at. */
    let itself: Known;
    const worked = new Map<Item, Known>();

    const valueIn = ({ names, parsed }: Pick<Scan, 'names' | 'parsed'>, depth: number): Known => {
        /** What a path leads to: ${name}, or ${name}/name. */
        const itemOf = (e: Expression): Item | undefined => {
            if (e.kind !== 'path' || e.head || e.steps[0] !== '/') return undefined;
            const words = e.steps.filter((step) => typeof step === 'string' && step !== '/') as string[];
            const name = names.get(words[0]!);
            const last = words.length > 1 ? words.at(-1)! : name;
            return name && last && !name.includes('#') ? byName.get(last)?.[0] : undefined;
        };
        /** Whether all of them are answers from inside that are still empty. */
        const isEmpty = (e: Expression | undefined): boolean => {
            const item = e && itemOf(bare(e));
            if (!item || !isInside(item, own) || !hasAnswer(item)) return false;
            // Some have an answer from the beginning.
            if (FILLED_IN_BY_THE_FORM.has(item.type)) return false;
            if (cell(item, 'calculation') || cell(item, 'default')) return false;
            asked ??= item.name;
            return true;
        };
        /** Whether the [ ] of a path leave out an entry in which nobody has answered yet. */
        const leavesOut = (e: Expression): boolean => {
            if (e.kind !== 'path') return false;
            const around = itself;
            itself = isEmpty(e) ? '' : undefined;
            const holds = e.steps.map((step) => (typeof step === 'string' ? undefined : value(step)));
            itself = around;
            return holds.some(isFalse);
        };
        const value = (e: Expression): Known => {
            switch (e.kind) {
                case 'constant':
                    return literal(e) ?? Number(e.text);
                case 'brackets':
                    return value(e.inside);
                case 'minus': {
                    const of = value(e.of);
                    return of === undefined ? of : -numberOf(of);
                }
                case 'binary':
                    return joined(e.operator, value(e.left), value(e.right));
                case 'path': {
                    if (!e.head && e.steps.length === 1 && e.steps[0] === '.') return itself;
                    if (isEmpty(e)) return '';
                    const item = itemOf(e);
                    const text =
                        item && !isInside(item, own) && e.steps.length === 2 && cell(item, 'calculation');
                    if (!text || cell(item, 'trigger') || depth >= DEEPEST) return undefined;
                    // Set before it is known, for those that ask for each other in a circle.
                    if (!worked.has(item))
                        worked.set(item, undefined).set(item, valueIn(scan(text), depth + 1));
                    return worked.get(item);
                }
            }
            return called(e.name, e.args);
        };
        const called = (name: string, args: readonly Expression[]): Known => {
            const [first, second, third] = args;
            if (/^count(-non-empty|-if)?$/.test(name) && first) {
                const all = bare(first);
                const isNone =
                    name === 'count' ? leavesOut(all) : second ? isFalse(value(second)) : isEmpty(all);
                isChosen ||=
                    !!second || (all.kind === 'path' && all.steps.some((x) => typeof x !== 'string'));
                return isNone ? 0 : undefined;
            }
            if (/^(sum|min|max|concat)$/.test(name) && args.length === 1 && isEmpty(first))
                return name === 'sum' ? 0 : '';
            if (name === 'join' && args.length === 2 && isEmpty(second)) return '';
            if (name === 'indexed-repeat' && isEmpty(first)) return '';
            if (name === 'if' && args.length === 3) {
                const which = value(first!);
                return which === undefined ? which : value(isTrue(which) ? second! : third!);
            }
            const given = args.map(value);
            if (!given.length || given.includes(undefined)) return undefined;
            const [one] = given as Exclude<Known, undefined>[];
            const numbers = (given as Exclude<Known, undefined>[]).map(numberOf);
            switch (name) {
                case 'number':
                    return numbers[0];
                case 'int':
                    return Math.trunc(numbers[0]!);
                case 'round': {
                    const parts = 10 ** (numbers[1] ?? 0);
                    return Math.round(numbers[0]! * parts) / parts;
                }
                case 'string':
                    return `${one}`;
                case 'coalesce':
                    return Number.isNaN(one) ? undefined : one === '' ? given[1] : one;
                case 'string-length':
                    return `${one}`.length;
                case 'count-selected':
                    return `${one}`.split(/\s+/).filter(Boolean).length;
                case 'max':
                case 'min':
                    return numbers.some(Number.isNaN) ? undefined : Math[name](...numbers);
                case 'not':
                    return !isTrue(one!);
                case 'selected':
                    return given[1] === '' ? undefined : `${one}`.split(/\s+/).includes(`${given[1]}`);
            }
            return undefined;
        };
        const tree = parsed();
        return tree ? value(tree) : undefined;
    };
    const formula = scan(text);
    const number = valueIn(formula, 0);
    if (number === undefined || !asked || numberOf(number) >= 1) return null;
    // Counting all answers would go on after a "no" as well.
    const isCount = isChosen && numberOf(number) >= 0 && /^(call|path)$/.test(formula.parsed()!.kind);
    return `${isCount ? text.trim() : `count-non-empty(\${${asked}})`} + 1`;
}

/** As in formulas: an empty text is no number. */
const numberOf = (value: Exclude<Known, undefined>): number =>
    typeof value === 'string' ? (value.trim() ? Number(value) : NaN) : Number(value);
const isTrue = (value: Exclude<Known, undefined>): boolean =>
    typeof value === 'number' ? !!value && !Number.isNaN(value) : !!value;
/** Whether a condition is known not to hold. A number in [ ] is that of an entry. */
const isFalse = (value: Known): boolean => value !== undefined && typeof value !== 'number' && !isTrue(value);

function joined(operator: string, left: Known, right: Known): Known {
    if (operator === 'or' || operator === 'and') {
        // One of them can be enough.
        const enough = operator === 'or';
        const known = [left, right].filter((x) => x !== undefined).map(isTrue);
        return known.includes(enough) ? enough : known.length === 2 ? !enough : undefined;
    }
    if (left === undefined || right === undefined) return undefined;
    const [a, b] = [numberOf(left), numberOf(right)];
    const isText = typeof left === 'string' && typeof right === 'string';
    switch (operator) {
        case '+':
            return a + b;
        case '-':
            return a - b;
        case '*':
            return a * b;
        case 'div':
            return a / b;
        case 'mod':
            return a % b;
        case '=':
            return isText ? left === right : a === b;
        case '!=':
            return isText ? left !== right : a !== b;
        case '<':
            return a < b;
        case '<=':
            return a <= b;
        case '>':
            return a > b;
        case '>=':
            return a >= b;
    }
    return undefined;
}
