// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Sheet, SheetRow, Workbook } from '@/converter/types';
import { type Expression, quote } from '@/engine/xpath';
import type { Spot } from '../session';
import { BLOCK_LISTS, type ChoiceRole, listsOf } from './lists';
import { newest } from './newest';
import { isYes, outlineOf, readType } from './outline';
import { bare, literal, scan, straight, type Token } from './scan';
import { columnsOf, sheetOf, textOf, TRANSLATED, valueOf, withCell, withValue } from './sheets';

// What a fixed text in a formula stands for. The same 'rice' can be a code of one list, a code of another one, what a
// column says, or just a word. It means what it is compared with; so a new code goes to those that mean this choice,
// and to no others.

/** Columns whose cells hold an expression. */
const FORMULAS = new Set([
    'relevant',
    'constraint',
    'calculation',
    'required',
    'read_only',
    'default',
    'choice_filter',
    'repeat_count',
    'instance_name',
    'create_if',
    'update_if',
    'entity_id',
]);
/** The places of the columns with expressions. On the sheet "entities" the label is one too. */
export const formulaPlaces = (sheet: Sheet): { i: number; key: string }[] =>
    columnsOf(sheet).flatMap((c, i) =>
        c && (FORMULAS.has(c.key) || (sheet.role === 'entities' && c.key === 'label'))
            ? [{ i, key: c.key }]
            : [],
    );

// Reading one formula --------------------------------------------------------------------------------------------

/** Where a fixed value stands in its formula. The mark is its quote; a number has none, and plain words neither. */
interface Written {
    text: string;
    from: number;
    to: number;
    mark: string;
    plain?: boolean;
    /** A number would not do here. */
    isText?: boolean;
}

/** What a function gives for a text: its first letters, or how long it is. */
interface Made {
    /** The call, to know whether two are the same. */
    call: string;
    of: (text: string) => string;
}
/** What happens to a value on its way. */
interface Way {
    /** It is only in what comes out: joined with something, or cut. */
    part?: boolean | undefined;
    /** What comes out exactly; null for a piece or a length that depends on more than this. */
    made?: Made | null | undefined;
    /** Others can stand beside it, with spaces between them. */
    several?: boolean | undefined;
}

/** Where a value comes from. */
type Source = Way & Origins;
type Origins =
    | { of: 'text'; text: string; written?: Written }
    | { of: 'answer'; name: string }
    /** The answer to the question that has the formula. */
    | { of: 'itself' }
    /** A column of a list; without its name it is the one that the filter is for. */
    | { of: 'column'; list: string | null; key: string }
    | { of: 'file' }
    /** What people type, a number that was counted, and all else that is no code. */
    | { of: 'other' };

interface Value {
    sources: readonly Source[];
    /** It is one of several codes in a text, with spaces between them. */
    several?: boolean;
}

/** Two values that are compared with each other, or a single one with all that stands in a formula nobody can read. */
interface Link {
    values: readonly Value[];
    /** One of them can hold several codes, with spaces between them. */
    several?: boolean;
    /** The sign or the function, if it asks for something else than "the same". */
    by?: string;
}

interface Reading {
    links: readonly Link[];
    /** What comes out. */
    value: Value;
}

/** What a "." and a name alone stand for, which is another thing within [ ]. */
interface Here {
    dot: Source;
    name: (name: string) => Source;
}

type Path = Expression & { kind: 'path' };
/** The names in a path, also "." and "..". */
const namesIn = (steps: Path['steps']): string[] =>
    steps.filter((step) => typeof step === 'string').filter((step) => !/^\/\/?$/.test(step));

const OTHER = { of: 'other' } as const;
const NO_CODE: Value = { sources: [] };
/** These give one of their values as it is, or one of the codes in it: which of them it can be. */
const GIVEN: Record<string, readonly number[]> = {
    string: [0],
    'normalize-space': [0],
    once: [0],
    randomize: [0],
    'selected-at': [0],
    'indexed-repeat': [0],
    'item-at': [1],
    coalesce: [0, 1],
    if: [1, 2],
};
/** What these give has no code in it, whatever they are given: yes or no, a number that was worked out, a wording. */
const WITHOUT_CODE = new RegExp(
    '^(count.*|sum.*|(weighted-)?checklist|position|selected|is-selected|item-present|contains|' +
        'starts-with|ends-with|regex|not|boolean.*|true|false|today|now|random|uuid|index|empty|pow|sqrt|' +
        'jr:choice-name|choice-label|jr:itext)$',
);
/** What these make of the first value, or of another one when that is the only one that is not fixed. */
const MAKES: Record<string, (text: string, ...more: string[]) => string> = {
    number: (text) => `${numberOf(text)}`,
    'string-length': (text) => `${text.length}`,
    substr: (text, from, to) => text.slice(Number(from), to === undefined ? to : Number(to)),
    'substring-before': (text, sign) => text.slice(0, Math.max(text.indexOf(sign!), 0)),
    'substring-after': (text, sign) =>
        text.includes(sign!) ? text.slice(text.indexOf(sign!) + sign!.length) : '',
    translate: (text, from, to) =>
        Array.from(text, (sign) => (from!.includes(sign) ? (to![from!.indexOf(sign)] ?? '') : sign)).join(''),
};
/** As in formulas: an empty text is no number. */
const numberOf = (text: string): number => Number(text || NaN);
const BY_SIGN: Record<string, (text: string, other: string) => boolean> = {
    '<': (a, b) => numberOf(a) < numberOf(b),
    '<=': (a, b) => numberOf(a) <= numberOf(b),
    '>': (a, b) => numberOf(a) > numberOf(b),
    '>=': (a, b) => numberOf(a) >= numberOf(b),
};
const BY_NAME: Record<string, (text: string, other: string) => boolean> = {
    contains: (text, other) => text.includes(other),
    'starts-with': (text, other) => text.startsWith(other),
    'ends-with': (text, other) => text.endsWith(other),
    regex: (text, other) => {
        try {
            return new RegExp(other, 'u').test(text);
        } catch {
            return false;
        }
    },
};

