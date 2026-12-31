// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { type Expression, quote } from '@/engine/xpath';
import { bare, literal, scan, straight } from './scan';

// Conditions as rows of "question, is, value", read from the text of a cell and written back. Only what means
// exactly the same in both ways is read; every other formula stays the text that it is.

export interface Rule {
    /** For a single test it says nothing, and is "and". */
    join: 'and' | 'or';
    tests: readonly Test[];
}

/** has, has_not: a choice is among those taken. in, not_in: this one is among the answers to another question. */
export type Comparison =
    'eq' | 'ne' | 'lt' | 'le' | 'gt' | 'ge' | 'has' | 'has_not' | 'in' | 'not_in' | 'filled' | 'empty';

export interface Test {
    /** The name of the question, "." for the answer itself, or in a filter a column of the list. */
    question: string;
    /** What is compared when it is not the answer: how many choices are taken, or how many characters it has. */
    of?: 'count' | 'length';
    is: Comparison;
    value: Value;
}

export type Value =
    /** For "filled" and "empty". */
    | { kind: 'none' }
    /** In quotes: words, or the code of a choice. */
    | { kind: 'text'; text: string }
    /** As it is written: 18, -3.5. */
    | { kind: 'number'; text: string }
    /** 2026-12-26, written date('2026-12-26'). */
    | { kind: 'date'; text: string }
    | { kind: 'question'; name: string }
    | { kind: 'today' }
    | { kind: 'now' };

/**
 * Whom a rule can be about besides questions: "." the answer itself, for "Accept only if"; "column" for a filter of
 * choices, whose tests are all about a column of the list.
 */
export type Subject = '.' | 'column' | null;

const COMPARISONS = { eq: '=', ne: '!=', lt: '<', le: '<=', gt: '>', ge: '>=' } as const;
type Order = keyof typeof COMPARISONS;
const BY_SIGN = new Map(Object.entries(COMPARISONS).map(([is, sign]) => [sign as string, is as Order]));
/** "18 <= ." says the same as ". >= 18". */
const TURNED: Record<Order, Order> = { eq: 'eq', ne: 'ne', lt: 'gt', le: 'ge', gt: 'lt', ge: 'le' };
const MEASURES = { count: 'count-selected', length: 'string-length' } as const;
const NOTHING: Value = { kind: 'none' };

/** Those read from selected(${crops}, 1). Phones stop at a number without quotes, so rows write them only as read. */
const unquoted = new WeakSet<Test>();
export const lacksQuotes = (test: Test): boolean => unquoted.has(test);

/** Null for another shape, which is then shown as text. No text is a rule without tests. */
export function readRule(text: string, subject: Subject): Rule | null {
    if (!text.trim()) return { join: 'and', tests: [] };
    const { names, parsed } = scan(text);
    const whole = parsed();
    if (!whole) return null;
    const parts = new Parts(names, subject);
    const all = joined(whole);
    const tests = all.parts.map((part) => parts.test(part));
    return tests.every((test) => test !== null) ? { join: all.join, tests } : null;
}

/** What stands between "and" or between "or". Where both are mixed, a part is no test, so the rule is not read. */
function joined(e: Expression): { join: 'and' | 'or'; parts: Expression[] } {
    const whole = bare(e);
    const join = whole.kind === 'binary' && whole.operator === 'or' ? 'or' : 'and';
    const collect = (part: Expression): Expression[] => {
        const inside = bare(part);
        return inside.kind === 'binary' && inside.operator === join
            ? [...collect(inside.left), ...collect(inside.right)]
            : [inside];
    };
    return { join, parts: collect(whole) };
}

class Parts {
    constructor(
        private readonly names: ReadonlyMap<string, string>,
        private readonly subject: Subject,
    ) {}

    test(e: Expression): Test | null {
        if (e.kind === 'call' && e.name === 'not' && e.args.length === 1) {
            // Only of selected(): not(a > 5) is also true when there is no answer, and "a is at most 5" is not.
            const inside = this.selected(bare(e.args[0]!));
            if (!inside) return null;
            const test: Test = { ...inside, is: inside.is === 'has' ? 'has_not' : 'not_in' };
            if (lacksQuotes(inside)) unquoted.add(test);
            return test;
        }
        if (e.kind !== 'binary') return this.selected(e);
        const is = BY_SIGN.get(e.operator);
        if (!is) return null;
        const [left, right] = [bare(e.left), bare(e.right)];
        return this.comparison(left, is, right) ?? this.comparison(right, TURNED[is], left);
    }

    private comparison(left: Expression, is: Order, right: Expression): Test | null {
        for (const of of ['count', 'length'] as const) {
            if (left.kind !== 'call' || left.name !== MEASURES[of] || left.args.length !== 1) continue;
            const question = this.whom(bare(left.args[0]!));
            const value = this.value(right);
            return question && (value?.kind === 'number' || value?.kind === 'question')
                ? { question, of, is, value }
                : null;
        }
        const question = this.whom(left);
        const value = this.value(right);
        if (!question || !value) return null;
        if (value.kind !== 'text' || value.text) return { question, is, value };
        // Compared with an empty text.
        if (is !== 'eq' && is !== 'ne') return null;
        return { question, is: is === 'eq' ? 'empty' : 'filled', value: NOTHING };
    }

