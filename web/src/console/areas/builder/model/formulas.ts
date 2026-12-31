// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Sheet, Workbook } from '@/converter/types';
import type { Expression } from '@/engine/xpath';
import { plain } from '@/lib/search';
import { neverBegins } from './begins';
import { allOf, asWritten, astrayIn, numberedIn, placeOf, repeatsOf, stepsIn } from './entries';
import { type List, listsOf } from './lists';
import { FILLED_IN_BY_THE_FORM, hasAnswer, isInside, type Item, outlineOf } from './outline';
import { bare, literal, NAME, REFERENCE, scan, straight, type Token } from './scan';
import { columnsOf, sheetOf, textOf, valueOf } from './sheets';

// What can be said about a formula while somebody types it: what is wrong with it, and what could come next. The
// converter has the last word on both (converter/…/check_sheets.py); its codes are used here where it has one.

/** Whether a formula can be read at all, right or wrong. */
export const isReadable = (text: string): boolean => scan(text).parsed() !== null;

/**
 * The functions that both ways of filling in a form know, the most useful first. What each does is in
 * strings/builder_rules.*.json: fn_<name>.
 */
export const FUNCTIONS: readonly string[] = (
    'if selected count-selected today now int round number sum count min max coalesce concat join once not ' +
    'string-length regex contains starts-with ends-with substr substring-before substring-after ' +
    'normalize-space translate string jr:choice-name selected-at indexed-repeat position pulldata format-date ' +
    'format-date-time date date-time decimal-date-time decimal-time distance area abs pow sqrt log log10 exp ' +
    'exp10 sin cos tan asin acos atan atan2 pi random uuid digest checklist weighted-checklist ' +
    'count-non-empty boolean boolean-from-string true false instance current randomize jr:itext base64-decode'
).split(' ');
/** Nothing belongs between their brackets. */
const ALONE = new Set(['today', 'now', 'true', 'false', 'pi', 'random', 'uuid', 'current']);
/**
 * Known as well, but not offered: those that only one of the two ways knows, and those of SurveyCTO, which the
 * converter writes in other words.
 */
const ALSO_KNOWN = new Set([
    ...FUNCTIONS,
    ...(
        'depend enclosed-area extract-signed geofence intersects is-selected property version ' +
        'choice-label count-if count-items distance-between empty index item-at item-present join-if linebreak ' +
        'lower max-if min-if short-geopoint sum-if upper username'
    ).split(' '),
]);
/** How many values stand between the brackets, at least and at most. A function that takes any number is left out. */
const VALUES = new Map(
    Object.entries({
        '0 0': 'today now true false pi random current',
        '0 1': 'string-length normalize-space position uuid',
        '1 1':
            'number string int sum count not once boolean boolean-from-string date date-time decimal-date-time ' +
            'decimal-time abs sqrt log log10 exp exp10 sin cos tan asin acos atan area count-non-empty ' +
            'count-selected instance jr:itext base64-decode',
        '1 2': 'round randomize',
        '1 Infinity': 'join distance',
        '2 2':
            'selected coalesce selected-at contains starts-with ends-with substring-before substring-after ' +
            'regex pow atan2 format-date format-date-time jr:choice-name',
        '2 3': 'substr digest',
        '2 Infinity': 'checklist weighted-checklist',
        '3 3': 'if translate',
        '3 Infinity': 'indexed-repeat',
        '4 4': 'pulldata',
    }).flatMap(([range, names]) => names.split(' ').map((name) => [name, range.split(' ').map(Number)])),
);
const NOT_FUNCTIONS = new Set('and or div mod node text comment processing-instruction'.split(' '));
/**
 * Whether a function takes all answers of a repeat together at this place between its `n` values, so that what stands
 * there may come from inside one. Most do so only for a single value: apps join or compare several as one answer each,
 * and stop when one of them is many. `many` says whether what the function gives may be many.
 */
function takesMany(name: string, i: number, n: number, many: boolean): boolean {
    switch (name) {
        case 'join':
            return i === 1 && n === 2;
        case 'indexed-repeat':
            return i === 0 || i % 2 === 1;
        case 'checklist':
            return i === 2 && n === 3;
        case 'weighted-checklist':
            return i >= 2 && n === 4;
        case 'geofence':
            return i === 1;
        case 'if':
            return i > 0 && many;
        case 'once':
        case 'depend':
        case 'randomize':
            return i === 0 && many;
    }
    return n === 1 && ALL_OF_ONE.test(name);
}
const ALL_OF_ONE = /^(count|count-non-empty|sum|min|max|concat|position|distance|area|enclosed-area)$/;
/** Those of SurveyCTO look at the entries one by one. The converter writes them with [ ]. */
const EACH = /^(count|sum|min|max|join)-if$/;
/** Without answers or a repeat to go through these cannot be worked out at all, and the form does not open. */
const NEEDS_ANSWERS = /^(count|count-non-empty|sum|position|indexed-repeat)$/;
/** These can give answers as they are. All other functions make something new. */
const PASSES_ON = /^(once|depend|randomize|indexed-repeat|instance|current)$/;

const isMany = (e: Expression): boolean => {
    const its = bare(e);
    if (its.kind !== 'call') return its.kind === 'path';
    if (its.name === 'if') return its.args.slice(1).every(isMany);
    return PASSES_ON.test(its.name) || !ALSO_KNOWN.has(its.name);
};