/** What a call gives for the one value in it that is not fixed. */
function madeBy(name: string, texts: readonly (Source | undefined)[]): Made | null | undefined {
    const work = MAKES[name];
    if (!work) return undefined;
    if (texts.filter((x) => !x).length !== 1) return null;
    const given = texts.map((x) => (x?.of === 'text' ? x.text : null));
    return {
        call: JSON.stringify([name, ...given]),
        of: (text) => work(...(given.map((x) => x ?? text) as [string])),
    };
}
/** A value after more has happened to it. Only what comes out of a single function is worked out. */
function onward<T extends Way>(way: Way, x: T): T {
    if (!way.part && !way.several) return x;
    const isBoth = way.part && x.part && (way.made !== undefined || x.made !== undefined);
    return {
        ...x,
        part: way.part || x.part,
        made: isBoth ? null : way.part && !x.part ? way.made : x.made,
        several: way.several || x.several,
    };
}

/** The fixed values of a formula, each with its place in the text. Null when they are not found again. */
function fixedIn(tree: Expression, tokens: readonly Token[]): Map<Expression, Source> | null {
    const found = new Map<Expression, Source>();
    const constants = tokens.filter(({ kind }) => kind === 'text' || kind === 'number');
    const calls = tokens.filter(({ kind }) => kind === 'call');
    let isSame = true;
    const put = (e: Expression, text: string, from: number, to: number, mark: string) =>
        found.set(e, { of: 'text', text, written: { text, from, to, mark } });
    // As they are written, from left to right.
    const walk = (e: Expression): Token | undefined => {
        switch (e.kind) {
            case 'constant': {
                const token = constants.shift();
                if (token?.text !== e.text) isSame = false;
                else
                    put(
                        e,
                        literal(e) ?? e.text,
                        token.at,
                        token.at + e.text.length,
                        literal(e) === null ? '' : e.text[0]!,
                    );
                return token;
            }
            case 'binary':
                walk(e.left);
                walk(e.right);
                return;
            case 'minus': {
                const number = walk(e.of);
                const sign = number && tokens.findLast(({ text, at }) => text === '-' && at < number.at);
                if (sign && number.kind === 'number' && e.of.kind === 'constant')
                    put(e, `-${number.text}`, sign.at, number.at + number.text.length, '');
                return;
            }
            case 'brackets':
                walk(e.inside);
                return;
            case 'call': {
                const token = calls.find(({ text }) => text === e.name);
                calls.splice(0, token ? calls.indexOf(token) + 1 : 0);
                e.args.forEach(walk);
                const text = literal(e);
                if (token && text !== null) put(e, text, token.at, endOf(tokens, token), "'");
                return;
            }
        }
        if (e.head) walk(e.head);
        for (const step of e.steps) if (typeof step !== 'string') walk(step);
    };
    walk(tree);
    return isSame && !constants.length ? found : null;
}

/** Behind the closing bracket of a call. */
function endOf(tokens: readonly Token[], call: Token): number {
    let depth = 0;
    for (const { text, at } of tokens.slice(tokens.indexOf(call) + 1)) {
        if (text === '(') depth++;
        else if (text === ')' && !--depth) return at + 1;
    }
    return call.at;
}