    /** selected(${crops}, 'rice'), and the other way round selected(${crops}, name). */
    private selected(e: Expression): Test | null {
        if (e.kind !== 'call' || e.name !== 'selected' || e.args.length !== 2) return null;
        const [among, what] = [bare(e.args[0]!), bare(e.args[1]!)];
        const question = this.whom(among);
        const value = this.value(what);
        const isChoice = value?.kind === 'text' ? !!value.text : /number|question/.test(value?.kind ?? '');
        // As a text it is the same code.
        const code: Value | null =
            value?.kind === 'number' && String(Number(value.text)) === value.text
                ? { kind: 'text', text: value.text }
                : value;
        if (question && code && isChoice) {
            const test: Test = { question, is: 'has', value: code };
            if (value?.kind === 'number') unquoted.add(test);
            return test;
        }
        const one = this.whom(what);
        const list = this.value(among);
        return one && list?.kind === 'question' ? { question: one, is: 'in', value: list } : null;
    }

    /** The name of the question, "." or the column that a test is about. */
    private whom(e: Expression): string | null {
        if (e.kind !== 'path' || e.head) return null;
        const only = e.steps.length === 1 && typeof e.steps[0] === 'string' ? e.steps[0] : null;
        if (this.subject === 'column') return only && /^[^.@*][^:]*$/u.test(only) ? only : null;
        if (only === '.' && this.subject === '.') return '.';
        return this.name(e);
    }

    private name(e: Expression): string | null {
        if (e.kind !== 'path' || e.head || e.steps.length !== 2 || e.steps[0] !== '/') return null;
        const name = this.names.get(e.steps[1] as string);
        // The answer from the last form is one more thing to say than there is room for.
        return name && !name.includes('#') ? name : null;
    }

    private value(e: Expression): Value | null {
        const text = literal(e);
        // The converter puts the place of a question into a text too, which then is no longer that text.
        if (text !== null) return text.includes('${') ? null : { kind: 'text', text };
        if (e.kind === 'constant') return { kind: 'number', text: e.text };
        if (e.kind === 'minus') {
            const number = bare(e.of);
            return number.kind === 'constant' && literal(number) === null
                ? { kind: 'number', text: `-${number.text}` }
                : null;
        }
        if (e.kind === 'call' && !e.args.length && (e.name === 'today' || e.name === 'now'))
            return { kind: e.name };
        if (e.kind === 'call' && e.name === 'date' && e.args.length === 1) {
            const day = literal(bare(e.args[0]!));
            return day && isDay(day) ? { kind: 'date', text: day } : null;
        }
        const name = this.name(e);
        return name ? { kind: 'question', name } : null;
    }
}

/** 2026-12-26, a day that exists. */
export const isDay = (text: string): boolean =>
    /^\d{4}-\d\d-\d\d$/.test(text) && new Date(`${text}T00:00:00Z`).toJSON()?.slice(0, 10) === text;

/** A number as formulas know it: no spaces, no commas, no exponent. */
export const isNumber = (text: string): boolean => /^-?(?:\d+(?:\.\d*)?|\.\d+)$/.test(text);

/** The text for the cell. readRule() gives the same rule back. */
export function writeRule(rule: Rule, subject: Subject = null): string {
    return rule.tests.map((test) => writeTest(test, subject)).join(` ${rule.join} `);
}

function writeTest(test: Test, subject: Subject): string {
    const { question, of, is, value } = test;
    const who = question === '.' || subject === 'column' ? question : `\${${question}}`;
    const isAsRead = lacksQuotes(test) && 'text' in value;
    const what = writeValue(isAsRead ? { kind: 'number', text: value.text } : value);
    switch (is) {
        case 'filled':
            return `${who} != ''`;
        case 'empty':
            return `${who} = ''`;
        case 'has':
            return `selected(${who}, ${what})`;
        case 'has_not':
            return `not(selected(${who}, ${what}))`;
        case 'in':
            return `selected(${what}, ${who})`;
        case 'not_in':
            return `not(selected(${what}, ${who}))`;
        default:
            return `${of ? `${MEASURES[of]}(${who})` : who} ${COMPARISONS[is]} ${what}`;
    }
}

function writeValue(value: Value): string {
    switch (value.kind) {
        case 'none':
            return "''";
        case 'text':
            // The converter makes curly quotes straight, which could end the text too early.
            return quote(straight(value.text));
        case 'number':
            return value.text;
        case 'date':
            return `date('${value.text}')`;
        case 'question':
            return `\${${value.name}}`;
        case 'today':
        case 'now':
            return `${value.kind}()`;
    }
}