/** Which of its values a function looks for among the choices. Apps stop when it is a number and not a text. */
const LOOKED_FOR: Record<string, number> = { selected: 1, 'is-selected': 1, 'item-present': 2 };
const GIVES_NUMBER =
    /^(number|int|round|abs|count|count-non-empty|count-selected|sum|min|max|position|index|string-length)$/;

/** The types whose answer is a number. */
const NUMBERS = /^(integer|decimal|range)$/;

/** Whether this is a number whatever people answer. */
function isNumber(e: Expression): boolean {
    const its = bare(e);
    if (its.kind === 'constant') return literal(its) === null;
    if (its.kind === 'binary') return /^([-+*]|div|mod)$/.test(its.operator);
    return its.kind === 'minus' || (its.kind === 'call' && GIVES_NUMBER.test(its.name));
}

/** What is worked out before the question is answered, so that it cannot wait for the answer. */
const BEFORE_ANSWER = new Set(['calculation', 'relevant', 'read_only', 'required']);
/** Worked out whenever something it uses changes, wherever that stands. */
const ANYWHERE = new Set(['calculation', 'create_if', 'update_if', 'entity_id', 'label', 'instance_name']);

export interface FormulaProblem {
    /** As in problem_<code> of the converter's wording. */
    code:
        | 'reference_broken'
        | 'reference_unknown'
        | 'reference_ambiguous'
        | 'reference_to_itself'
        | 'expression_quote_open'
        | 'expression_operator'
        | 'expression_character'
        | 'expression_bracket_open'
        | 'expression_bracket_extra'
        | 'expression_unreadable'
        | 'function_unknown'
        | 'function_values_missing'
        | 'function_values_extra'
        | 'values_joined'
        | 'text_counted'
        | 'choice_gone'
        | 'name_without_braces'
        | 'filter_column_unknown'
        | 'inside'
        | 'later'
        | 'other_repeat'
        | 'brackets_in_repeat'
        | 'brackets_two_answers'
        | 'brackets_with_itself'
        | 'brackets_with_itself_unclear'
        | 'answers_calculated'
        | 'answers_compared'
        | 'not_in_repeat'
        | 'selected_number'
        | 'selected_number_answer'
        | 'never_begins';
    /** Where in the text, counted from 0. */
    at?: number;
    name?: string;
    /** The code that the question of this name does not have. */
    choice?: string;
    /** How many values a function is given, and how many it needs. */
    given?: number;
    needed?: number;
    /** How it could be written instead. */
    example?: string;
    /** Another way to write it, for another meaning. */
    other?: string;
    /** The form works with it, but probably not as it is meant. */
    warning?: boolean;
}

/** The first thing that is wrong with a formula, see formulaProblems(). */
export const checkFormula = (...args: Parameters<typeof formulaProblems>): FormulaProblem | null =>
    formulaProblems(...args)[0] ?? null;

/**
 * What is wrong with a formula in this column of a question: its first mistake, or without one all that is probably
 * not as it is meant. An `id` that no question has means the end of the form, outside of every repeat.
 */
export function formulaProblems(
    text: string,
    book: Workbook,
    id: number,
    column = 'relevant',
): readonly FormulaProblem[] {
    const own = outlineOf(book).byId.get(id);
    // What is written instead has to work at the same place.
    return problemsIn(text, book, id, column).map((problem) =>
        problem.example
            ? { ...problem, example: astrayIn(problem.example, book, own, column).right }
            : problem,
    );
}