function readFormula(text: string, isFilter: boolean): Reading {
    const { tokens, names, parsed } = scan(text);
    const tree = parsed();
    const fixed = tree && fixedIn(tree, tokens);
    const answer = (name: string): Source => ({ of: 'answer', name: name.replace('last-saved#', '') });
    const top: Here = {
        dot: { of: 'itself' },
        name: (key) => (isFilter ? { of: 'column', list: null, key } : OTHER),
    };
    if (!tree || !fixed) {
        // Nobody can say which belongs to which, so all of it does.
        const sources = tokens.flatMap(({ kind, text: word }): Source[] => {
            if (kind === 'text') return [{ of: 'text', text: word.slice(1, -1) }];
            if (word === '.') return [top.dot];
            return kind === 'name' && isFilter ? [top.name(word)] : [];
        });
        const all = { sources: [...sources, ...[...names.values()].map(answer)] };
        return { links: [{ values: [all] }], value: NO_CODE };
    }

    const links: Link[] = [];
    /** The list of instance('list')/…, when it is written there. */
    const listOf = (e: Expression): string | null => {
        const head = e.kind === 'path' && e.head ? bare(e.head) : null;
        return head?.kind === 'call' && head.name === 'instance' ? literal(bare(head.args[0] ?? head)) : null;
    };
    const sourceOf = ({ head, steps }: Path, here: Here, list: string | null): Source => {
        const words = namesIn(steps);
        const last = words.at(-1);
        // The record from the last time has a name that begins like this.
        if (list !== null && last && !list.startsWith('__')) return { of: 'column', list, key: last };
        if (last === '.' && words.length === 1) return head ? top.dot : here.dot;
        if (!last || /^[.@*]/.test(last)) return OTHER;
        if (!head && steps[0] === last) return here.name(last);
        return answer(names.get(last) ?? last);
    };
    const valueOfIt = (e: Expression, here: Here): Value => {
        const its = fixed.get(e);
        if (its) return { sources: [its] };
        const together = (parts: readonly Expression[], way?: (i: number) => Way): Value => {
            const values = parts.map((x) => valueOfIt(x, here));
            return {
                sources: values.flatMap((x, i) =>
                    way ? x.sources.map((y) => onward(way(i), y)) : x.sources,
                ),
                several: values.some((x) => x.several),
            };
        };
        switch (e.kind) {
            case 'constant':
                return NO_CODE;
            case 'brackets':
                return valueOfIt(e.inside, here);
            case 'minus':
                return NO_CODE;
            case 'binary':
                return e.operator === '|' ? together([e.left, e.right]) : NO_CODE;
            case 'path':
                // Only [ ] behind it.
                if (e.head && !namesIn(e.steps).length) return valueOfIt(e.head, here);
                return { sources: [sourceOf(e, here, listOf(e))] };
        }
        const given = GIVEN[e.name];
        if (given) {
            const value = together(given.flatMap((i) => e.args[i] ?? []));
            return e.name.endsWith('-at') ? { ...value, several: true } : value;
        }
        if (e.name === 'pulldata') return { sources: [{ of: 'file' }] };
        if (WITHOUT_CODE.test(e.name)) return NO_CODE;
        const texts = e.args.map((x) => fixed.get(bare(x)));
        // Answers with a space between them are like those to a question with several.
        if (e.name === 'join' && texts[0]?.of === 'text' && texts[0].text === ' ')
            return together(e.args.slice(1), () => ({ several: true }));
        const made = madeBy(e.name, texts);
        // The fixed values are in the work already.
        if (made)
            return together(
                e.args.filter((_, i) => !texts[i]),
                () => ({ part: true, made }),
            );
        return together(e.args, (i) => ({ part: true, made: texts[i] ? undefined : made }));
    };
    const link = (sides: readonly (Expression | undefined)[], here: Here, more: Partial<Link> = {}) =>
        links.push({ values: sides.map((side) => (side ? valueOfIt(side, here) : NO_CODE)), ...more });
    /** Whether an answer has a code among others. */
    const among = (answers: Expression | undefined, code: Expression | undefined, here: Here) => {
        link([answers, code], here, { several: true });
        // Phones take a number here only as a text.
        for (const x of links.at(-1)!.values[1]!.sources)
            if (x.of === 'text' && x.written) x.written.isText = true;
    };
    const look = (e: Expression, here: Here): void => {
        switch (e.kind) {
            case 'constant':
                return;
            case 'minus':
                return look(e.of, here);
            case 'brackets':
                return look(e.inside, here);
            case 'binary': {
                look(e.left, here);
                look(e.right, here);
                if (/^!?=$/.test(e.operator)) link([e.left, e.right], here);
                else if (BY_SIGN[e.operator]) link([e.left, e.right], here, { by: e.operator });
                return;
            }
            case 'call': {
                const { name, args } = e;
                for (const part of args) look(part, here);
                const [first, second, third] = args;
                if (name === 'selected' || name === 'is-selected') among(first, second, here);
                else if (name === 'item-present') among(second, third, here);
                else if (name === 'choice-label') link([first, second], here);
                else if (name === 'jr:choice-name' && first) {
                    const asked = /^\$\{\s*([^}\s]*)\s*\}$/.exec(
                        (second && literal(bare(second))) ?? '',
                    )?.[1];
                    if (asked) links.push({ values: [valueOfIt(first, here), { sources: [answer(asked)] }] });
                } else if (name === 'pulldata' && args[3])
                    links.push({ values: [{ sources: [{ of: 'file' }] }, valueOfIt(args[3], here)] });
                else if (BY_NAME[name] && args.some((x) => fixed.has(bare(x))))
                    link([first, second], here, { by: name });
                return;
            }
        }
        if (e.head) look(e.head, here);
        const list = listOf(e);
        let last: string | null = null;
        for (const step of e.steps) {
            if (typeof step === 'string') {
                if (/^[^/.@*]/.test(step)) last = names.get(step) ?? step;
                continue;
            }
            look(
                step,
                list !== null
                    ? { dot: OTHER, name: (key) => ({ of: 'column', list, key }) }
                    : { dot: last ? answer(last) : here.dot, name: answer },
            );
        }
    };
    look(tree, top);
    return { links, value: valueOfIt(tree, top) };
}

