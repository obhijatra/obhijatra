// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Sheet, Workbook } from '@/converter/types';
import { type Expression, parseExpression } from '@/engine/xpath';
import { plain } from '@/lib/search';
import { hasAnswer, type Item, type Outline, outlineOf } from './outline';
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
const NOT_FUNCTIONS = new Set('and or div mod node text comment processing-instruction'.split(' '));
/** These take all answers of a repeat together, so what they are given may come from inside one. */
const TAKES_MANY =
    /^(count|count-non-empty|sum|min|max|join|concat|indexed-repeat|randomize|position|(count|sum|min|max|join)-if)$/;

/** What is worked out before the question is answered, so that it cannot wait for the answer. */
const BEFORE_ANSWER = new Set(['calculation', 'relevant', 'read_only', 'required']);
/** Worked out whenever something it uses changes, wherever that stands. */
const ANYWHERE = new Set(['calculation', 'create_if', 'update_if', 'entity_id', 'label', 'instance_name']);

export interface FormulaProblem {
    /** As in problem_<code> of the converter's wording, or one of ours: inside, later, other_repeat. */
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
        | 'name_without_braces'
        | 'filter_column_unknown'
        | 'inside'
        | 'later'
        | 'other_repeat';
    /** Where in the text, counted from 0. */
    at?: number;
    name?: string;
    /** The form works with it, but probably not as it is meant. */
    warning?: boolean;
}

/**
 * The first thing that is wrong with a formula in this column of a question. An `id` that no question has means the
 * end of the form, outside of every repeat.
 */
export function checkFormula(
    text: string,
    book: Workbook,
    id: number,
    column = 'relevant',
): FormulaProblem | null {
    if (!text.trim()) return null;
    const { tokens, names, parsed } = scan(text);
    const broken = unreadable(tokens);
    if (broken) return broken;
    const tree = parsed();
    if (!tree) return { code: 'expression_unreadable' };
    for (const token of tokens)
        if (token.kind === 'call' && !ALSO_KNOWN.has(token.text) && !NOT_FUNCTIONS.has(token.text))
            return { code: 'function_unknown', at: token.at, name: token.text };

    const outline = outlineOf(book);
    const own = outline.byId.get(id);
    const uses = usesIn(tree, names);
    const references = tokens.filter((token) => token.kind === 'reference');
    const actsLater = column === 'calculation' && !!own && !!cell(book, own, 'trigger');
    const waits = !!own && BEFORE_ANSWER.has(column) && !actsLater;
    const found = [...names.values()].map((written, i): FormulaProblem | null => {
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
        if ((column === 'relevant' || column === 'repeat_count') && isInside(item, own))
            return { code: 'inside', at, name };
        return null;
    });
    const wrong = found.find((problem) => problem);
    if (wrong) return wrong;
    if (waits && uses.itself)
        return {
            code: 'reference_to_itself',
            at: tokens.find((token) => token.text === '.')?.at ?? 0,
            name: own.name,
        };
    for (const word of uses.words) {
        const at = tokens.find((token) => token.kind === 'name' && token.text === word)?.at ?? 0;
        if (column !== 'choice_filter') return { code: 'name_without_braces', at, name: word, warning: true };
        if (own && hasColumn(book, own, word) === false)
            return { code: 'filter_column_unknown', at, name: word, warning: true };
    }
    const hints = [...names].map(([word, name], i): FormulaProblem | null => {
        const item = outline.byName.get(name)?.[0];
        if (!item) return null;
        const at = references[i]!.at;
        if (!uses.together.has(word) && !isInReach(item, own, column))
            return { code: 'other_repeat', at, name, warning: true };
        if (own && !ANYWHERE.has(column) && item !== own && comesLater(item, own))
            return { code: 'later', at, name, warning: true };
        return null;
    });
    return hints.find((hint) => hint) ?? null;
}

/** What no program could read. */
function unreadable(tokens: readonly Token[]): FormulaProblem | null {
    const open: Token[] = [];
    for (const { kind, text, at } of tokens) {
        if (kind === 'reference' && !REFERENCE.test(text))
            return { code: 'reference_broken', at, name: text };
        if (kind === 'character' && text === '$') return { code: 'reference_broken', at, name: '$' };
        if (kind === 'quote') return { code: 'expression_quote_open', at };
        if (kind === 'operator') return { code: 'expression_operator', at, name: text };
        if (kind === 'character') return { code: 'expression_character', at, name: text };
        if (text === '(' || text === '[') open.push({ kind, text, at });
        if ((text === ')' || text === ']') && open.pop()?.text !== (text === ')' ? '(' : '['))
            return { code: 'expression_bracket_extra', at };
    }
    const last = open.at(-1);
    return last ? { code: 'expression_bracket_open', at: last.at } : null;
}

interface Uses {
    /** Whether "." stands for the answer itself, and not for an item of a list. */
    itself: boolean;
    /** Words that stand alone where a value is expected, such as age in "age > 5". */
    words: ReadonlySet<string>;
    /** References of which all answers in a repeat are taken together, or one of them is picked out. */
    together: ReadonlySet<string>;
}

function usesIn(tree: Expression, names: ReadonlyMap<string, string>): Uses {
    const words = new Set<string>();
    const together = new Set<string>();
    let itself = false;
    const look = (e: Expression, many: boolean, inList: boolean): void => {
        switch (e.kind) {
            case 'constant':
                return;
            case 'binary':
                look(e.left, many, inList);
                return look(e.right, many, inList);
            case 'minus':
                return look(e.of, many, inList);
            case 'brackets':
                return look(e.inside, many, inList);
            case 'call':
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
    return { itself, words, together };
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

const comesLater = (item: Item, own: Item): boolean =>
    item.row > own.row && !FILLED_IN_BY_THE_FORM.has(item.type);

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
export function askable(outline: Outline, own: Item | undefined, column: string): readonly Item[] {
    return outline.all.filter(
        (item) =>
            hasAnswer(item) &&
            !item.disabled &&
            item !== own &&
            isInReach(item, own, column) &&
            (!own || ANYWHERE.has(column) || !(comesLater(item, own) || isInside(item, own))) &&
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
    for (const item of nameable(outline, own, column))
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
function nameable(outline: Outline, own: Item | undefined, column: string): readonly Item[] {
    const good = new Set(askable(outline, own, column));
    const later = (item: Item) => !!own && !ANYWHERE.has(column) && comesLater(item, own);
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