function problemsIn(text: string, book: Workbook, id: number, column: string): readonly FormulaProblem[] {
    if (!text.trim()) return [];
    const { tokens, names, parsed } = scan(text);
    const broken = unreadable(tokens);
    if (broken) return [broken];
    const tree = parsed();
    if (!tree) return [{ code: 'expression_unreadable' }];
    const calls = tokens.filter((token) => token.kind === 'call' && !NOT_FUNCTIONS.has(token.text));
    for (const token of calls)
        if (!ALSO_KNOWN.has(token.text))
            return [{ code: 'function_unknown', at: token.at, name: token.text }];

    const outline = outlineOf(book);
    const own = outline.byId.get(id);
    const uses = usesIn(tree, names, book);
    for (const [i, { name, args }] of uses.calls.entries()) {
        const [least, most] = VALUES.get(name) ?? [0, Infinity];
        const problem = { at: calls[i]!.at, name, given: args.length };
        if (args.length < least!) return [{ code: 'function_values_missing', ...problem, needed: least! }];
        if (args.length > most!) return [{ code: 'function_values_extra', ...problem, needed: most! }];
    }
    const references = tokens.filter((token) => token.kind === 'reference');
    const actsLater = column === 'calculation' && !!own && !!cell(book, own, 'trigger');
    const waits = !!own && BEFORE_ANSWER.has(column) && !actsLater;
    // "One more as long as the last one says so" counts what is there already. A single answer from inside the repeat
    // is never there, because the repeat would not have begun.
    const decides = (word: string) =>
        column === 'relevant' ||
        (column === 'repeat_count' &&
            standsAlone(uses.single.get(word)) &&
            uses.calculated?.compared?.word !== word);
    const found = [...names].map(([word, written], i): FormulaProblem | null => {
        const at = references[i]!.at;
        const saved = written.startsWith('last-saved#');
        const name = written.slice(saved ? 11 : 0);
        const items = (outline.byName.get(name) ?? []).filter((item) => !item.disabled);
        if (!items.length)
            return isMadeByConverter(name, book) ? null : { code: 'reference_unknown', at, name };
        if (items.length > 1) return { code: 'reference_ambiguous', at, name };
        const item = items[0]!;
        if (saved || !own) return null;
        if (waits && item === own) return { code: 'reference_to_itself', at, name };
        if (isInside(item, own) && decides(word)) return { code: 'inside', at, name };
        return null;
    });
    const wrong = found.find((problem) => problem);
    if (wrong) return [wrong];
    if (uses.calculated) {
        const { call, compared } = uses.calculated;
        const { at, text: name } = calls[call]!;
        if (compared) {
            const counted = countOf(names.get(compared.word)!, compared);
            const example = (own && column === 'repeat_count' && neverBegins(book, own, counted)) || counted;
            return [{ code: 'answers_compared', at, name, example }];
        }
        const example =
            name === 'position'
                ? own && repeatsOf(own.parent).length
                    ? entryOf(placeOf(own, column, book))
                    : 'position(..)'
                : name === 'indexed-repeat'
                  ? 'indexed-repeat(${amount}, ${item}, 1)'
                  : `${name}(\${amount})`;
        return [{ code: 'answers_calculated', at, name, example }];
    }
    if (uses.misplaced) {
        const { call, item } = uses.misplaced;
        const { args } = uses.calls[call]!;
        // The number of each entry stays; the repeats are those around the question, the outermost first.
        const pairs = [...repeatsOf(item)].reverse().map(({ name }, i) => {
            const number = args[2 * i + 2];
            return `, \${${name}}, ${number ? asWritten(number, names) : 1}`;
        });
        const answer = `\${${item.name}}`;
        const example =
            item.kind === 'repeat'
                ? `count(${own && isInside(own, item) ? allOf(item, placeOf(own, column, book)) : answer})`
                : pairs.length
                  ? `indexed-repeat(${answer}${pairs.join('')})`
                  : answer;
        return [{ code: 'not_in_repeat', at: calls[call]!.at, name: item.name, example }];
    }
    /** The question behind a reference, or the one that the formula belongs to. */
    const asked = (word: string): Item | undefined =>
        word === '.' ? own : outline.byName.get(names.get(word)!.replace('last-saved#', ''))?.[0];
    const hints: FormulaProblem[] = [];
    for (const [i, { name, args, inList }] of uses.calls.entries()) {
        /** The question behind a value that is always a number. The answer from the last form is a text. */
        const numeric = (e: Expression): Item | undefined => {
            const word = wordOf(e, names);
            if (!word || (word === '.' && inList) || names.get(word)?.includes('#')) return undefined;
            const item = asked(word);
            const worked = item?.type === 'calculate' && scan(cell(book, item, 'calculation')).parsed();
            return item && (worked ? isNumber(worked) : NUMBERS.test(item.type)) ? item : undefined;
        };
        const place = LOOKED_FOR[name];
        const [among, what] = place ? args.slice(place - 1, place + 1) : [];
        if (!among || !what) continue;
        const item = numeric(what);
        if (!item && !isNumber(what)) continue;
        const [left, right] = [among, what].map((e) => asWritten(e, names));
        const number = constantOf(what);
        const text = number === null ? `string(${right})` : `'${number}'`;
        const before = place === 2 ? `${asWritten(args[0]!, names)}, ` : '';
        // Nor can apps look for a text in a number.
        const example = numeric(among) ? `${left} = ${right}` : `${name}(${before}${left}, ${text})`;
        const { at } = calls[i]!;
        if (!item) return [{ code: 'selected_number', at, name, example }];
        hints.push({ code: 'selected_number_answer', at, name: item.name, example });
    }
    if (waits && uses.itself) {
        const at = tokens.find((token) => token.text === '.')?.at ?? 0;
        return [{ code: 'reference_to_itself', at, name: own.name }];
    }

    const begins = own && column === 'repeat_count' && neverBegins(book, own, text);
    if (begins) hints.push({ code: 'never_begins', example: begins });
    for (const word of uses.words) {
        const at = tokens.find((token) => token.kind === 'name' && token.text === word)?.at ?? 0;
        if (column !== 'choice_filter') hints.push({ code: 'name_without_braces', at, name: word });
        else if (own && hasColumn(book, own, word) === false)
            hints.push({ code: 'filter_column_unknown', at, name: word });
    }
    const words = [...names.keys()];
    const apart = new Set<string>();
    [...names].forEach(([word, written], i) => {
        const single = uses.single.get(word);
        // Of ${repeat}/name it is the last one that is meant.
        const item = single?.item ?? outline.byName.get(written)?.[0];
        if (!item) return;
        const { name } = item;
        const at = references[i]!.at;
        if (single && !isInReach(item, own, column, single)) {
            apart.add(word);
            const picked = [...single.picked, ...repeatsOf(item).slice(0, 1)];
            const isOne = isInReach(item, own, column, { ...single, picked });
            hints.push({ code: 'other_repeat', at, name, example: togetherWith(item, single, isOne) });
        } else if (own && !ANYWHERE.has(column) && item !== own && comesLater(book, item, own))
            hints.push({ code: 'later', at, name });
    });
    const placed = (word: string) => (word === '.' ? {} : { at: references[words.indexOf(word)]!.at });
    // The advice for the number of entries puts these right as well, and what is not in reach comes first.
    for (const { word, with: all, name, example, own: other, entries } of begins
        ? []
        : astrayIn(text, book, own, column).parts) {
        if (all.some((one) => apart.has(one))) continue;
        const said = { ...placed(word), name };
        if (entries && !example)
            hints.push({ code: 'brackets_with_itself_unclear', ...said, other: entries });
        else if (entries) hints.push({ code: 'brackets_with_itself', ...said, example });
        else if (other) hints.push({ code: 'brackets_two_answers', ...said, example, other });
        else hints.push({ code: 'brackets_in_repeat', ...said, example });
    }
    for (const { word, code } of uses.codes) {
        const item = asked(word);
        for (const choice of (item && missingCodes(book, item, code)) ?? [])
            hints.push({ code: 'choice_gone', ...placed(word), name: item!.name, choice });
    }
    for (const { word, sign, sides } of uses.counted) {
        const item = asked(word);
        if (!item || !isInWords(book, item)) continue;
        const [left, right] = sides.map((side) => (names.has(side) ? `\${${names.get(side)}}` : side));
        const example = `concat(${left}, ${sign === '-' ? "' - '" : "' '"}, ${right})`;
        hints.push({ code: 'text_counted', ...placed(word), name: item.name, example });
        break;
    }
    return hints.map((hint) => ({ ...hint, warning: true }));
}