const readings = new WeakMap<SheetRow, Map<string, Reading>>();
/** What the cell of a row says. Most rows stay as they are when a form changes. */
function reading(row: SheetRow, key: string, text: string): Reading {
    let own = readings.get(row);
    if (!own) readings.set(row, (own = new Map()));
    const name = `${key}\n${text}`;
    let found = own.get(name);
    if (!found) {
        // The words of a start value. Whether it is a formula, one sees at these signs.
        if (key === 'default' && !/[${}'"()]/.test(text)) {
            const written = { text, from: 0, to: text.length, mark: '', plain: true };
            found = { links: [], value: { sources: [{ of: 'text', text, written }] } };
        } else found = readFormula(text, key === 'choice_filter');
        own.set(name, found);
    }
    return found;
}

// What the values of the whole form are --------------------------------------------------------------------------

/** What a value can be in the end, once it is known what each question asks and what each calculation gives. */
type Origin = Way &
    (
        | { of: 'text'; text: string; written?: Written }
        /** The codes of a list, for the column "name", or what else its choices have. */
        | { of: 'list'; id: string; role: ChoiceRole; list: string; key: string }
        | { of: 'file' }
        | { of: 'other' }
    );
type Listed = Origin & { of: 'list' };
/** On the way there: an origin, or the row of a question whose answer it is. */
type Step = Origin | (Way & { of: 'row'; at: number });

/** A place of the form where values are compared. */
interface Use {
    role: 'survey' | 'settings' | 'entities';
    /** The row and the column of the cell, counted from 0. */
    at: number;
    i: number;
    key: string;
    /** What each of the two values can be; one alone in a formula that nobody can read. */
    sides: readonly (readonly Origin[])[];
    /** All of it. */
    origins: readonly Origin[];
    /** One of the values can hold several codes. */
    several: boolean;
    by?: string | undefined;
}

const placeOf = ({ role, at, i }: Use): string => [role, at, i].join();
const isSeveral = (x: Origin): boolean => x.of === 'list' && !!x.several;
const listOrigin = (role: ChoiceRole, list: string, key = 'name'): Listed => ({
    of: 'list',
    id: [role, list, key].join('\n'),
    role,
    list,
    key,
});
/** What tells one origin from another. */
const nameOf = (x: Step): string =>
    [
        x.of,
        x.of === 'list' ? x.id : x.of === 'text' ? x.text : x.of === 'row' ? x.at : '',
        !!x.several,
        !!x.part,
        x.made === null || x.made?.call,
    ].join('\n');

/** What the questions of a form ask, by their names: also those in the blocks of KoboToolbox. */
class Questions {
    private readonly rows = new Map<string, number[]>();
    /** The list of the block that a row is in. */
    private readonly blocks = new Map<number, string>();
    /** The names behind those of the lines of a matrix: cow_number. */
    private readonly inMatrix = new Map<string, number[]>();
    /** What is known already of the rows. */
    private readonly known = new Map<number, readonly Origin[]>();
    private readonly first = new Map<number, readonly Step[]>();

    constructor(private readonly survey: Sheet) {
        const put = (to: Map<string, number[]>, name: string, at: number) =>
            to.set(name, [...(to.get(name) ?? []), at]);
        for (const block of outlineOf({ schema: 'obhijatra-workbook/1', sheets: [survey] }).all) {
            if (block.kind !== 'block') continue;
            const own = BLOCK_LISTS.map((key) => this.cell(block.row, key)).find(Boolean) ?? '';
            for (let at = block.row + 1; at < block.last; at++)
                if (block.type === 'begin_kobomatrix') put(this.inMatrix, this.cell(at, 'name'), at);
                else this.blocks.set(at, own);
        }
        survey.rows.forEach((row, at) => {
            const name = valueOf(survey, row, 'name');
            if (name && !isYes(valueOf(survey, row, 'disabled'))) put(this.rows, name, at);
        });
    }

    cell(at: number, key: string): string {
        return valueOf(this.survey, this.survey.rows[at], key);
    }

    /**
     * What the answer to the question in this row can be, each of it once. Calculations ask for each other, often more
     * than once and sometimes in a circle; so every row is gone through once, and not each time that it is asked for.
     */
    answers(at: number): readonly Origin[] {
        let known = this.known.get(at);
        if (!known) {
            const found = new Map<string, Origin>();
            const seen = new Set<string>();
            const steps: Step[] = [{ of: 'row', at }];
            for (const step of steps) {
                const name = nameOf(step);
                if (step.of !== 'row') {
                    if (!found.has(name)) found.set(name, step);
                } else if (!seen.has(name)) {
                    seen.add(name);
                    for (const x of this.known.get(step.at) ?? this.stepsAt(step.at))
                        steps.push(onward(step, x));
                }
            }
            this.known.set(at, (known = [...found.values()]));
        }
        return known;
    }

    /** The choices that the question in this row has; null when it is none with choices. */
    listAt(at: number): readonly Origin[] | null {
        return this.choicesAt(at) && this.answers(at);
    }

    resolve(value: Value, at: number): readonly Origin[] {
        return this.stepsOf(value, at).flatMap((step) =>
            step.of === 'row' ? this.answers(step.at).map((x) => onward(step, x)) : step,
        );
    }

    /** Where the answer in this row comes from, as far as the row itself says. */
    private stepsAt(at: number): readonly Step[] {
        const known = this.first.get(at);
        if (known) return known;
        const text = this.cell(at, 'calculation');
        const value = text && reading(this.survey.rows[at]!, 'calculation', text).value;
        const all = this.choicesAt(at) ?? (value ? this.stepsOf(value, at) : [OTHER]);
        const steps = all.map((x): Step => {
            if (x.of !== 'text') return x;
            // What is written in another formula than the one that asks for it cannot change with it.
            const { written: _, ...own } = x;
            return own;
        });
        this.first.set(at, steps);
        return steps;
    }

    private choicesAt(at: number): readonly Step[] | null {
        const { type, list } = readType(this.cell(at, 'type'));
        if (type === 'select_one_external') return [listOrigin('external_choices', list)];
        if (type.endsWith('_from_file')) return [{ of: 'file' }];
        const several = type === 'select_multiple' || type === 'rank';
        if (type !== 'select_one' && !several) {
            const own = this.blocks.get(at);
            return own ? [listOrigin('choices', own)] : null;
        }
        const name = /^\$\{([^}]*)\}$/.exec(list)?.[1];
        if (name) return this.rowsOf(name);
        const own = { ...listOrigin('choices', list), several };
        // With search() of SurveyCTO the choices come from a file as well.
        return this.cell(at, 'appearance').includes('search(') ? [own, OTHER] : [own];
    }

    private stepsOf({ sources }: Value, at: number): readonly Step[] {
        return sources.flatMap((source): readonly Step[] => {
            const on = (steps: readonly Step[]) => steps.map((x) => onward(source, x));
            switch (source.of) {
                case 'text':
                case 'file':
                case 'other':
                    return [source];
                case 'itself':
                    return on([{ of: 'row', at }]);
                case 'answer':
                    return on(this.rowsOf(source.name));
            }
            const { list, key } = source;
            if (list !== null) return on([listOrigin('choices', list, key)]);
            // Choices that come from the answers in a repeat have the questions in it for columns.
            if (/^\S+\s+\$\{/.test(this.cell(at, 'type'))) return on(this.rowsOf(key));
            const own = this.choicesAt(at)?.[0];
            return on(own?.of === 'list' ? [listOrigin(own.role, own.list, key)] : own ? [own] : []);
        });
    }

    private rowsOf(name: string): readonly Step[] {
        const rows =
            this.rows.get(name) ??
            [...this.inMatrix].flatMap(([inner, at]) => (inner && name.endsWith(`_${inner}`) ? at : []));
        return rows.length ? rows.map((at) => ({ of: 'row', at })) : [OTHER];
    }
}

function usesIn(sheet: Sheet, role: Use['role'], questions: Questions): Use[] {
    const places = formulaPlaces(sheet);
    return sheet.rows.flatMap((row, at) =>
        places.flatMap(({ i, key }): Use[] => {
            const text = textOf(row.cells[i]);
            if (!text) return [];
            const { links, value } = reading(row, key, text);
            const place = { role, at, i, key };
            const uses = links.map(({ values, several = false, by }): Use => {
                const sides = values.map((x) => questions.resolve(x, role === 'survey' ? at : -1));
                const origins = sides.flat();
                const isWide = several || values.some((x) => x.several) || origins.some(isSeveral);
                return { ...place, sides, origins, several: isWide, by };
            });
            // What a question with choices is given is one of them.
            const isGiven = role === 'survey' && (key === 'default' || key === 'calculation');
            const own = isGiven ? questions.listAt(at) : null;
            if (own) {
                const sides = [own, questions.resolve(value, at)];
                uses.push({ ...place, sides, origins: sides.flat(), several: own.some(isSeveral) });
            }
            return uses.filter(({ origins }) => origins.some(({ of }) => of === 'list'));
        }),
    );
}

interface About {
    uses: readonly Use[];
    /** The columns that have the codes of the list, itself first, by their Origin.id. */
    columns: ReadonlyMap<string, Listed>;
}
interface Known {
    others: readonly (Sheet | undefined)[];
    questions: Questions;
    own: readonly Use[];
    uses: readonly Use[];
    lists: Map<string, About>;
}
const known = newest((survey: Sheet): Known => {
    const questions = new Questions(survey);
    const own = usesIn(survey, 'survey', questions);
    return { others: [], questions, own, uses: own, lists: new Map() };
});

/** Every place where the codes of a list are compared with something. */
function aboutList(book: Workbook, list: string): About {
    const survey = sheetOf(book, 'survey');
    const first = listOrigin('choices', list);
    if (!survey) return { uses: [], columns: new Map([[first.id, first]]) };
    const all = known(survey);
    const roles = ['settings', 'entities'] as const;
    const others = roles.map((role) => sheetOf(book, role));
    if (others.some((sheet, i) => sheet !== all.others[i])) {
        const more = others.flatMap((sheet, i) => (sheet ? usesIn(sheet, roles[i]!, all.questions) : []));
        Object.assign(all, { others, uses: [...all.own, ...more], lists: new Map() });
    }
    let found = all.lists.get(list);
    if (!found) {
        const columns = new Map([[first.id, first]]);
        // A column that is compared with such a one has the codes too.
        for (let before = 0; before < columns.size;) {
            before = columns.size;
            for (const { origins, by } of all.uses)
                if (!by && origins.some((x) => x.of === 'list' && !x.part && columns.has(x.id)))
                    for (const x of origins)
                        if (x.of === 'list' && !x.part && x.key !== 'name' && !TRANSLATED.includes(x.key))
                            columns.set(x.id, x);
        }
        const idsIn = ({ origins }: Use) => origins.flatMap((x) => (x.of === 'list' ? x.id : []));
        const uses = all.uses.filter((use) => idsIn(use).some((id) => columns.has(id)));
        // A column with several codes in a cell has them wherever it is asked for.
        const several = new Set(uses.filter((use) => use.several && !use.by).flatMap(idsIn));
        several.delete(first.id);
        const isWide = (use: Use) => idsIn(use).some((id) => columns.has(id) && several.has(id));
        all.lists.set(
            list,
            (found = { columns, uses: uses.map((use) => (isWide(use) ? { ...use, several: true } : use)) }),
        );
    }
    return found;
}

// One code -------------------------------------------------------------------------------------------------------

interface Texts {
    whole: ReadonlySet<string>;
    words: ReadonlySet<string>;
}
const columnTexts = newest<Sheet, Map<string, Texts>>(() => new Map());
/** What the choices of a list have in a column, as a whole and word by word. */
function textsOf(book: Workbook, { id, role, list, key }: Listed): Texts {
    const sheet = sheetOf(book, role);
    if (!sheet) return { whole: new Set(), words: new Set() };
    const all = columnTexts(sheet);
    let found = all.get(id);
    if (!found) {
        const choices = listsOf(book, role).get(list)?.choices ?? [];
        const texts = choices.map(({ row }) => straight(valueOf(sheet, sheet.rows[row], key)));
        found = { whole: new Set(texts), words: new Set(texts.flatMap((text) => text.split(/\s+/))) };
        all.set(id, found);
    }
    return found;
}

/** Compared with this, a value is only asked whether it is there. */
const isNothing = (x: Origin): boolean =>
    x.of === 'text' && (!x.text || (isNumber(x.written) && !Number(x.text)));
const isNumber = (written: Written | undefined): boolean => !!written && !written.mark && !written.plain;
/** Whether a fixed value is a code, or has it among others. */
const isCode = (text: string, code: string, several: boolean, written?: Written): boolean =>
    text === code ||
    (isNumber(written) && Number(text) === numberOf(code)) ||
    (several && text.split(/\s+/).includes(code));

/** Which code becomes which. */
type Changes = ReadonlyMap<string, string>;

/**
 * The codes of a list and all that is compared with them, for one code of the form as it still is. The code, and those
 * in `changes`, are given with straight quotes.
 */
class Code {
    /** Without the columns that have the codes of something else too: these cannot change. */
    readonly columns: ReadonlyMap<string, Listed>;
    readonly uses: readonly Use[];
    private readonly to: string;
    /** Many questions compare the same with each other. */
    private readonly compared = new Map<string, boolean>();

    constructor(
        private readonly book: Workbook,
        private readonly list: string,
        private readonly code: string,
        private readonly changes: Changes = new Map(),
    ) {
        this.to = changes.get(code) ?? code;
        const { uses, columns } = aboutList(book, list);
        this.uses = uses;
        // What is in a file cannot change either.
        this.columns = new Map([...columns].filter(([, x]) => this.isList(x) || !this.isInFile(x)));
        for (;;) {
            const torn = uses.flatMap((use) =>
                use.sides.flatMap((side, i) =>
                    side.flatMap((x) => (!use.by && !x.part && this.isTorn(x, i, use) ? x.id : [])),
                ),
            );
            if (!torn.length) return;
            this.columns = new Map([...this.columns].filter(([id]) => !torn.includes(id)));
        }
    }

    private isAbout({ origins }: Use): boolean {
        return origins.some((x) => this.isOwn(x));
    }

    /** What the value on one side is compared with. */
    private readonly facing = ({ sides }: Use, i: number): readonly Origin[] => sides[1 - i] ?? sides[i]!;

    private isTorn(x: Origin, i: number, use: Use): x is Listed {
        return this.isOwn(x) && !this.isList(x) && this.facing(use, i).some((y) => this.isFixed(y, use));
    }

    /** Whether it has the old code or the new one, and does not change along: another list, or a file. */
    private isFixed(x: Origin, use: Use): boolean {
        if (this.isOwn(x) || (x.of === 'text' && x.written)) return false;
        return this.isInFile(x) || this.holds(x, use) || this.holds(x, use, this.to);
    }

    /** Fixed values that mean the choice with this code, where it is certain that they do. */
    written(use: Use): Written[] {
        const { origins, sides, by } = use;
        const isSure = !by && !origins.some((x) => x.of === 'other' || (this.isOwn(x) && x.part));
        if (!isSure || !this.isAbout(use)) return [];
        const isMeant = (x: Origin) => x.of === 'text' && !!x.written && this.holds(x, use);
        const isMixed = sides.some(
            (side, i) =>
                side.some((x) => this.isOwn(x) || isMeant(x)) &&
                this.facing(use, i).some((y) => this.isFixed(y, use)),
        );
        return isMixed ? [] : origins.flatMap((x) => (isMeant(x) && x.of === 'text' ? x.written! : []));
    }

    /** Whether something goes by this code, in the form as it is. */
    isUsedIn(use: Use): boolean {
        return this.isAbout(use) && use.origins.some((x) => !this.isList(x) && this.holds(x, use));
    }

    /** Whether a place can come out differently with the other code, and cannot follow. */
    isLeft(use: Use): boolean {
        return use.sides.some((side, i) =>
            side.some((x) =>
                x.of === 'text' ? this.isMet(x, i, use) : this.isMoved(x, use) && this.differs(x, i, use),
            ),
        );
    }

    /** Whether a fixed value has the new code already, and is compared with one that only gets it now. */
    private isMet(x: Origin, i: number, use: Use): boolean {
        if (this.changes.has(this.to) || !this.holds(x, use, this.to)) return false;
        const written = this.written(use);
        return this.facing(use, i).some((y) => y.of === 'text' && !!y.written && written.includes(y.written));
    }

    /** Whether a comparison can come out in another way for what is this code now and the other one afterwards. */
    private differs(x: Listed, i: number, use: Use): boolean {
        const { by, several } = use;
        const { code, to } = this;
        const others = this.facing(use, i);
        const { made } = x;
        if (made && !this.changesIn(made, isSeveral(x))) return false;
        // Whether there is an answer at all does not depend on the code. All else can.
        if (made === null || (made && isSeveral(x))) return !others.length || !others.every(isNothing);
        const [before, after] = made ? [made.of(code), made.of(to)] : [code, to];
        const isJoined = !!x.part && !made;
        return (others.length ? others : [OTHER]).some((y: Origin): boolean => {
            const isFile = this.isInFile(y);
            // Of several answers together nobody knows what a piece or the length is.
            const read = !y.part ? (text: string) => text : isSeveral(y) ? undefined : y.made?.of;
            if (y.of === 'file' || y.of === 'other' || isFile || !read || (isJoined && y.of === 'list')) {
                if (by) return !Object.is(numberOf(before), numberOf(after));
                if (y.of === 'text')
                    return (
                        !x.part && !isNumber(y.written) && !!y.text && this.some((it) => it.includes(y.text))
                    );
                // What people type can be anything, but is seldom a code.
                return isFile || x.part === true || y.of === 'list';
            }
            if (y.of === 'list') {
                if (by || made || y.part) return this.differsIn(y, read, before, after, i, use);
                return this.isOwn(y) ? this.hadBoth(y, use) : this.isFixed(y, use);
            }
            const text = read(straight(y.text));
            if (by) {
                const is = this.comparing(by, i);
                return is(before, text) !== is(after, text) || ((several || isJoined) && this.isWordIn(text));
            }
            if (isJoined) return this.some((it) => text.includes(it));
            if (made || y.part) {
                const [was, is] = [before, after].map((one) => isCode(text, one, several, y.written));
                return was !== is;
            }
            if (this.holds(y, use)) return !this.written(use).length || this.hadBoth(x, use);
            return this.holds(y, use, to) && !(!!y.written && this.changes.has(to));
        });
    }

    /** The same for all that a list has in a column. */
    private differsIn(
        y: Listed,
        made: (text: string) => string,
        before: string,
        after: string,
        i: number,
        use: Use,
    ): boolean {
        const { by, several } = use;
        const name = [before, after, nameOf(y), i, by, several].join('\n');
        let differs = this.compared.get(name);
        if (differs === undefined) {
            const is = this.comparing(by, i);
            // Those of this list change at the same time.
            const next = (text: string) => (this.isOwn(y) ? (this.changes.get(text) ?? text) : text);
            // Or there is no answer.
            const texts = ['', ...textsOf(this.book, y)[several && !y.part ? 'words' : 'whole']];
            differs = texts.some((text) => is(before, made(text)) !== is(after, made(next(text))));
            this.compared.set(name, differs);
        }
        return differs;
    }

    /** How the value on side `i` is compared with the other one. */
    private comparing(by: string | undefined, i: number): (text: string, other: string) => boolean {
        const is = BY_SIGN[by ?? ''] ?? BY_NAME[by ?? ''] ?? ((text, other) => text === other);
        return i ? (text, other) => is(other, text) : is;
    }

    /** Whether a piece comes out differently with the other code. */
    private changesIn({ of }: Made, several: boolean): boolean {
        const forms = (code: string) => (several ? [code, `${code} -`, `- ${code}`] : [code]);
        const next = forms(this.to);
        return forms(this.code).some((text, n) => of(text) !== of(next[n]!));
    }

    /** Whether something is true of the old code or the new one. */
    private some(is: (code: string) => boolean): boolean {
        return is(this.code) || is(this.to);
    }

    /** Whether one of them is a word of a text that has more. */
    private isWordIn(text: string): boolean {
        const isApart = (sign: string | undefined) => !sign || !/[\p{L}\p{M}\p{N}_]/u.test(sign);
        return this.some((code) => {
            const at = text.indexOf(code);
            return at >= 0 && text !== code && isApart(text[at - 1]) && isApart(text[at + code.length]);
        });
    }

    private isOwn(x: Origin): x is Listed {
        return x.of === 'list' && this.columns.has(x.id);
    }

    /** Whether it has this code and will have the other one. */
    private isMoved(x: Origin, use: Use): x is Listed {
        return this.isOwn(x) && (this.isList(x) || this.holds(x, use));
    }

    /** Whether a column that changes along has the new code already, which then means this choice too. */
    private hadBoth(x: Listed, use: Use): boolean {
        return !this.isList(x) && !this.changes.has(this.to) && this.holds(x, use, this.to);
    }

    isList(x: Origin): boolean {
        return x.of === 'list' && x.role === 'choices' && x.list === this.list && x.key === 'name';
    }

    private isInFile(x: Origin): boolean {
        return x.of === 'file' || (x.of === 'list' && !listsOf(this.book, x.role).has(x.list));
    }

    /** Whether a code is among what a value can be: as a whole, or as one of several. */
    private holds(x: Origin, { several }: Use, code = this.code): boolean {
        if (x.of === 'list') return textsOf(this.book, x)[several ? 'words' : 'whole'].has(code);
        return x.of === 'text' && !x.part && isCode(straight(x.text), code, several, x.written);
    }
}

/** A text with other codes in it: one is all of it, or some are its words. */
const swap = (text: string, to: Changes): string =>
    to.get(straight(text)) ?? text.replace(/\S+/g, (word) => to.get(straight(word)) ?? word);

/** A number that a formula can have without quotes. */
const isPlainNumber = (text: string): boolean => /^-?(?:0|[1-9]\d{0,14})$/.test(text);

/** Whether a rule, a filter or a start value goes by a code of a list. Then it cannot change by itself. */
export function isUsed(book: Workbook, list: string, code: string): boolean {
    const its = new Code(book, list, straight(code));
    return its.uses.some((use) => its.isUsedIn(use));
}

/** Codes that were changed, and the formulas that may come out differently since. */
export interface Left {
    codes: string[];
    spots: Spot[];
}

/**
 * The form with other codes for choices wherever these choices are meant, all at once, because one can take the code
 * that another one had. The choices themselves are not changed here. What is `left` could not follow, or means something
 * else now: a code is compared in another way than "the same", or with something that has the old code or the new one
 * too and does not change, such as another list.
 */
export function withCodes(book: Workbook, list: string, changes: Changes): { book: Workbook; left: Left } {
    const cells = new Map<
        string,
        { use: Use; places: Map<number, { its: Written; to: Map<string, string> }> }
    >();
    const columns = new Map<string, { column: Listed; several: boolean; to: Map<string, string> }>();
    const codes: string[] = [];
    const left = new Map<string, Use>();
    const all = new Map(Array.from(changes, ([old, to]) => [straight(old), straight(to)]));
    for (const [old, to] of changes) {
        const from = straight(old);
        const its = new Code(book, list, from, all);
        const stay = its.uses.filter((use) => its.isLeft(use));
        if (stay.length) codes.push(old);
        for (const use of stay) left.set(placeOf(use), use);
        for (const use of its.uses) {
            for (const written of its.written(use)) {
                const name = placeOf(use);
                if (!cells.has(name)) cells.set(name, { use, places: new Map() });
                const { places } = cells.get(name)!;
                if (!places.has(written.from)) places.set(written.from, { its: written, to: new Map() });
                places.get(written.from)!.to.set(from, to);
            }
            for (const x of use.origins) {
                if (x.of !== 'list' || !its.columns.has(x.id) || its.isList(x)) continue;
                if (!columns.has(x.id)) columns.set(x.id, { column: x, several: use.several, to: new Map() });
                columns.get(x.id)!.to.set(from, to);
            }
        }
    }
    let next = book;
    for (const { use, places } of cells.values()) {
        const cell = textOf(sheetOf(book, use.role)!.rows[use.at]!.cells[use.i]);
        const text = [...places.values()]
            .sort((a, b) => b.its.from - a.its.from)
            .reduce(
                (now, { its, to }) => now.slice(0, its.from) + written(its, cell, to) + now.slice(its.to),
                cell,
            );
        next = withCell(next, use.role, use.at, use.i, text);
    }
    for (const { column, several, to } of columns.values()) {
        const { role, list: other, key } = column;
        const sheet = sheetOf(book, role);
        for (const { row } of listsOf(book, role).get(other)?.choices ?? []) {
            const text = valueOf(sheet!, sheet!.rows[row], key);
            const changed = several ? swap(text, to) : (to.get(straight(text)) ?? text);
            if (changed !== text) next = withValue(next, role, row, key, changed);
        }
    }
    const items = outlineOf(book).all;
    const spots = Array.from(left.values(), ({ role, at, key }) => ({
        role,
        // A row inside a block of KoboToolbox is no item: the block is the one before it.
        ...(role === 'survey' && { id: items.findLast(({ row }) => row <= at)!.id }),
        key,
    }));
    return { book: next, left: { codes, spots } };
}

/** What stands in the place of a fixed value then. */
function written({ from, to, mark, text, plain, isText }: Written, cell: string, changes: Changes): string {
    if (plain) return swap(cell.slice(from, to), changes);
    const code = straight(swap(text, changes));
    if (!mark && !isText && isPlainNumber(code)) return code;
    return mark && !code.includes(mark) ? `${mark}${code}${mark}` : quote(code);
}
