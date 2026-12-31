// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Cell, Sheet, SheetRow, Workbook } from '@/converter/types';
import type { Spot } from '../session';
import { isFile, languagesForFile } from './languages';
import { nameFrom, usesOf } from './names';
import { newest } from './newest';
import { isYes, type Item, outlineOf, readType } from './outline';
import { settingOf } from './settings';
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

const lists = newest((sheet: Sheet): ReadonlyMap<string, List> => {
    const found = new Map<string, { name: string; choices: Choice[] }>();
    sheet.rows.forEach((row, at) => {
        const name = valueOf(sheet, row, 'list_name');
        if (!name) return;
        const list = found.get(name) ?? { name, choices: [] };
        found.set(name, list);
        list.choices.push({ row: at, id: idOf(row), name: valueOf(sheet, row, 'name') });
    });
    return found;
});
const NONE: ReadonlyMap<string, List> = new Map();

/** The lists of choices in the order in which they first appear. */
export function listsOf(book: Workbook, role: ChoiceRole = 'choices'): ReadonlyMap<string, List> {
    const sheet = sheetOf(book, role);
    return sheet ? lists(sheet) : NONE;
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
/** The list that a type names, unless it is a file or a repeat. */
const listIn = ({ type, list }: Pick<Item, 'type' | 'list'>): string =>
    OWN_LIST.has(type) || type === 'begin_loop' ? list : '';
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
            const used = new Set([...namedIn(row), listIn(item)]);
            if (item.kind === 'block') {
                for (const key of BLOCK_LISTS) used.add(valueOf(sheet, row, key));
                // The questions in it are no items of their own.
                for (const inner of sheet.rows.slice(item.row + 1, item.last))
                    for (const list of [...namedIn(inner), listIn(readType(valueOf(sheet, inner, 'type')))])
                        used.add(list);
            }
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
    return new Set(
        usersOf(book, list).flatMap((id) => {
            const item = byId.get(id)!;
            if (item.kind === 'block') return known ? codesOfBlock(book, item, list, known) : [];
            return [...(known?.get(item.name) ?? [])];
        }),
    );
}

/**
 * The same for a block of KoboToolbox. The converter makes a question of each of its rows; a matrix has them once for
 * every choice of its list, whose code is then the beginning of their names: cow_number.
 */
function codesOfBlock(book: Workbook, block: Item, list: string, known: KnownCodes): string[] {
    const sheet = sheetOf(book, 'survey')!;
    const own = BLOCK_LISTS.map((key) => valueOf(sheet, sheet.rows[block.row], key)).find(Boolean) ?? '';
    const matrix = block.type === 'begin_kobomatrix';
    const lines = matrix ? (listsOf(book).get(own)?.choices ?? []).map((x) => `${x.name}_`) : [''];
    return sheet.rows.slice(block.row + 1, block.last).flatMap((row) => {
        const name = valueOf(sheet, row, 'name');
        if (!name) return [];
        const asked = listIn(readType(valueOf(sheet, row, 'type'))) || (matrix ? '' : own);
        const codes = asked === list ? lines.flatMap((line) => [...(known.get(line + name) ?? [])]) : [];
        const names = matrix && own === list ? [...known.keys()].filter((x) => x.endsWith(`_${name}`)) : [];
        return [...codes, ...names.map((x) => x.slice(0, -name.length - 1))];
    });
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
    return withValue(book, 'survey', item.row, 'type', typeWith(text, item.list, to));
}

function typeWith(text: string, now: string, to: { list?: string; type?: string; other?: boolean }): string {
    const own = OTHER.exec(text)?.[0] ?? '';
    const plain = own ? text.slice(0, -own.length) : text;
    // The list is the last word.
    const start = to.type ?? plain.slice(0, plain.length - now.length).trim();
    const other = to.other === undefined ? own : to.other ? own || ' or_other' : '';
    return `${start} ${to.list ?? now}${other}`;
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
    first: string | undefined,
): string {
    const code = codeFrom(wording, taken);
    if (!code || !first || NUMBER.test(code)) return code;
    const digits = first.startsWith('0') ? first.length : 1;
    for (let n = Number(first); ; n++) {
        const next = `${n}`.padStart(digits, '0');
        if (!taken.has(next) && !inRecords.has(next)) return next;
    }
}

