// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Sheet, Workbook } from '@/converter/types';
import { type Expression, parseExpression } from '@/engine/xpath';
import { plain } from '@/lib/search';
import { listsOf } from './choices';
import { hasAnswer, type Item, outlineOf } from './outline';
import { columnsOf, sheetOf, textOf, valueOf } from './sheets';

// What can be said about a formula while somebody types it: what is wrong with it, and what could come next. The
// converter has the last word on both (converter/…/check_sheets.py); its codes are used here where it has one.

const NAME = String.raw`[\p{L}_][\p{L}\p{N}\p{M}\u200c\u200d_.\-·]*`;
const TOKEN = new RegExp(
    [
        String.raw`(?<text>"[^"]*"|'[^']*')`,
        String.raw`(?<reference>\$\{[^}]*\})`,
        String.raw`(?<number>\d+(?:\.\d*)?|\.\d+)`,
        String.raw`(?<call>${NAME}(?::(?!:)${NAME})?)(?=\s*\()`,
        String.raw`(?<name>${NAME}(?::(?!:)${NAME})?)`,
        String.raw`(?<space>\s+)`,
        String.raw`(?<operator>==|&&|\|\||<>|=>|=<|!(?!=)|%|&|;)`,
        String.raw`(?<sign>!=|<=|>=|\/\/|\.\.|::|[=<>+\-*\/|.,()[\]@])`,
        String.raw`(?<quote>["'])`,
        String.raw`(?<character>.)`,
    ].join('|'),
    'gsu',
);
const REFERENCE = new RegExp(`^\\$\\{((?:last-saved#)?${NAME})\\}$`, 'u');
const CURLY: Record<string, string> = { '‘': "'", '’': "'", '“': '"', '”': '"' };

/** With straight quotes instead of those that word processors type, as the converter reads it. */
export const straight = (text: string): string => text.replace(/[‘’“”]/g, (sign) => CURLY[sign]!);

export interface Token {
    kind: string;
    text: string;
    at: number;
}

export interface Scan {
    tokens: readonly Token[];
    /** The names in ${…} by the words that stand for them in what parsed() gives: /word. */
    names: ReadonlyMap<string, string>;
    /** The formula as a tree; null when it cannot be read. */
    parsed(): Expression | null;
}

export function scan(text: string): Scan {
    const plainQuotes = straight(text);
    const tokens = Array.from(plainQuotes.matchAll(TOKEN), (match) => ({
        kind: Object.entries(match.groups!).find(([, part]) => part !== undefined)![0],
        text: match[0],
        at: match.index,
    }));
    // A word that the formula itself does not have.
    let word = 'ref';
    while (plainQuotes.includes(word)) word += 'f';
    const names = new Map<string, string>();
    let whole = tokens.every((token) => token.kind !== 'quote');
    const readable = tokens.map((token) => {
        if (token.kind !== 'reference') return token.text;
        const name = REFERENCE.exec(token.text)?.[1];
        if (!name) whole = false;
        const place = `${word}${names.size}`;
        names.set(place, name ?? '');
        return ` /${place} `;
    });
    return {
        tokens,
        names,
        parsed: () => {
            if (!whole) return null;
            try {
                return parseExpression(readable.join(''));
            } catch {
                return null;
            }
        },
    };
}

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
/** These take all answers of a repeat together, so what they are given may come from inside one. */
const TAKES_MANY =
    /^(count|count-non-empty|sum|min|max|join|concat|indexed-repeat|randomize|position|(count|sum|min|max|join)-if)$/;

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
        | 'other_repeat';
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
    const uses = usesIn(tree, names);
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
        column === 'relevant' || (column === 'repeat_count' && !uses.together.has(word));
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
    if (waits && uses.itself) {
        const at = tokens.find((token) => token.text === '.')?.at ?? 0;
        return [{ code: 'reference_to_itself', at, name: own.name }];
    }

    const hints: FormulaProblem[] = [];
    for (const word of uses.words) {
        const at = tokens.find((token) => token.kind === 'name' && token.text === word)?.at ?? 0;
        if (column !== 'choice_filter') hints.push({ code: 'name_without_braces', at, name: word });
        else if (own && hasColumn(book, own, word) === false)
            hints.push({ code: 'filter_column_unknown', at, name: word });
    }
    const words = [...names.keys()];
    [...names].forEach(([word, name], i) => {
        const item = outline.byName.get(name)?.[0];
        if (!item) return;
        const at = references[i]!.at;
        if (!uses.together.has(word) && !isInReach(item, own, column))
            hints.push({ code: 'other_repeat', at, name });
        else if (own && !ANYWHERE.has(column) && item !== own && comesLater(book, item, own))
            hints.push({ code: 'later', at, name });
    });
    /** The question behind a reference, or the one that the formula belongs to. */
    const asked = (word: string): Item | undefined =>
        word === '.' ? own : outline.byName.get(names.get(word)!.replace('last-saved#', ''))?.[0];
    const placed = (word: string) => (word === '.' ? {} : { at: references[words.indexOf(word)]!.at });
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

interface Uses {
    /** Whether "." stands for the answer itself, and not for an item of a list. */
    itself: boolean;
    /** Words that stand alone where a value is expected, such as age in "age > 5". */
    words: ReadonlySet<string>;
    /** References of which all answers in a repeat are taken together, or one of them is picked out. */
    together: ReadonlySet<string>;
    /** The functions in the order in which they are written. */
    calls: readonly { name: string; args: readonly Expression[] }[];
    /** Answers that are compared with a fixed one: the word of the reference, or "." for the answer itself. */
    codes: readonly { word: string; code: string }[];
    /** Answers that are calculated with. The sides are words, constants, or "…" for all else. */
    counted: readonly { word: string; sign: string; sides: readonly string[] }[];
}

