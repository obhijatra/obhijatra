// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Cell, Sheet, SheetRow, Workbook } from '@/converter/types';
import { nameFrom } from './names';
import { type Item, outlineOf } from './outline';
import {
    columnsOf,
    copyOf,
    idOf,
    insertRows,
    meaningOf,
    moveRows,
    newRow,
    placesOf,
    removeColumn,
    removeRows,
    sheetOf,
    textOf,
    TRANSLATED,
    valueOf,
    withCell,
    withCells,
    withColumn,
    withRole,
    withSheet,
    withValue,
} from './sheets';
import { readTable } from './table';

// The lists of choices: the rows of the sheet "choices", put together by their column "list_name".

export interface Choice {
    /** Its place in the rows of the sheet, counted from 0. */
    row: number;
    /** The number of its row, see idOf(). */
    id: number;
    name: string;
}

export interface List {
    name: string;
    choices: readonly Choice[];
}

/** The lists of the sheet external_choices are for questions of the type select_one_external. */
export type ChoiceRole = 'choices' | 'external_choices';

const lists = new WeakMap<Sheet, ReadonlyMap<string, List>>();
const NONE: ReadonlyMap<string, List> = new Map();

/** The lists of choices in the order in which they first appear. */
export function listsOf(book: Workbook, role: ChoiceRole = 'choices'): ReadonlyMap<string, List> {
    const sheet = sheetOf(book, role);
    if (!sheet) return NONE;
    let all = lists.get(sheet);
    if (!all) {
        const found = new Map<string, { name: string; choices: Choice[] }>();
        sheet.rows.forEach((row, at) => {
            const name = valueOf(sheet, row, 'list_name');
            if (!name) return;
            const list = found.get(name) ?? { name, choices: [] };
            found.set(name, list);
            list.choices.push({ row: at, id: idOf(row), name: valueOf(sheet, row, 'name') });
        });
        lists.set(sheet, (all = found));
    }
    return all;
}

interface Found {
    choice: Choice;
    list: List;
}
const byNumber = new WeakMap<ReadonlyMap<string, List>, ReadonlyMap<number, Found>>();

/** A choice by its number, with the list it is in. */
export function choiceOf(book: Workbook, id: number): Found | null {
    const all = listsOf(book);
    let found = byNumber.get(all);
    if (!found) {
        found = new Map(
            [...all.values()].flatMap((list) => list.choices.map((choice) => [choice.id, { choice, list }])),
        );
        byNumber.set(all, found);
    }
    return found.get(id) ?? null;
}

export function wordingOf(book: Workbook, row: number, key: string, language?: string | null): string {
    const sheet = sheetOf(book, 'choices');
    return sheet ? valueOf(sheet, sheet.rows[row], key, language) : '';
}

// Who uses a list ------------------------------------------------------------------------------------------------

const OWN_LIST = new Set(['select_one', 'select_multiple', 'rank', 'select_one_external']);
/** Where KoboToolbox writes the list of a block. */
const BLOCK_LISTS = ['kobo--score-choices', 'kobo--rank-items', 'kobo--matrix_list'];
const NAMED = /instance\(\s*(?:'([^']+)'|"([^"]+)")|tick_labelset\s*=\s*(\S+)/g;

const named = new WeakMap<SheetRow, readonly string[]>();
/** The lists that formulas and the labels of a range name. */
function namedIn(row: SheetRow): readonly string[] {
    let all = named.get(row);
    if (!all) {
        all = row.cells.flatMap((cell) => {
            const text = textOf(cell);
            if (!text.includes('instance(') && !text.includes('tick_labelset')) return [];
            return [...text.matchAll(NAMED)].map((x) => (x[1] ?? x[2] ?? x[3])!);
        });
        named.set(row, all);
    }
    return all;
}

const users = new WeakMap<readonly SheetRow[], ReadonlyMap<string, number[]>>();