const countOf = (name: string, { sign, with: value }: Compared): string =>
    `count(\${${name}}[. ${sign} ${value}])`;

/**
 * All answers to a question as one value. The function in which it stands is kept where that is possible. `isOne`:
 * one answer is left when an entry of its repeat is picked.
 */
function togetherWith(item: Item, { call = '', filtered, among, compared }: Single, isOne: boolean): string {
    const { kind, type, name } = item;
    if (compared && among.length) return `${countOf(name, compared)} > 0`;
    let all = filtered ?? `\${${name}}`;
    if (kind === 'repeat') return `count(${all})`;
    // For apps an answer is always the first one in its entry. What is meant is the number of the entry.
    if (/\[position\(\) = [^\]]*\]$/.test(all)) {
        all = all.replace(/position\(\)(?=[^[]*$)/, entryOf(item));
        if (isOne) return all;
    }
    if (call === 'min' || call === 'max') return `${call}(${all})`;
    const isCounted = NUMBERS.test(type) || type === 'calculate';
    return isCounted && call !== 'concat' && call !== 'join' ? `sum(${all})` : `join(', ', ${all})`;
}

/** The number of the entry in which a question is: position(..), or position(../..) from within a group. */
function entryOf({ parent }: Item): string {
    let steps = '..';
    for (let up = parent; up && up.kind !== 'repeat'; up = up.parent) steps += '/..';
    return `position(${steps})`;
}

/** What no program could read. */
function unreadable(tokens: readonly Token[]): FormulaProblem | null {
    const open: (Token & { isCall: boolean })[] = [];
    let last: Token | undefined;
    for (const token of tokens) {
        const { kind, text, at } = token;
        if (kind === 'reference' && !REFERENCE.test(text))
            return { code: 'reference_broken', at, name: text };
        if (kind === 'character' && text === '$') return { code: 'reference_broken', at, name: '$' };
        if (kind === 'quote') return { code: 'expression_quote_open', at };
        if (kind === 'operator') return { code: 'expression_operator', at, name: text };
        if (kind === 'character') return { code: 'expression_character', at, name: text };
        if (kind === 'space') continue;
        const isApart = text === ',' && !open.at(-1)?.isCall;
        if (last && endsValue(last) && (isApart || beginsValue(token)))
            return { code: 'values_joined', at, name: text, example: joined(tokens, last, token) };
        if (last && /^\/\/?$/.test(last.text) && beginsValue(token))
            return { code: 'expression_operator', at: last.at, name: last.text };
        if (text === '(' || text === '[') open.push({ ...token, isCall: !!last && isCall(last) });
        last = token;
        if ((text === ')' || text === ']') && open.pop()?.text !== (text === ')' ? '(' : '['))
            return { code: 'expression_bracket_extra', at };
    }
    const unclosed = open.at(-1);
    return unclosed ? { code: 'expression_bracket_open', at: unclosed.at } : null;
}

const isCall = ({ kind, text }: Token): boolean => kind === 'call' && !NOT_FUNCTIONS.has(text);
const isValue = ({ kind }: Token): boolean => kind === 'reference' || kind === 'text' || kind === 'number';
const beginsValue = (token: Token): boolean => isValue(token) || isCall(token) || token.text === '(';
const endsValue = (token: Token): boolean => isValue(token) || token.text === ')' || token.text === ']';

/** Two values as one text: `last` and what stands behind it, with a comma between them or nothing. */
function joined(tokens: readonly Token[], last: Token, token: Token): string {
    const isComma = token.text === ',';
    const next = isComma ? tokens.find(({ kind, at }) => at > token.at && kind !== 'space') : token;
    const [left, right] = [last, next].map((one) => (one && isValue(one) ? one.text : '…'));
    const space = isComma ? "', '" : last.kind === 'text' || next!.kind === 'text' ? '' : "' '";
    return `concat(${[left, space, right].filter(Boolean).join(', ')})`;
}

interface Compared {
    sign: string;
    with: string;
}

/** One reference that has to be a single answer. */
interface Single {
    /** What the path leads to, and what it begins with. */
    item?: Item | undefined;
    start?: Item | undefined;
    /** The function that is given the answer. */
    call?: string | undefined;
    /** With a fixed value. */
    compared?: Compared | undefined;
    /** The path as it is written, if it has [ ]. */
    filtered?: string | undefined;
    /** The repeats of which its [ ] leave one entry. */
    picked: readonly Item[];
    /** What stands in front of the [ ] around it; undefined for what is not known here. */
    among: readonly (Item | undefined)[];
}