/**
 * The codes that were made here from a wording, by the number of the choice, each with the wording and its language.
 * Any other one came with the form or from a person, and stays, whatever it looks like.
 */
const made = new Map<number, Set<string>>();
const madeOf = (code: string, wording: string, language: string | null) =>
    JSON.stringify([code, textOf(wording), language]);
function remember(id: number, code: string, wording: string, language: string | null): void {
    if (code) made.set(id, (made.get(id) ?? new Set()).add(madeOf(code, wording, language)));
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
export const formulaPlaces = (sheet: Sheet): { i: number; key: string }[] =>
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

interface Filtered {
    role: ChoiceRole;
    list: string;
    key: string;
}
/** The filters that let a column of another list equal the answer of one of these questions. */
function filteredBy(book: Workbook, names: readonly string[]): Filtered[] {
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
        const role = item.type === 'select_one_external' ? 'external_choices' : 'choices';
        return shapes
            .flatMap((shape) => [...filter.matchAll(shape)].map((x) => x[1]!))
            .filter((key) => key !== 'name' && key !== 'label')
            .map((key) => ({ role, list: item.list, key }));
    });
}

/** The rows of a list that belong to a code: those that have it in this column. */
function belonging(book: Workbook, { role, list, key }: Filtered, code: string): number[] {
    const sheet = sheetOf(book, role)!;
    const all = listsOf(book, role).get(list)?.choices ?? [];
    return all.map(({ row }) => row).filter((row) => valueOf(sheet, sheet.rows[row], key) === code);
}

const literal = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, String.raw`\$&`);
const answerOf = (names: readonly string[]) =>
    String.raw`\$\{\s*(?:last-saved#)?(?:${names.map(literal).join('|')})\s*\}`;
/** The answer of any question. */
const ANSWER = String.raw`\$\{[^}]*\}`;
const ITSELF = String.raw`(?<![\w.\])/])\.(?![\w./])`;
/** The code of a choice, in a filter of its list. */
const OF_CHOICE = String.raw`(?<![\w.:/@$\{-])name(?![\w.:/-]|\s*\()`;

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
    if (asked.some((x) => x.kind === 'block' && namesMatrix(book, x, list, code))) return true;
    return filteredBy(book, namesOf(asked)).some((filtered) => belonging(book, filtered, code).length > 0);
}

/** Whether anything uses one of the questions that a matrix makes for this choice, see codesOfBlock(). */
function namesMatrix(book: Workbook, block: Item, list: string, code: string): boolean {
    const sheet = sheetOf(book, 'survey')!;
    if (valueOf(sheet, sheet.rows[block.row], 'kobo--matrix_list') !== list) return false;
    return sheet.rows
        .slice(block.row + 1, block.last)
        .some((row) => usesOf(book, `${code}_${valueOf(sheet, row, 'name')}`).length > 0);
}

const namesOf = (items: readonly Item[]): string[] => [...new Set(items.map((x) => x.name).filter(Boolean))];