function usersByList(book: Workbook): ReadonlyMap<string, number[]> {
    const sheet = sheetOf(book, 'survey');
    if (!sheet) return new Map();
    let all = users.get(sheet.rows);
    if (!all) {
        const found = new Map<string, number[]>();
        for (const item of outlineOf(book).all) {
            const row = sheet.rows[item.row]!;
            const used = new Set(namedIn(row));
            if (item.list && (OWN_LIST.has(item.type) || item.type === 'begin_loop')) used.add(item.list);
            if (item.kind === 'block') for (const key of BLOCK_LISTS) used.add(valueOf(sheet, row, key));
            for (const list of used) {
                if (!list) continue;
                if (found.has(list)) found.get(list)!.push(item.id);
                else found.set(list, [item.id]);
            }
        }
        users.set(sheet.rows, (all = found));
    }
    return all;
}

/** The questions that use a list, in the order of the form. */
export const usersOf = (book: Workbook, list: string): readonly number[] => usersByList(book).get(list) ?? [];

// What the cell "type" of a question says about its choices ------------------------------------------------------

const OTHER = /\s+(?:or specify other|or_other|or other)$/;

export type KnownCodes = ReadonlyMap<string, ReadonlySet<string>>;

/**
 * The codes of a list that stand in records already. `known` holds those of each published question, by its name: the
 * same code in another list, such as "1" or "yes", is something else.
 */
export function codesInRecords(book: Workbook, list: string, known?: KnownCodes): ReadonlySet<string> {
    const { byId } = outlineOf(book);
    return new Set(usersOf(book, list).flatMap((id) => [...(known?.get(byId.get(id)!.name) ?? [])]));
}

/** Writes another list, or whether people can write in another answer, and leaves the words of the type as they are. */
export function setSource(
    book: Workbook,
    id: number,
    to: { list?: string; type?: string; other?: boolean },
): Workbook {
    const item = outlineOf(book).byId.get(id);
    const sheet = sheetOf(book, 'survey');
    if (!item || !sheet) return book;
    const text = valueOf(sheet, sheet.rows[item.row], 'type');
    const own = OTHER.exec(text)?.[0] ?? '';
    const plain = own ? text.slice(0, -own.length) : text;
    const list = to.list ?? item.list;
    // The list is the last word.
    const start = to.type ?? plain.slice(0, plain.length - item.list.length).trim();
    const other = to.other === undefined ? own : to.other ? own || ' or_other' : '';
    return withValue(book, 'survey', item.row, 'type', `${start} ${list}${other}`);
}

// Codes ----------------------------------------------------------------------------------------------------------

/** What is wrong with a code that somebody typed. */
export function codeProblem(book: Workbook, id: number, code: string): 'empty' | 'space' | 'taken' | null {
    const text = code.trim();
    if (!text) return 'empty';
    if (/\s/.test(text)) return 'space';
    const found = choiceOf(book, id);
    return found?.list.choices.some((x) => x.id !== id && x.name === text) ? 'taken' : null;
}

/** A code made from a wording. What begins with a digit may do so here, unlike the name of a question. */
export function codeFrom(wording: string, taken: ReadonlySet<string>): string {
    if (!wording.trim()) return '';
    const code = nameFrom(wording, new Set(), 'choice').replace(/^_(?=\d)/, '');
    if (!taken.has(code)) return code;
    for (let n = 2; ; n++) if (!taken.has(`${code}_${n}`)) return `${code}_${n}`;
}

const NUMBER = /^-?\d{1,15}$/;
/** Where the codes of a new choice begin to count: at the first one, when most codes of the list are numbers. */
function firstNumber(codes: ReadonlySet<string>): string | undefined {
    const numbers = [...codes].filter((x) => NUMBER.test(x));
    if (numbers.length * 2 <= codes.size) return undefined;
    // Numbers below zero mostly stand for "not known" and the like.
    return numbers.find((x) => !x.startsWith('-')) ?? '1';
}

/**
 * The code of a new choice: the next free number in a list of numbers, and else made from its wording. A number that
 * records already know is not used again, because there it stands for a choice that has gone.
 */