const standsAlone = (one: Single | undefined): boolean => !!one && !one.filtered && !one.among.length;

interface Uses {
    /** Whether "." stands for the answer itself, and not for an item of a list. */
    itself: boolean;
    /** Words that stand alone where a value is expected, such as age in "age > 5". */
    words: ReadonlySet<string>;
    /** The references of which not all answers in a repeat are taken together. */
    single: ReadonlyMap<string, Single>;
    /** A function that goes through answers and is given something else: its number among the calls. */
    calculated?: { call: number; compared?: (Compared & { word: string }) | undefined } | undefined;
    /** An indexed-repeat() with a question that is not in all of its repeats: its number among the calls. */
    misplaced?: { call: number; item: Item } | undefined;
    /** The functions in the order in which they are written. `inList`: within [ ]. */
    calls: readonly { name: string; args: readonly Expression[]; inList: boolean }[];
    /** Answers that are compared with a fixed one: the word of the reference, or "." for the answer itself. */
    codes: readonly { word: string; code: string }[];
    /** Answers that are calculated with. The sides are words, constants, or "…" for all else. */
    counted: readonly { word: string; sign: string; sides: readonly string[] }[];
}

/** A fixed value as it is written, also a negative number. */
function constantOf(e: Expression): string | null {
    const its = bare(e);
    if (its.kind === 'constant') return its.text;
    const of = its.kind === 'minus' ? constantOf(its.of) : null;
    return of && /^[\d.]/.test(of) ? `-${of}` : null;
}

/** A text that is written in pieces because it has both kinds of quotes, as if it were in one. */
function quoted(e: Expression): string | null {
    const text = literal(bare(e));
    return text === null ? null : `'${text}'`;
}

/** The word of a reference that stands alone, or "." for the answer itself. */
function wordOf(e: Expression, names: ReadonlyMap<string, string>): string | null {
    const its = bare(e);
    if (its.kind !== 'path' || its.head) return null;
    const [first, second] = its.steps;
    if (its.steps.length === 1 && first === '.') return '.';
    const isOne = its.steps.length === 2 && first === '/' && typeof second === 'string';
    return isOne && names.has(second) ? second : null;
}