/** What stands in brackets, if there are any. */
const bare = (e: Expression): Expression => (e.kind === 'brackets' ? bare(e.inside) : e);

/** A fixed value as it is written, also a negative number. */
function constantOf(e: Expression): string | null {
    const its = bare(e);
    if (its.kind === 'constant') return its.text;
    const of = its.kind === 'minus' ? constantOf(its.of) : null;
    return of && /^[\d.]/.test(of) ? `-${of}` : null;
}

function usesIn(tree: Expression, names: ReadonlyMap<string, string>): Uses {
    const words = new Set<string>();
    const together = new Set<string>();
    const calls: { name: string; args: readonly Expression[] }[] = [];
    const codes: { word: string; code: string }[] = [];
    const counted: { word: string; sign: string; sides: string[] }[] = [];
    let itself = false;
    /** The word of a reference that stands alone. */
    const wordOf = (e: Expression): string | null => {
        const its = bare(e);
        if (its.kind !== 'path' || its.head) return null;
        const [first, second] = its.steps;
        if (its.steps.length === 1 && first === '.') return '.';
        const isOne = its.steps.length === 2 && first === '/' && typeof second === 'string';
        return isOne && names.has(second) ? second : null;
    };
    /** The same through functions that give an answer as it is, or one of several. */
    const answerIn = (e: Expression): string | null => {
        const its = bare(e);
        if (its.kind !== 'call') return wordOf(its);
        const [first, second] = its.args;
        const isEmpty = second && /^(''|"")$/.test(constantOf(second) ?? '');
        const isSame = /^(string|normalize-space|selected-at)$/.test(its.name);
        return first && (isSame || (its.name === 'coalesce' && isEmpty)) ? wordOf(first) : null;
    };
    const compare = (left: Expression, right: Expression, inList: boolean) => {
        const word = answerIn(left);
        const code = constantOf(right);
        if (word && code !== null && !(word === '.' && inList)) codes.push({ word, code });
    };
    const look = (e: Expression, many: boolean, inList: boolean): void => {
        switch (e.kind) {
            case 'constant':
                return;
            case 'binary':
                look(e.left, many, inList);
                look(e.right, many, inList);
                if (/^!?=$/.test(e.operator)) {
                    compare(e.left, e.right, inList);
                    compare(e.right, e.left, inList);
                } else if (/^([-+*]|div|mod)$/.test(e.operator)) {
                    const sides = [e.left, e.right].map((side) => wordOf(side) ?? constantOf(side) ?? '…');
                    for (const word of sides)
                        if (names.has(word)) counted.push({ word, sign: e.operator, sides });
                }
                return;
            case 'minus':
                return look(e.of, many, inList);
            case 'brackets':
                return look(e.inside, many, inList);
            case 'call':
                calls.push(e);
                if (e.name === 'selected' && e.args.length === 2) compare(e.args[0]!, e.args[1]!, inList);
                return e.args.forEach((part) => look(part, many || TAKES_MANY.test(e.name), inList));
        }
        if (e.head) look(e.head, many, inList);
        const [first, second] = e.steps;
        if (!e.head && first === '.' && !inList) itself = true;
        const place = first === '/' && typeof second === 'string' && names.has(second) ? second : null;
        if (place && (many || inList || e.steps.length > 2)) together.add(place);
        if (!e.head && e.steps.length === 1 && !inList && typeof first === 'string' && /^[^.@*]/.test(first))
            words.add(first);
        for (const step of e.steps) if (typeof step !== 'string') look(step, many, true);
    };
    look(tree, false, false);
    return { itself, words, together, calls, codes, counted };
}

/** The codes of the choices of a question; none when they are in a file, or come from a repeat. */
function codesOf(book: Workbook, item: Item): readonly string[] {
    const sheet = choicesSheet(book, item);
    // With search() of SurveyCTO the list only names the columns of a file.
    if (!sheet || cell(book, item, 'appearance').includes('search(')) return [];
    const all =
        listsOf(book, sheet.role as 'choices')
            .get(item.list)
            ?.choices.map(({ name }) => name) ?? [];
    return all.length && item.other ? [...all, 'other'] : all;
}

/** What a fixed value asks for that is no choice of the question. Null when its choices are not known. */
function missingCodes(book: Workbook, item: Item, constant: string): readonly string[] | null {
    const all = codesOf(book, item);
    if (!all.length) return null;
    const isText = /^['"]/.test(constant);
    const code = isText ? constant.slice(1, -1).trim() : constant;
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

const isInside = (item: Item, group: Item): boolean => {
    for (let up = item.parent; up; up = up.parent) if (up === group) return true;
    return false;
};

const repeatOf = (item: Item | null | undefined): Item | null => {
    for (let up = item?.parent; up; up = up.parent) if (up.kind === 'repeat') return up;
    return null;
};

/** Whether one answer is meant: the item is in no repeat, or in one that this question is in as well. */
function isInReach(item: Item, own: Item | undefined, column: string): boolean {
    const repeat = repeatOf(item);
    if (!repeat) return true;
    // Choices that come from the answers in a repeat are looked at from there.
    if (own && column === 'choice_filter' && own.list.startsWith('${')) return true;
    return !!own && (own === repeat || isInside(own, repeat));
}

/** Types that people never answer. The form fills them in wherever they stand. */
const FILLED_IN_BY_THE_FORM = new Set(
    (
        'calculate hidden start end today deviceid username phonenumber email subscriberid simserial imei audit ' +
        'start-geopoint background-audio background-geopoint csv-external xml-external calculate_here ' +
        'caseid'
    ).split(' '),
);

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
    for (const item of nameable(book, own, column))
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