function newCode(
    wording: string,
    taken: ReadonlySet<string>,
    inRecords: ReadonlySet<string>,
    first = firstNumber(taken),
): string {
    const code = codeFrom(wording, taken);
    if (!code || !first || NUMBER.test(code)) return code;
    const digits = first.startsWith('0') ? first.length : 1;
    for (let n = Number(first); ; n++) {
        const next = `${n}`.padStart(digits, '0');
        if (!taken.has(next) && !inRecords.has(next)) return next;
    }
}

const takenIn = (list: List, but?: number): ReadonlySet<string> =>
    new Set(list.choices.filter((x) => x.id !== but && x.name).map((x) => x.name));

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
const formulaPlaces = (sheet: Sheet): { i: number; key: string }[] =>
    columnsOf(sheet).flatMap((c, i) =>
        c && (FORMULAS.has(c.key) || (sheet.role === 'entities' && c.key === 'label'))
            ? [{ i, key: c.key }]
            : [],
    );
const formulaTexts = new WeakMap<Sheet, string>();
/** All expressions of the form as one text, to see quickly whether a code stands in one of them. */
const formulasOf = (book: Workbook): string =>
    book.sheets
        .filter((sheet) => ['survey', 'settings', 'entities'].includes(sheet.role))
        .map((sheet) => {
            let text = formulaTexts.get(sheet);
            if (text === undefined) {
                const places = formulaPlaces(sheet);
                text = sheet.rows
                    .flatMap((row) => places.map(({ i }) => textOf(row.cells[i])).filter(Boolean))
                    .join('\n');
                formulaTexts.set(sheet, text);
            }
            return text;
        })
        .join('\n');

/** The filters that let a column of another list equal the answer of one of these questions. */
function filteredBy(book: Workbook, names: readonly string[]): { list: string; key: string }[] {
    const sheet = sheetOf(book, 'survey')!;
    if (!names.length) return [];
    const answer = answerOf(names);
    const column = String.raw`([\p{L}_][\p{L}\p{M}\p{N}_.-]*)`;
    const shapes = [
        new RegExp(`(?<![$\\w{])${column}\\s*=\\s*${answer}`, 'gu'),
        new RegExp(`${answer}\\s*=\\s*${column}(?![\\w(}])`, 'gu'),
        new RegExp(`selected\\(\\s*${answer}\\s*,\\s*${column}\\s*\\)`, 'gu'),
    ];
    return outlineOf(book).all.flatMap((item) => {
        if (!OWN_LIST.has(item.type)) return [];
        const filter = valueOf(sheet, sheet.rows[item.row], 'choice_filter');
        if (!filter.includes('${')) return [];
        return shapes
            .flatMap((shape) => [...filter.matchAll(shape)].map((x) => ({ list: item.list, key: x[1]! })))
            .filter(({ key }) => key !== 'name' && key !== 'label');
    });
}

const literal = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, String.raw`\$&`);
const answerOf = (names: readonly string[]) => String.raw`\$\{\s*(?:${names.map(literal).join('|')})\s*\}`;
const ITSELF = String.raw`(?<![\w.\])/])\.(?![\w./])`;

/** Whether a rule, a filter or a start value names a code of a list. Then it cannot change by itself. */
function isNamed(book: Workbook, list: string, code: string): boolean {
    const text = formulasOf(book);
    if (text.includes(`'${code}'`) || text.includes(`"${code}"`)) return true;
    const sheet = sheetOf(book, 'survey');
    const outline = outlineOf(book);
    const asked = usersOf(book, list).map((id) => outline.byId.get(id)!);
    if (/^\d+$/.test(code) && new RegExp(`(?<![\\w.])${code}(?![\\w.])`).test(text)) return true;
    if (asked.some((x) => valueOf(sheet!, sheet!.rows[x.row], 'default').split(/\s+/).includes(code)))
        return true;
    return filteredBy(book, namesOf(asked)).some(({ list: other, key }) =>
        listsOf(book)
            .get(other)
            ?.choices.some((x) => wordingOf(book, x.row, key) === code),
    );
}

const namesOf = (items: readonly Item[]): string[] => [...new Set(items.map((x) => x.name).filter(Boolean))];

/**
 * Gives a choice another code, and with it the rules that compare an answer with it, the start values, and the
 * choices of other lists that belong to it.
 */