/**
 * Gives a choice another code, and with it the rules that compare an answer with it, the filters of its list, the start
 * values, and the choices of other lists that belong to it. For what is left then see codeLeft().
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
    for (const filtered of filteredBy(book, names))
        for (const row of belonging(next, filtered, from))
            next = withValue(next, filtered.role, row, filtered.key, to);
    const own = new Map(asked.map((x) => [x.row, x]));
    const inList = new RegExp(
        String.raw`(instance\(\s*(?:'${literal(list.name)}'|"${literal(list.name)}")\s*\)/root/item\[)([^\]]*)`,
        'gu',
    );
    return withFormulas(next, (text, key, row) => {
        if (!text.includes(from)) return text;
        const mine = own.get(row);
        if (mine && key === 'default' && !/[${}'"()]/.test(text))
            return text.replace(/\S+/g, (word) => (word === from ? to : word));
        const subjects = names.length ? [answerOf(names)] : [];
        if (mine) subjects.push(ITSELF);
        if (key === 'choice_filter' && mine?.list === list.name && mine.type !== 'select_one_external')
            subjects.push(OF_CHOICE);
        return inFormula(text, subjects, from, to).replace(
            inList,
            (_, before: string, inside: string) => before + inFormula(inside, [OF_CHOICE], from, to),
        );
    });
}

/** The formulas about a question of this list that still have a code as a text, after it was changed. */
export function codeLeft(book: Workbook, list: string, code: string): Spot[] {
    const outline = outlineOf(book);
    if (
        !code ||
        listsOf(book)
            .get(list)
            ?.choices.some((x) => x.name === code)
    )
        return [];
    const asked = usersOf(book, list).map((x) => outline.byId.get(x)!);
    const names = namesOf(asked);
    const isAsked = names.length ? new RegExp(answerOf(names), 'u') : null;
    const own = new Set(asked.map((x) => x.row));
    return formulasIn(book).flatMap(({ role, at, key, text }) => {
        const mine = role === 'survey' && own.has(at) && new RegExp(ITSELF, 'u').test(text);
        if (!mine && !isAsked?.test(text)) return [];
        // Compared with the answer of a question it is a code of that one, or it would have been changed.
        // So it is behind "name" in a filter: it belongs to the list that is filtered.
        const rest = inFormula(text, key === 'choice_filter' ? [ANSWER, OF_CHOICE] : [ANSWER], code, '');
        if (!rest.includes(`'${code}'`) && !rest.includes(`"${code}"`)) return [];
        return [{ role, ...(role === 'survey' && { id: idOf(sheetOf(book, role)!.rows[at]!) }), key }];
    });
}

/** Every expression of the form. */
const formulasIn = (book: Workbook) =>
    (['survey', 'settings', 'entities'] as const).flatMap((role) => {
        const sheet = sheetOf(book, role);
        const places = sheet ? formulaPlaces(sheet) : [];
        return (sheet?.rows ?? []).flatMap((row, at) =>
            places.flatMap(({ i, key }) => {
                const text = textOf(row.cells[i]);
                return text ? [{ role, at, i, key, text }] : [];
            }),
        );
    });

/** The form with other expressions. `row` is that of the question, and -1 on other sheets. */
const withFormulas = (book: Workbook, change: (text: string, key: string, row: number) => string): Workbook =>
    formulasIn(book).reduce((next, { role, at, i, key, text }) => {
        const changed = change(text, key, role === 'survey' ? at : -1);
        return changed === text ? next : withCell(next, role, at, i, changed);
    }, book);

/**
 * The form after a question got several answers instead of one, or one instead of several. The rules that ask for one
 * of its choices go on asking for the same: to be this choice becomes to be among the answers, and the other way round.
 */