function usesIn(tree: Expression, names: ReadonlyMap<string, string>, book: Workbook): Uses {
    const next = stepsIn(book, names);
    const alone = new Set<string>();
    const single = new Map<string, Single>();
    let calculated: Uses['calculated'];
    let misplaced: Uses['misplaced'];
    const calls: { name: string; args: readonly Expression[]; inList: boolean }[] = [];
    const codes: { word: string; code: string }[] = [];
    const counted: { word: string; sign: string; sides: string[] }[] = [];
    let itself = false;
    const leadsTo = (path: Expression): Item | undefined => {
        const its = bare(path);
        return its.kind === 'path' && !its.head ? its.steps.reduce(next, undefined) : undefined;
    };
    /** The entry whose number this is, seen from an item: position(..), or a question that keeps it. */
    const numberedBy = (e: Expression, from: Item | undefined): Item | null | undefined => {
        const its = bare(e);
        if (its.kind === 'call' && its.name === 'position') {
            const [where] = its.args;
            if (!where) return from;
            return where.kind === 'path' && !where.head ? where.steps.reduce(next, from) : undefined;
        }
        const item =
            its.kind === 'path' && !its.head && its.steps[0] !== '.'
                ? its.steps.reduce(next, from)
                : undefined;
        return item && numberedIn(book, item);
    };
    /** The repeats of which a condition in [ ] behind an item leaves one entry, such as [position(..) = 2]. */
    const pickedBy = (condition: Expression, from: Item | undefined): readonly Item[] => {
        const its = bare(condition);
        // With [2] apps find nothing, or the entry of this number.
        if (its.kind === 'constant') return repeatsOf(from);
        if (its.kind !== 'binary') return [];
        const sides = [its.left, its.right];
        if (its.operator === 'and') return sides.flatMap((side) => pickedBy(side, from));
        const entries = its.operator === '=' ? sides.map((side) => numberedBy(side, from)) : [];
        return entries.filter((entry) => entry?.kind === 'repeat') as Item[];
    };
    /** The same through functions that give an answer as it is, or one of several. */
    const answerIn = (e: Expression): string | null => {
        const its = bare(e);
        if (its.kind !== 'call') return wordOf(its, names);
        const [first, second] = its.args;
        const isEmpty = second && /^(''|"")$/.test(constantOf(second) ?? '');
        const isSame = /^(string|normalize-space|selected-at)$/.test(its.name);
        return first && (isSame || (its.name === 'coalesce' && isEmpty)) ? wordOf(first, names) : null;
    };
    const compare = (left: Expression, right: Expression, inList: boolean) => {
        const word = answerIn(left);
        const code = constantOf(right) ?? quoted(right);
        if (word && code !== null && !(word === '.' && inList)) codes.push({ word, code });
    };
    /** Answers that are compared with a fixed value, the other way round where that stands first. */
    const comparedIn = (e: Expression) => {
        const its = bare(e);
        const signs: Record<string, string> = {
            '=': '=',
            '!=': '!=',
            '<': '>',
            '<=': '>=',
            '>': '<',
            '>=': '<=',
        };
        if (its.kind !== 'binary' || !signs[its.operator]) return undefined;
        const [left, right] = [wordOf(its.left, names), wordOf(its.right, names)];
        const [first, last] = [constantOf(its.left), constantOf(its.right)];
        if (left && names.has(left) && last) return { word: left, sign: its.operator, with: last };
        return right && names.has(right) && first
            ? { word: right, sign: signs[its.operator]!, with: first }
            : undefined;
    };
    /**
     * `many`: all answers of a repeat can stand here. `inList`: within [ ], where "." and names alone are something
     * else. `among`: what stands in front of each [ ] around it, where an answer is that of the same entry. `call`:
     * the function around it.
     */
    const look = (
        e: Expression,
        many: boolean,
        inList: boolean,
        among: Single['among'],
        call?: string,
    ): void => {
        switch (e.kind) {
            case 'constant':
                return;
            case 'binary': {
                const both = e.operator === '|' && many;
                look(e.left, both, inList, among, call);
                look(e.right, both, inList, among, call);
                const compared = comparedIn(e);
                const one = compared && single.get(compared.word);
                if (one) one.compared = compared;
                if (/^!?=$/.test(e.operator)) {
                    compare(e.left, e.right, inList);
                    compare(e.right, e.left, inList);
                } else if (/^([-+*]|div|mod)$/.test(e.operator)) {
                    const sides = [e.left, e.right].map(
                        (side) => wordOf(side, names) ?? constantOf(side) ?? '…',
                    );
                    for (const word of sides)
                        if (names.has(word)) counted.push({ word, sign: e.operator, sides });
                }
                return;
            }
            case 'minus':
                return look(e.of, false, inList, among, call);
            case 'brackets':
                return look(e.inside, many, inList, among, call);
            case 'call': {
                const { name, args } = e;
                if (NEEDS_ANSWERS.test(name) && args[0] && !isMany(args[0]))
                    calculated ??= { call: calls.length, compared: comparedIn(args[0]) };
                if (name === 'indexed-repeat') {
                    const [item, ...repeats] = args.filter((_, i) => i === 0 || i % 2).map(leadsTo);
                    if (item && repeats.some((repeat) => repeat && !isInside(item, repeat)))
                        misplaced ??= { call: calls.length, item };
                }
                calls.push({ name, args, inList });
                if (name === 'selected' && args.length === 2) compare(args[0]!, args[1]!, inList);
                // Its answers and their weights go together: many of both, or one.
                const inPairs = name !== 'weighted-checklist' || args.slice(2).every(isMany);
                const field = EACH.test(name) ? args[name === 'join-if' ? 1 : 0] : undefined;
                const each = field && next(undefined, wordOf(field, names) ?? '');
                return args.forEach((part, i) =>
                    look(
                        part,
                        part === field || (inPairs && takesMany(name, i, args.length, many)),
                        inList,
                        field ? [...among, each] : among,
                        name,
                    ),
                );
            }
        }
        if (e.head) look(e.head, many, inList, among, call);
        const [first, second] = e.steps;
        if (!e.head && first === '.' && !inList) itself = true;
        if (!e.head && e.steps.length === 1 && !inList && typeof first === 'string' && /^[^.@*]/.test(first))
            alone.add(first);
        const isTable = e.head?.kind === 'call' && e.head.name === 'instance';
        const picked: Item[] = [];
        let item: Item | undefined;
        for (const step of e.steps) {
            item = next(item, step);
            if (typeof step === 'string') continue;
            look(step, false, true, isTable ? among : [...among, item]);
            picked.push(...pickedBy(step, item));
        }
        if (many || first !== '/' || typeof second !== 'string' || !names.has(second)) return;
        const isFiltered = e.steps.some((step) => typeof step !== 'string');
        single.set(second, {
            item,
            start: next(undefined, second),
            call,
            picked,
            among,
            filtered: isFiltered ? asWritten(e, names) : undefined,
        });
    };
    look(tree, false, false, []);
    return { itself, words: alone, single, calculated, misplaced, calls, codes, counted };
}

const straightCodes = new WeakMap<List, readonly string[]>();

/** The codes of the choices of a question; none when they are in a file, or come from a repeat. */
function codesOf(book: Workbook, item: Item): readonly string[] {
    const sheet = choicesSheet(book, item);
    // With search() of SurveyCTO the list only names the columns of a file.
    if (!sheet || cell(book, item, 'appearance').includes('search(')) return [];
    const list = listsOf(book, sheet.role as 'choices').get(item.list);
    if (!list) return [];
    // Phones know them as the converter writes them, and so does scan().
    let all = straightCodes.get(list);
    if (!all) straightCodes.set(list, (all = list.choices.map(({ name }) => straight(name))));
    return all.length && item.other ? [...all, 'other'] : all;
}