export function renameChoice(book: Workbook, id: number, to: string): Workbook {
    const found = choiceOf(book, id);
    if (!found || found.choice.name === to) return book;
    const { choice, list } = found;
    const from = choice.name;
    let next = withValue(book, 'choices', choice.row, 'name', to);
    if (!from || !to || takenIn(list, id).has(from)) return next;
    const outline = outlineOf(book);
    const asked = usersOf(book, list.name).map((x) => outline.byId.get(x)!);
    const names = namesOf(asked);
    for (const { list: other, key } of filteredBy(book, names))
        for (const x of listsOf(next).get(other)?.choices ?? [])
            if (wordingOf(next, x.row, key) === from) next = withValue(next, 'choices', x.row, key, to);
    const own = new Set(asked.map((x) => x.row));
    for (const role of ['survey', 'settings', 'entities'] as const) {
        const sheet = sheetOf(book, role);
        if (!sheet) continue;
        const places = formulaPlaces(sheet);
        sheet.rows.forEach((row, at) => {
            for (const { i, key } of places) {
                const text = textOf(row.cells[i]);
                if (!text.includes(from)) continue;
                const mine = role === 'survey' && own.has(at);
                let changed = inFormula(text, names, mine, from, to);
                if (mine && key === 'default' && !/[${}'"()]/.test(text))
                    changed = text.replace(/\S+/g, (word) => (word === from ? to : word));
                if (changed !== text) next = withCell(next, role, at, i, changed);
            }
        });
    }
    return next;
}

/** The formula with the new code where the answer of one of the questions is compared with the old one. */
function inFormula(text: string, names: readonly string[], mine: boolean, from: string, to: string): string {
    const subjects = [...(names.length ? [answerOf(names)] : []), ...(mine ? [ITSELF] : [])];
    if (!subjects.length) return text;
    const subject = `(?:${subjects.join('|')})`;
    const quoted = String.raw`(?:'${literal(from)}'|"${literal(from)}"`;
    const code = `${quoted}${/^\d+$/.test(from) ? `|(?<![\\w.'"])${from}(?![\\w.'"])` : ''})`;
    const put = (old: string) => {
        const quote = /^['"]/.exec(old)?.[0] ?? (/^\d+$/.test(to) ? '' : "'");
        return `${quote}${to}${quote}`;
    };
    return [
        `(${subject}\\s*(?:!=|=)\\s*)(${code})()`,
        `()(${code})(\\s*(?:!=|=)\\s*${subject})`,
        `(selected\\(\\s*${subject}\\s*,\\s*)(${code})()`,
        `(jr:choice-name\\(\\s*)(${code})(\\s*,\\s*['"]${subject}['"])`,
    ].reduce(
        (now, shape) =>
            now.replace(
                new RegExp(shape, 'gu'),
                (_: string, before: string, old: string, after: string) => before + put(old) + after,
            ),
        text,
    );
}

// Changing lists -------------------------------------------------------------------------------------------------

/** What the converter takes as the name of a list. */
export const isListName = (text: string): boolean => /^\S+$/.test(text) && !text.includes('${');

/** A name for a list that is still free. */
export const listNameFrom = (book: Workbook, wish: string): string =>
    nameFrom(wish, new Set(listsOf(book).keys()), 'list');

export function newList(book: Workbook, wish: string, choices = 2): { book: Workbook; list: string } {
    const list = listNameFrom(book, wish);
    const columns = ['list_name', 'name'].reduce((b, key) => withColumn(b, 'choices', key).book, book);
    const at = sheetOf(columns, 'choices')!.rows.length;
    const rows = Array.from({ length: choices }, newRow);
    const next = insertRows(columns, 'choices', at, rows);
    return {
        list,
        book: rows.reduce((b, _, i) => withValue(b, 'choices', at + i, 'list_name', list), next),
    };
}

export interface NewChoice {
    /** The choice behind which it goes; the end of the list when left out, its beginning for null. */
    after?: number | null;
    label?: string;
    language?: string | null;
    /** The columns whose text it takes over from the choice before it. */
    like?: readonly string[];
}

export function addChoice(
    book: Workbook,
    list: string,
    { after, label = '', language = null, like = [] }: NewChoice = {},
): { book: Workbook; id: number } {
    const whole = withRole(book, 'choices');
    const at = placeIn(whole, list, after);
    const row = newRow();
    let next = withValue(insertRows(whole, 'choices', at, [row]), 'choices', at, 'list_name', list);
    if (
        listsOf(book)
            .get(list)
            ?.choices.some((x) => x.row === at - 1)
    )
        for (const key of like) next = withValue(next, 'choices', at, key, wordingOf(next, at - 1, key));
    if (label) next = setChoice(next, idOf(row), 'label', label, language);
    return { book: next, id: idOf(row) };
}

function placeIn(book: Workbook, list: string, after: number | null | undefined): number {
    const choices = listsOf(book).get(list)?.choices ?? [];
    if (after === null && choices.length) return choices[0]!.row;
    const before = choices.find((x) => x.id === after) ?? choices.at(-1);
    return before ? before.row + 1 : sheetOf(book, 'choices')!.rows.length;
}

/**
 * Writes one cell of a choice. A code that was made from the wording follows it, as long as no record and no rule
 * knows the code.
 */
export function setChoice(
    book: Workbook,
    id: number,
    key: string,
    text: string,
    language: string | null = null,
    { published }: { published?: KnownCodes } = {},
): Workbook {
    if (key === 'name') return renameChoice(book, id, text);
    const found = choiceOf(book, id);
    if (!found) return book;
    const { choice, list } = found;
    const next = withValue(book, 'choices', choice.row, key, text, language);
    if (key !== 'label' || next === book) return next;
    const taken = takenIn(list, id);
    const inRecords = codesInRecords(book, list.name, published);
    const old = wordingOf(book, choice.row, 'label', language);
    const follows = choice.name
        ? choice.name === codeFrom(old, taken) &&
          !inRecords.has(choice.name) &&
          !isNamed(book, list.name, choice.name)
        : true;
    return follows ? withValue(next, 'choices', choice.row, 'name', newCode(text, taken, inRecords)) : next;
}

export function removeChoices(book: Workbook, ids: readonly number[]): Workbook {
    const gone = new Set(ids);
    const rows = sheetOf(book, 'choices')?.rows ?? [];
    let next = book;
    for (let end = rows.length; end > 0; end--) {
        if (!gone.has(idOf(rows[end - 1]!))) continue;
        let from = end - 1;
        while (from > 0 && gone.has(idOf(rows[from - 1]!))) from--;
        next = removeRows(next, 'choices', from, end - from);
        end = from + 1;
    }
    return next;
}

/** Moves a choice to before another one of its list, or to the end. */
export function moveChoice(book: Workbook, id: number, before: number | null): Workbook {
    const found = choiceOf(book, id);
    if (!found || id === before) return book;
    const { choice, list } = found;
    const to =
        before === null ? list.choices.at(-1)!.row + 1 : list.choices.find((x) => x.id === before)?.row;
    return to === undefined ? book : moveRows(book, 'choices', choice.row, 1, to);
}

/** Sorts a list. What has no text in the column goes to the end; what is equal keeps its order. */
export function sortChoices(
    book: Workbook,
    list: string,
    by: { key: string; language?: string | null },
    down = false,
): Workbook {
    const choices = listsOf(book).get(list)?.choices ?? [];
    const code = by.language ? /\(([a-z-]{2,})\)\s*$/i.exec(by.language)?.[1] : undefined;
    const order = new Intl.Collator(code, { numeric: true });
    const keyed = choices.map((x) => ({ ...x, text: wordingOf(book, x.row, by.key, by.language) }));
    const sorted = [...keyed].sort((a, b) =>
        !a.text || !b.text
            ? Number(!a.text) - Number(!b.text)
            : order.compare(a.text, b.text) * (down ? -1 : 1),
    );
    return arrange(
        book,
        sorted.map((x) => x.id),
        choices.map((x) => x.row),
    );
}

/** Puts rows of the sheet "choices" into the places `at`, in this order. */
function arrange(book: Workbook, ids: readonly number[], at: readonly number[]): Workbook {
    const sheet = sheetOf(book, 'choices')!;
    if (ids.every((id, i) => idOf(sheet.rows[at[i]!]!) === id)) return book;
    const formulas = book.sheets.some((s) =>
        s.rows.some((row) => row.cells.some((cell) => typeof cell === 'object' && cell?.f)),
    );
    if (!formulas && !sheet.merged) {
        const byId = new Map(sheet.rows.map((row) => [idOf(row), row]));
        const rows = sheet.rows.slice();
        ids.forEach((id, i) => (rows[at[i]!] = byId.get(id)!));
        return withSheet(book, { ...sheet, rows });
    }
    // One by one, so that formulas and merged cells follow.
    return ids.reduce((b, id, i) => {
        const now = sheetOf(b, 'choices')!.rows.findIndex((row) => idOf(row) === id);
        return moveRows(b, 'choices', now, 1, at[i]!);
    }, book);
}

/** The columns of the sheet that are neither name nor wording: filters use them, and other programs. */
export function moreColumns(book: Workbook): string[] {
    const sheet = sheetOf(book, 'choices');
    if (!sheet) return [];
    const keys = columnsOf(sheet).flatMap((c) =>
        c && c.key !== 'list_name' && c.key !== 'name' && !TRANSLATED.includes(c.key) ? [c.key] : [],
    );
    return [...new Set(keys)];
}

/** Takes such a column away from a list. The sheet loses it when no other list has anything in it. */
export function clearColumn(book: Workbook, list: string, key: string): Workbook {
    let next = book;
    for (const { row } of listsOf(book).get(list)?.choices ?? [])
        next = withValue(next, 'choices', row, key, '');
    const sheet = sheetOf(next, 'choices')!;
    for (const at of placesOf(sheet, key).reverse())
        if (!sheet.rows.some((row) => textOf(row.cells[at]))) next = removeColumn(next, 'choices', at);
    return next;
}

export interface Place {
    key: string;
    language: string | null;
}

/** The columns besides code and wording in which a list has anything, in the order of the sheet. */
export function columnsIn(book: Workbook, list: string): Place[] {
    const sheet = sheetOf(book, 'choices');
    const rows = (listsOf(book).get(list)?.choices ?? []).map((x) => sheet!.rows[x.row]!);
    const found = new Map<string, Place>();
    if (sheet)
        columnsOf(sheet).forEach((c, i) => {
            if (!c || ['list_name', 'name', 'label'].includes(c.key)) return;
            const place = { key: c.key, language: c.language };
            if (rows.some((row) => textOf(row.cells[i]))) found.set(JSON.stringify(place), place);
        });
    return [...found.values()];
}

/** What the converter takes as the name of such a column. */
export const isColumnName = (text: string): boolean =>
    /^[\p{L}_][\p{L}\p{M}\p{N}_.-]*$/u.test(text) && !/^xml/i.test(text);

export function renameList(book: Workbook, list: string, to: string): Workbook {
    const all = listsOf(book);
    if (list === to || !isListName(to) || all.has(to)) return book;
    let next = book;
    for (const { row } of all.get(list)?.choices ?? [])
        next = withValue(next, 'choices', row, 'list_name', to);
    const sheet = sheetOf(book, 'survey');
    if (!sheet) return next;
    const outline = outlineOf(book);
    for (const id of usersOf(book, list)) {
        const item = outline.byId.get(id)!;
        if (item.list === list) next = setSource(next, id, { list: to });
        if (item.kind === 'block')
            for (const key of BLOCK_LISTS)
                if (valueOf(sheet, sheet.rows[item.row], key) === list)
                    next = withValue(next, 'survey', item.row, key, to);
        sheet.rows[item.row]!.cells.forEach((cell, i) => {
            const text = textOf(cell);
            const changed = text.replace(NAMED, (whole, a?: string, b?: string, c?: string) =>
                (a ?? b ?? c) === list ? whole.replace(list, () => to) : whole,
            );
            if (changed !== text) next = withCell(next, 'survey', item.row, i, changed);
        });
    }
    return next;
}

/** Another list with the same choices. */
export function copyList(book: Workbook, list: string): { book: Workbook; list: string } {
    const name = listNameFrom(book, list);
    const sheet = sheetOf(book, 'choices')!;
    const rows = (listsOf(book).get(list)?.choices ?? []).map((x) => copyOf(sheet.rows[x.row]!));
    const at = sheet.rows.length;
    const next = insertRows(book, 'choices', at, rows);
    return {
        list: name,
        book: rows.reduce((b, _, i) => withValue(b, 'choices', at + i, 'list_name', name), next),
    };
}

export const removeList = (book: Workbook, list: string): Workbook =>
    removeChoices(
        book,
        (listsOf(book).get(list)?.choices ?? []).map((x) => x.id),
    );

// Pasting --------------------------------------------------------------------------------------------------------

/** What a pasted column is for: `name` is the code; null leaves it out. */
export type PastedColumn = Place | null;

export interface Pasted {
    columns: PastedColumn[];
    rows: string[][];
}

/** What the cells of a first row say about their columns, when they are headers. */
function headOf(cells: readonly string[], languages: readonly (string | null)[]): PastedColumn[] | null {
    const head = cells.map((cell) => (cell ? meaningOf('choices', cell) : null));
    const has = (key: string) => head.some((c) => c?.key === key);
    // Other words that people write above their columns.
    const plain = cells.map((cell): PastedColumn => {
        const word = cell.toLowerCase();
        if (['code', 'value', 'কোড'].includes(word)) return { key: 'name', language: null };
        const language = languages.find(
            (x) => x && word && [x, ...x.split(/\s*[()]/)].some((y) => y.toLowerCase() === word),
        );
        return language ? { key: 'label', language } : null;
    });
    if (has('name')) return head;
    if (has('label')) return head.map((c, i) => (plain[i]?.key === 'name' ? plain[i]! : c));
    // As every one is known, they are not choices themselves.
    return cells.length > 1 && plain.every(Boolean) ? plain : null;
}

/**
 * Reads lines of text or a table from a spreadsheet. With headers they say what is what; without them the first
 * column holds the codes when it looks like codes, and the others the wording, one for each language.
 */
export function readChoices(
    text: string,
    languages: readonly (string | null)[],
    first: string | null,
): Pasted {
    const table = readTable(text);
    const width = Math.max(0, ...table.map((row) => row.length));
    const head = headOf(table[0] ?? [], languages);
    if (head && table.length > 1)
        return {
            columns: Array.from({ length: width }, (_, i) => {
                const c = head[i] ?? null;
                return c?.key === 'list_name' ? null : c;
            }),
            rows: table.slice(1),
        };
    const cells = table.map((row) => row[0] ?? '');
    const codes =
        width > 1 &&
        new Set(cells).size === cells.length &&
        cells.every((cell) => /^[a-z0-9_.-]+$/.test(cell));
    const order = [first, ...languages.filter((x) => x !== first)];
    return {
        columns: Array.from({ length: width }, (_, i): PastedColumn => {
            if (codes && i === 0) return { key: 'name', language: null };
            const language = order[i - Number(codes)];
            return language === undefined ? null : { key: 'label', language };
        }),
        rows: table,
    };
}

/** The choices of a list into which nobody has written anything yet. */
function emptyChoices(book: Workbook, list: string): number[] {
    const sheet = sheetOf(book, 'choices');
    const own = sheet ? placesOf(sheet, 'list_name', null) : [];
    return (listsOf(book).get(list)?.choices ?? [])
        .filter(({ row }) =>
            sheet!.rows[row]!.cells.every((cell, i) => own.includes(i) || !textOf(cell).trim()),
        )
        .map((x) => x.id);
}

/**
 * Puts what was pasted into a list: before the choice `at`, or at the end. A choice whose code is there already
 * takes over the wording that came with it, so that a translated table can be pasted over the first one. The empty
 * choices with which a new question begins make room.
 */
export function pasteChoices(
    book: Workbook,
    list: string,
    pasted: string | Pasted,
    at: number | null,
    language: string | null,
    published?: KnownCodes,
): Workbook {
    const inRecords = codesInRecords(book, list, published);
    const empty = emptyChoices(book, list);
    const { columns, rows } = typeof pasted === 'string' ? readChoices(pasted, [language], language) : pasted;
    const filled = rows.filter((row) => columns.some((c, i) => c && row[i]));
    const more = columns.flatMap((c, i) =>
        c && c.key !== 'name' && filled.some((row) => row[i]) ? [{ ...c, i }] : [],
    );
    const own = columns.findIndex((c) => c?.key === 'name');
    const wording = more.find((c) => c.key === 'label');
    const wanted = [{ key: 'list_name', language: null }, { key: 'name', language: null }, ...more];
    let next = wanted.reduce((b, c) => withColumn(b, 'choices', c.key, c.language).book, book);
    const sheet = sheetOf(next, 'choices')!;
    const before = listsOf(next).get(list)?.choices ?? [];
    const byCode = new Map(before.map((x) => [x.name, x.id]));
    const taken = new Set(byCode.keys());
    const first = firstNumber(taken);
    const known: { id: number; row: readonly string[] }[] = [];
    const fresh = filled.flatMap((row): SheetRow[] => {
        const code =
            (own < 0 ? '' : row[own]) ||
            newCode(wording ? (row[wording.i] ?? '') : '', taken, inRecords, first);
        const id = own < 0 ? undefined : byCode.get(code);
        if (id !== undefined) {
            known.push({ id, row });
            return [];
        }
        taken.add(code);
        const cells: Cell[] = [];
        const put = (key: string, its: string | null, text: string | undefined) =>
            (cells[placesOf(sheet, key, its)[0]!] = text || null);
        put('list_name', null, list);
        put('name', null, code);
        for (const c of more) put(c.key, c.language, row[c.i]);
        return [withCells(newRow(), Array.from(cells))];
    });
    const start = before.find((x) => x.id === at)?.row ?? placeIn(next, list, undefined);
    next = insertRows(next, 'choices', start, fresh);
    const places = new Map(
        listsOf(next)
            .get(list)
            ?.choices.map((x) => [x.id, x.row]),
    );
    for (const { id, row } of known)
        for (const c of more)
            if (row[c.i]) next = withValue(next, 'choices', places.get(id)!, c.key, row[c.i]!, c.language);
    return fresh.length ? removeChoices(next, empty) : next;
}

/**
 * Puts a piece of a spreadsheet over the table of a list: its first cell into the choice `id` and the first of
 * `columns`, the others to the right of it and below. What reaches beyond the end makes new choices.
 */
export function fillChoices(
    book: Workbook,
    list: string,
    id: number,
    columns: readonly Place[],
    text: string,
    published?: KnownCodes,
): Workbook {
    const inRecords = codesInRecords(book, list, published);
    const table = readTable(text);
    const before = listsOf(book).get(list)?.choices ?? [];
    const first = before.findIndex((x) => x.id === id);
    if (first < 0) return book;
    let next = book;
    for (let n = before.length; n < first + table.length; n++) next = addChoice(next, list).book;
    const choices = listsOf(next).get(list)!.choices;
    const taken = new Set(choices.map((x) => x.name));
    table.forEach((cells, i) => {
        const { row, name, id: at } = choices[first + i]!;
        cells.slice(0, columns.length).forEach((cell, j) => {
            const { key, language } = columns[j]!;
            if (key !== 'name') next = withValue(next, 'choices', row, key, cell, language);
            else if (!codeProblem(next, at, cell)) next = renameChoice(next, at, cell);
        });
        const wording = columns.findIndex((c) => c.key === 'label');
        if (name || columns.slice(0, cells.length).some((c, j) => c.key === 'name' && cells[j])) return;
        const code = newCode(cells[wording] ?? '', taken, inRecords);
        taken.add(code);
        next = withValue(next, 'choices', row, 'name', code);
    });
    return next;
}