export function withAnswers(book: Workbook, item: Item, several: boolean): Workbook {
    const outline = outlineOf(book);
    const alone = !!item.name && outline.byName.get(item.name)!.length === 1;
    const external = new Set(
        outline.all.filter(({ type }) => type === 'select_one_external').map(({ row }) => row),
    );
    return withFormulas(book, (text, key, row) => {
        // Apps look these choices up in a table, by what is equal alone.
        if (key === 'choice_filter' && external.has(row)) return text;
        // Within [ ] a "." is something else.
        const mine = row === item.row && !text.includes('[');
        if (!mine && !(alone && text.includes('${'))) return text;
        const subject = `(${[...(alone ? [answerOf([item.name])] : []), ...(mine ? [ITSELF] : [])].join('|')})`;
        const column = key === 'choice_filter' ? String.raw`|[\p{L}_][\p{L}\p{M}\p{N}_.-]*` : '';
        const code = String.raw`('[^'\s]+'|"[^"\s]+"|-?\d+${column})`;
        // Only where it stands by itself between "and", "or", brackets and commas.
        const apart = (shape: string) =>
            new RegExp(
                String.raw`(?<=(?:^|[(,[]|\b(?:and|or)\b)\s*)${shape}(?=\s*(?:$|[),\]]|(?:and|or)\b))`,
                'gu',
            );
        if (several) {
            const among = (who: string, sign: string, what: string) => {
                const found = `selected(${who}, ${/^[-\d]/.test(what) ? `'${what}'` : what})`;
                return sign === '=' ? found : `not(${found})`;
            };
            return text
                .replace(apart(String.raw`${subject}\s*(!?=)\s*${code}`), (_, who, sign, what) =>
                    among(who, sign, what),
                )
                .replace(apart(String.raw`${code}\s*(!?=)\s*${subject}`), (_, what, sign, who) =>
                    among(who, sign, what),
                );
        }
        const among = String.raw`selected\(\s*${subject}\s*,\s*${code}\s*\)`;
        // A column stands first, as in the filters that are made here.
        const compared = (sign: string) => (_: string, who: string, what: string) =>
            /^['"\-\d]/.test(what) ? `${who} ${sign} ${what}` : `${what} ${sign} ${who}`;
        return text
            .replace(apart(String.raw`not\(\s*${among}\s*\)`), compared('!='))
            .replace(apart(among), compared('='));
    });
}

/** The formula with the new code where one of the subjects, such as an answer, is compared with the old one. */
function inFormula(text: string, subjects: readonly string[], from: string, to: string): string {
    // One with both kinds of quotes cannot stand in a formula. The person hears then where the old one still is.
    if (!subjects.length || (to.includes("'") && to.includes('"'))) return text;
    const subject = `(?:${subjects.join('|')})`;
    const quoted = String.raw`(?:'${literal(from)}'|"${literal(from)}"`;
    const code = `${quoted}${/^\d+$/.test(from) ? `|(?<![\\w.'"])${from}(?![\\w.'"])` : ''})`;
    const put = (old: string) => {
        const before = /^['"]/.exec(old)?.[0] ?? (/^\d+$/.test(to) ? '' : "'");
        const quote = before && to.includes(before) ? (before === "'" ? '"' : "'") : before;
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
 * Writes one cell of a choice. A code that was made here from the wording follows it, as long as no record and no rule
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
    if (choice.name) {
        const old = madeOf(choice.name, wordingOf(book, choice.row, 'label', language), language);
        if (!made.get(id)?.has(old) || inRecords.has(choice.name) || isNamed(book, list.name, choice.name))
            return next;
        // The number of a mark stays when words come behind it. "1" can still be on the way to "10", or to "2".
        if (NUMBER.test(choice.name) && !NUMBER.test(codeFrom(text, taken))) {
            if (!text.trim()) remember(id, choice.name, text, language);
            return next;
        }
    }
    const code = newCode(text, taken, inRecords, firstNumber(taken));
    remember(id, code, text, language);
    return withValue(next, 'choices', choice.row, 'name', code);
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
    // Row by row, because a block of KoboToolbox names lists in the rows within it too.
    const survey = sheetOf(book, 'survey');
    survey?.rows.forEach((row, at) => {
        const type = valueOf(survey, row, 'type');
        if (listIn(readType(type)) === list)
            next = withValue(next, 'survey', at, 'type', typeWith(type, list, { list: to }));
        for (const key of BLOCK_LISTS)
            if (valueOf(survey, row, key) === list) next = withValue(next, 'survey', at, key, to);
    });
    for (const role of ['survey', 'settings', 'entities'] as const)
        sheetOf(book, role)?.rows.forEach((row, at) => {
            if (!namedIn(row).includes(list)) return;
            row.cells.forEach((cell, i) => {
                const text = textOf(cell);
                const changed = text.replace(NAMED, (whole, a?: string, b?: string, c?: string) => {
                    if ((a ?? b ?? c) !== list) return whole;
                    // The name is the last thing in it: "instance('in'".
                    const start = whole.lastIndexOf(list);
                    return whole.slice(0, start) + to + whole.slice(start + list.length);
                });
                if (changed !== text) next = withCell(next, role, at, i, changed);
            });
        });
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
    const more = columns.flatMap((c, i) => {
        if (!c || c.key === 'name' || !filled.some((row) => row[i])) return [];
        const forAll = c.language === null && isFile(c.key);
        return (forAll ? languagesForFile(book) : [c.language]).map((its) => ({
            key: c.key,
            language: its,
            i,
        }));
    });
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
        const its = own < 0 ? '' : row[own];
        const text = wording ? (row[wording.i] ?? '') : '';
        const code = its || newCode(text, taken, inRecords, first);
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
        const added = withCells(newRow(), Array.from(cells));
        if (!its && wording) remember(idOf(added), code, text, wording.language);
        return [added];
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

/** Why a pasted block is not taken: the code, and its line in the block, or in the list where one would be lost. */
export interface Refusal {
    why: 'taken' | 'space' | 'published';
    code: string;
    row: number;
}

/**
 * Puts a piece of a spreadsheet over the table of a list: its first cell into the choice `id` and the first of
 * `columns`, the others to the right of it and below. What reaches beyond the end makes new choices.
 *
 * A code that comes with its wording takes the choice that has it along, with all that was not pasted: a list that was
 * sorted elsewhere is sorted here too. Codes alone are new ones for the choices beside them. Either all of it is taken
 * or nothing.
 */
export function fillChoices(
    book: Workbook,
    list: string,
    id: number,
    from: readonly Place[],
    text: string,
    published?: KnownCodes,
): { book: Workbook; refused?: Refusal } {
    const table = readTable(text).map((cells) => cells.slice(0, from.length));
    const columns = from.slice(0, Math.max(0, ...table.map((cells) => cells.length)));
    const before = listsOf(book).get(list)?.choices ?? [];
    const first = before.findIndex((x) => x.id === id);
    if (first < 0 || !table.length) return { book };
    const own = columns.findIndex((c) => c.key === 'name');
    const wording = columns.findIndex((c) => c.key === 'label');
    const codes = table.map((cells) => textOf(cells[own]));

    const block = before.slice(first, first + table.length);
    const left = new Set(block);
    const byCode = new Map(block.map((x) => [x.name, x]));
    const take = (x: Choice | undefined) => (x && left.delete(x) ? x : undefined);
    const lines = codes.map((code, i) => (code && code === block[i]?.name ? take(block[i]) : undefined));
    if (wording >= 0) codes.forEach((code, i) => (lines[i] ??= code ? take(byCode.get(code)) : undefined));
    lines.forEach((x, i) => (lines[i] = x ?? take(block[i])));

    const inRecords = codesInRecords(book, list, published);
    const refused = refusalOf(book, before, first, codes, lines, inRecords);
    if (refused) return { book, refused };

    // The rules about a choice that has only got another code follow it.
    const renamed = lines.flatMap((x, i) => {
        const same = columns.every(
            ({ key, language }, j) =>
                key !== 'label' || textOf(table[i]![j]) === wordingOf(book, x?.row ?? -1, key, language),
        );
        const other = !!x?.name && !!codes[i] && codes[i] !== x.name && same;
        return other && isNamed(book, list, x.name) ? [{ id: x.id, from: x.name, to: codes[i]! }] : [];
    });
    let next = renameChoices(book, renamed);

    const needed = columns.filter((_, j) => table.some((cells) => cells[j]));
    for (const { key, language } of [
        { key: 'list_name', language: null },
        { key: 'name', language: null },
        ...needed,
    ])
        next = withColumn(next, 'choices', key, language).book;
    const end = placeIn(next, list, undefined);
    const fresh = table.slice(block.length).map(newRow);
    if (fresh.length) next = insertRows(next, 'choices', end, fresh);
    const at = [...block.map((x) => x.row), ...fresh.map((_, i) => end + i)];
    const spare = [...[...left].map((x) => x.id), ...fresh.map(idOf)];
    next = arrange(
        next,
        lines.map((x) => x?.id ?? spare.shift()!),
        at,
    );

    const sheet = sheetOf(next, 'choices')!;
    const places = columns.map(({ key, language }) => placesOf(sheet, key, language));
    const rows = sheet.rows.slice();
    const taken = new Set([...before.filter((x) => !block.includes(x)), ...lines].map((x) => x?.name ?? ''));
    codes.forEach((code) => taken.add(code));
    const start = firstNumber(taken);
    table.forEach((line, i) => {
        const row = rows[at[i]!]!;
        // Nothing stays of a choice that had to go.
        const cells: Cell[] = lines[i] ? row.cells.slice() : [];
        const put = (there: readonly number[], text: string) => {
            const holds = there.filter((n) => textOf(cells[n]));
            if (!text) for (const n of holds) cells[n] = null;
            else if (textOf(cells[holds[0] ?? -1]) !== textOf(text)) cells[holds[0] ?? there[0]!] = text;
        };
        if (!lines[i]) put(placesOf(sheet, 'list_name', null), list);
        line.forEach((text, j) => (j !== own || text) && put(places[j]!, text));
        if (!codes[i] && !lines[i]?.name && wording >= 0) {
            const code = newCode(line[wording] ?? '', taken, inRecords, start);
            taken.add(code);
            put(placesOf(sheet, 'name', null), code);
            remember(idOf(row), code, line[wording] ?? '', columns[wording]!.language);
        }
        if (cells.length !== row.cells.length || cells.some((cell, n) => cell !== row.cells[n]))
            rows[at[i]!] = withCells(row, cells);
    });
    return {
        book: rows.some((row, i) => row !== sheet.rows[i]) ? withSheet(next, { ...sheet, rows }) : next,
    };
}

/** What is wrong with codes that shall go into the lines of a block; `lines` are the choices that will stand there. */
function refusalOf(
    book: Workbook,
    before: readonly Choice[],
    first: number,
    codes: readonly string[],
    lines: readonly (Choice | undefined)[],
    inRecords: ReadonlySet<string>,
): Refusal | undefined {
    const count = (names: readonly string[]) => {
        const all = new Map<string, number>();
        for (const name of names) all.set(name, (all.get(name) ?? 0) + 1);
        return all;
    };
    const had = count(before.map((x) => x.name));
    const others = [...before.slice(0, first), ...before.slice(first + codes.length)].map((x) => x.name);
    const now = count([...others, ...lines.flatMap((x, i) => (x && !codes[i] ? [x.name] : []))]);
    const doubles = isYes(settingOf(book, 'allow_choice_duplicates'));
    for (const [i, code] of codes.entries()) {
        if (!code) continue;
        if (/\s/.test(code)) return { why: 'space', code, row: i + 1 };
        now.set(code, (now.get(code) ?? 0) + 1);
        // One that was there twice before is no fault of the block.
        if (!doubles && now.get(code)! > Math.max(1, had.get(code) ?? 0))
            return { why: 'taken', code, row: i + 1 };
    }
    // A code of records must not go, nor come to stand for another choice.
    const lost = before.findIndex(({ name }, i) => {
        if (!inRecords.has(name) || i < first || i >= first + codes.length) return false;
        const line = codes.indexOf(name);
        return !now.has(name) || (line >= 0 && !!lines[line] && lines[line].name !== name);
    });
    return lost < 0 ? undefined : { why: 'published', code: before[lost]!.name, row: lost + 1 };
}

/** Several at once, also where one takes the code that another one had. */
function renameChoices(book: Workbook, all: readonly { id: number; from: string; to: string }[]): Workbook {
    const left = new Map(all.map((x) => [x.from, x]));
    let next = book;
    while (left.size) {
        const free = [...left.values()].find((x) => !left.has(x.to));
        const one = free ?? [...left.values()][0]!;
        left.delete(one.from);
        // Two that change their codes over need a third one for a moment.
        next = renameChoice(next, one.id, free ? one.to : '~');
        if (!free) left.set('~', { ...one, from: '~' });
    }
    return next;
}