/** What a fixed value asks for that is no choice of the question. Null when its choices are not known. */
function missingCodes(book: Workbook, item: Item, constant: string): readonly string[] | null {
    const all = codesOf(book, item);
    if (!all.length) return null;
    const isText = /^['"]/.test(constant);
    const code = isText ? straight(constant.slice(1, -1).trim()) : constant;
    // Several answers are one text, with a space between them.
    const asked = item.type === 'select_multiple' || item.type === 'rank' ? code.split(/\s+/) : [code];
    return asked.filter(
        (one) =>
            one && !all.some((own) => own === one || (!isText && own !== '' && Number(own) === Number(one))),
    );
}

/** The start value of a question that is none of its choices (any more). */
export function choiceGone(text: string, book: Workbook, id: number): readonly FormulaProblem[] {
    const item = outlineOf(book).byId.get(id);
    return ((item && missingCodes(book, item, `'${text}'`)) ?? []).map((choice) => ({
        code: 'choice_gone',
        name: item!.name,
        choice,
        warning: true,
    }));
}

/** Whether the answer is a text or a code that no number can be made of. */
function isInWords(book: Workbook, item: Item): boolean {
    if (item.type === 'text') return !/\bnumbers\b/.test(cell(book, item, 'appearance'));
    const all = codesOf(book, item);
    return all.length > 0 && all.every((code) => Number.isNaN(Number(code)));
}

const cell = (book: Workbook, item: Item, key: string): string => {
    const sheet = sheetOf(book, 'survey')!;
    return valueOf(sheet, sheet.rows[item.row], key);
};

/**
 * Whether one answer is meant: for each repeat that the item is in, this question or what stands in front of the
 * [ ] around it is in there as well, or a [ ] picks one entry.
 */
function isInReach(
    item: Item,
    own: Item | undefined,
    column: string,
    { item: end, start, picked, among }: Omit<Single, 'call'> = { picked: [], among: [] },
): boolean {
    // Choices that come from the answers in a repeat are looked at from there.
    if (own && column === 'choice_filter' && own.list.startsWith('${')) return true;
    // How often a repeat comes is worked out in front of it.
    const from = column === 'repeat_count' ? own?.parent : own;
    const isNear = (one: Item | null | undefined, repeat: Item) =>
        !!one && (one === repeat || isInside(one, repeat));
    // Within another repeat, ${repeat}/name are the answers of all its entries, also from inside one of them.
    const isAll = (repeat: Item) => repeat === start && end !== start && !!repeatsOf(repeat.parent).length;
    return (
        among.includes(undefined) ||
        repeatsOf(item).every(
            (repeat) =>
                picked.includes(repeat) ||
                (isNear(from, repeat) && !isAll(repeat)) ||
                among.some((one) => isNear(one, repeat)),
        )
    );
}

/** Whether people come to this question only after the other one. What is inside a repeat is counted before it goes on. */
const comesLater = (book: Workbook, item: Item, own: Item): boolean =>
    item.row > own.row &&
    !FILLED_IN_BY_THE_FORM.has(item.type) &&
    !isInside(item, own) &&
    (!cell(book, item, 'calculation') || !!cell(book, item, 'trigger'));

/** Names that are in no row: those every form has, and those the converter makes of the blocks of KoboToolbox. */
function isMadeByConverter(name: string, book: Workbook): boolean {
    if (name === 'instanceID' || name === 'instanceName') return true;
    const sheet = sheetOf(book, 'survey');
    return outlineOf(book).all.some((item) => {
        if (item.kind !== 'block') return false;
        if (name.startsWith(`${item.name}_`)) return true;
        const inside = sheet!.rows.slice(item.row + 1, item.last).map((row) => valueOf(sheet!, row, 'name'));
        return inside.some((own) => own && (name === own || name.endsWith(`_${own}`)));
    });
}

/** The sheet with the choices of a question; none when they are in a file or come from a repeat. */
function choicesSheet(book: Workbook, item: Item): Sheet | undefined {
    if (item.type === 'select_one_external') return sheetOf(book, 'external_choices');
    const listed =
        ['select_one', 'select_multiple', 'rank'].includes(item.type) && !item.list.startsWith('${');
    return listed ? sheetOf(book, 'choices') : undefined;
}

const hasColumn = (book: Workbook, item: Item, name: string): boolean | undefined => {
    const sheet = choicesSheet(book, item);
    return (
        sheet &&
        columnsOf(sheet).some(
            (column, i) => column?.key === name || textOf(sheet.columns[i]!.header) === name,
        )
    );
};

const NOT_TO_FILTER_BY = ['list_name', 'label', 'image', 'big-image', 'audio', 'video'];

/** The columns that tell the choices of a question apart, "name" first: their codes. */
export function filterColumns(book: Workbook, item: Item): readonly string[] {
    const sheet = choicesSheet(book, item);
    if (!sheet) return [];
    const keys = columnsOf(sheet).flatMap((column) => (column && !column.language ? [column.key] : []));
    return ['name', ...new Set(keys.filter((key) => key !== 'name' && !NOT_TO_FILTER_BY.includes(key)))];
}

/**
 * The questions whose answer a condition of this item can ask for: those before it, those that the form fills in
 * by itself, and in repeats only those of the same one. For a calculation it is every question.
 */
export function askable(book: Workbook, own: Item | undefined, column: string): readonly Item[] {
    const outline = outlineOf(book);
    return outline.all.filter(
        (item) =>
            hasAnswer(item) &&
            !item.disabled &&
            item !== own &&
            isInReach(item, own, column) &&
            (!own || ANYWHERE.has(column) || !(comesLater(book, item, own) || isInside(item, own))) &&
            outline.byName.get(item.name)!.length === 1,
    );
}

/** Something to put in while typing. It takes the place of the letters from `from` to `to`. */
export interface Offer {
    kind: 'question' | 'function' | 'column';
    /** The name of the question, the function or the column. */
    name: string;
    /** The question, see idOf(). */
    id?: number;
    from: number;
    to: number;
    insert: string;
    /** Where the caret stands afterwards. */
    caret: number;
}

/** As many as somebody would look at. Typing on finds the others. */
const MOST = 50;

/**
 * Questions and functions that fit what stands before the caret: after "${" all questions, after two letters those
 * with these letters in the name or the wording.
 */
export function offers(
    text: string,
    caret: number,
    book: Workbook,
    id: number,
    column = 'relevant',
): readonly Offer[] {
    const before = text.slice(0, caret);
    const after = text.slice(caret);
    const reference = /\$\{([^${}"']*)$|\$([^${}"'\s]*)$/u.exec(before);
    const word = new RegExp(`${NAME}(?::(?:${NAME})?)?$`, 'u').exec(before)?.[0] ?? '';
    // Inside a text nothing is offered, unless somebody has begun with "${".
    if (!reference && (word.length < 2 || NOT_FUNCTIONS.has(word) || inText(before))) return [];
    const typed = reference ? (reference[1] ?? reference[2]!) : word;
    const from = caret - (reference ? reference[0].length : word.length);
    const rest = new RegExp(reference ? '^[^${}"\'\\s()]*\\}?' : `^[\\p{L}\\p{N}\\p{M}_.\\-·:]*`, 'u');
    const to = caret + rest.exec(after)![0].length;

    const outline = outlineOf(book);
    const own = outline.byId.get(id);
    const search = plain(typed);
    const ranked: { offer: Offer; rank: number }[] = [];
    const put = (kind: Offer['kind'], name: string, insert: string, more: object = {}, item?: Item) => {
        const place = plain(name);
        const rank = place.startsWith(search)
            ? 0
            : place.includes(search)
              ? 1
              : item && wordingsOf(book, item).includes(search)
                ? 2
                : 3;
        if (rank === 3) return;
        const offer: Offer = { kind, name, from, to, insert, caret: from + insert.length, ...more };
        ranked.push({ offer, rank });
    };
    // What is asked inside a repeat cannot tell alone how often it comes.
    const isOut = column === 'repeat_count' && !canBeMany(text.slice(0, from));
    for (const item of nameable(book, own, column).filter((one) => !isOut || !own || !isInside(one, own)))
        put('question', item.name, `\${${item.name}}`, { id: item.id }, item);
    if (!reference) {
        if (column === 'choice_filter' && own)
            for (const name of filterColumns(book, own)) if (isWord(name)) put('column', name, name);
        for (const offer of functionsAt(text, from, to)) put('function', offer.name, offer.insert, offer);
    }
    // Sorting keeps the order of the form, and that of the functions, among those that fit equally well.
    return ranked
        .sort((a, b) => a.rank - b.rank)
        .slice(0, MOST)
        .map(({ offer }) => offer);
}

/** Every function, in place of the letters from `from` to `to`. The caret then stands between its brackets. */
export function functionsAt(text: string, from: number, to: number): readonly Offer[] {
    const open = /^\s*\(/.test(text.slice(to));
    return FUNCTIONS.map((name) => ({
        kind: 'function',
        name,
        from,
        to,
        insert: open ? name : `${name}()`,
        caret: from + name.length + (open ? 0 : ALONE.has(name) ? 2 : 1),
    }));
}

const isWord = (text: string): boolean => new RegExp(`^${NAME}$`, 'u').test(text);

/** Whether a text ends inside quotes. */
const inText = (text: string): boolean => scan(text).tokens.some((token) => token.kind === 'quote');

/** Whether all answers of a repeat can stand next, behind a text in which brackets are still open. */
function canBeMany(before: string): boolean {
    const open: { name: string; i: number }[] = [];
    let last: Token | undefined;
    for (const token of scan(before).tokens) {
        const { kind, text } = token;
        if (kind === 'space') continue;
        if (text === '(') open.push({ name: last && isCall(last) ? last.text : '', i: 0 });
        else if (text === '[') open.push({ name: last?.kind === 'reference' ? text : 'instance', i: 0 });
        else if (text === ')' || text === ']') open.pop();
        else if (text === ',' && open.length) open.at(-1)!.i++;
        last = token;
    }
    const { name, i } = open.filter((one) => one.name).at(-1) ?? { name: '', i: 0 };
    return name === '[' || EACH.test(name) || takesMany(name, i, i + 1, false);
}

/** What a formula can name: also repeats, for count(), and what is in them, for sum(). */
function nameable(book: Workbook, own: Item | undefined, column: string): readonly Item[] {
    const outline = outlineOf(book);
    const good = new Set(askable(book, own, column));
    const later = (item: Item) =>
        !!own &&
        !ANYWHERE.has(column) &&
        (comesLater(book, item, own) || (column === 'relevant' && isInside(item, own)));
    const others = outline.all.filter(
        (item) =>
            !good.has(item) &&
            !item.disabled &&
            !!item.name &&
            item !== own &&
            !(own && isInside(own, item)) &&
            (item.kind === 'repeat' || (hasAnswer(item) && !later(item))),
    );
    return [...good, ...others];
}

const wordings = new WeakMap<object, string>();

/** The wording of an item in all languages, for searching. */
function wordingsOf(book: Workbook, item: Item): string {
    const sheet = sheetOf(book, 'survey')!;
    const row = sheet.rows[item.row]!;
    let all = wordings.get(row);
    if (all === undefined) {
        all = columnsOf(sheet)
            .map((column, i) => (column?.key === 'label' ? plain(textOf(row.cells[i])) : ''))
            .join('\n');
        wordings.set(row, all);
    }
    return all;
}
