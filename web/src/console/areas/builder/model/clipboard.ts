// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Cell, Sheet, SheetRole, SheetRow, Workbook } from '@/converter/types';
import { isListName, type List, listsOf, renameList, usersOf } from './choices';
import { isFile, type Language, languagesForFile, languagesOf } from './languages';
import { fallbackFor, makeName, numbered, takenNames, withNames } from './names';
import { type Item, outlineOf, readType } from './outline';
import {
    columnsOf,
    copyOf,
    idOf,
    insertRows,
    type Meaning,
    meaningOf,
    placesOf,
    sheetOf,
    textOf,
    TRANSLATED,
    valueOf,
    withCells,
    withColumn,
    withRole,
} from './sheets';
import { readTable, writeTable } from './table';
import { endOf, isWithin, type Position, rootsOf, rowAt } from './tree';
import { TYPES } from './types';

// Copying questions within a form, into another one, and to and from a spreadsheet.

/** Rows of a sheet as they are kept for pasting: the headers of their columns, and the cells. */
export interface ClipSheet {
    headers: readonly string[];
    rows: readonly (readonly Cell[])[];
}
/** Questions, and the lists of choices they use. It is plain data, so that it can also go through JSON. */
export interface Clip {
    rows: ClipSheet;
    choices: ClipSheet;
    /** Lists of select_one_external, which stand on a sheet of their own. */
    external: ClipSheet;
}

const NOTHING: ClipSheet = { headers: [], rows: [] };

/** Some rows of a sheet, with the columns that say something in them. */
function part(sheet: Sheet, rows: readonly (readonly Cell[])[]): ClipSheet {
    const places = columnsOf(sheet).flatMap((column, i) =>
        column && rows.some((cells) => textOf(cells[i])) ? [i] : [],
    );
    return {
        headers: places.map((i) => textOf(sheet.columns[i]!.header)),
        rows: rows.map((cells) => places.map((i) => cells[i] ?? null)),
    };
}

export function clipOf(book: Workbook, ids: readonly number[]): Clip {
    const sheet = sheetOf(book, 'survey');
    if (!sheet) return { rows: NOTHING, choices: NOTHING, external: NOTHING };
    const outline = outlineOf(book);
    const rows: Cell[][] = [];
    const copy = (item: Item) => {
        for (let at = item.row; at <= item.last; at++) {
            const { cells } = copyOf(sheet.rows[at]!);
            if (cells.some((cell) => textOf(cell))) rows.push(cells);
        }
        // A group that nobody has ended gets its end, or else it would take in what follows it elsewhere.
        for (const open of unended(book, item)) {
            const cells: Cell[] = [];
            cells[placesOf(sheet, 'type')[0]!] = open.type.replace(/^begin_/, 'end_');
            rows.push(Array.from(cells, (cell) => cell ?? null));
        }
    };
    rootsOf(outline, ids).forEach(copy);
    const all = new Set(ids);
    const lists = (role: 'choices' | 'external_choices'): ClipSheet => {
        const choices = sheetOf(book, role);
        if (!choices) return NOTHING;
        const used = [...listsOf(book, role).values()].filter((list) =>
            usersOf(book, list.name).some((id) => isWithin(outline.byId.get(id), all)),
        );
        return part(
            choices,
            used.flatMap((list) => list.choices.map(({ row }) => copyOf(choices.rows[row]!).cells)),
        );
    };
    return { rows: part(sheet, rows), choices: lists('choices'), external: lists('external_choices') };
}

/** Groups at the end of an item that have no end of their own, the innermost first. */
function unended(book: Workbook, item: Item): Item[] {
    if (item.kind === 'question' || item.kind === 'stray') return [];
    const inner = item.children.at(-1);
    return [...(inner ? unended(book, inner) : []), ...(endOf(book, item) < 0 ? [item] : [])];
}

/**
 * The questions as tables for a spreadsheet: first the rows of the sheet "survey" with their headers, then, after an
 * empty line, those of "choices".
 */
export function clipText(clip: Clip): string {
    const table = ({ headers, rows }: ClipSheet) =>
        writeTable([headers, ...rows.map((cells) => cells.map(raw))]);
    return [clip.rows, clip.choices, clip.external]
        .filter(({ rows }) => rows.length)
        .map(table)
        .join('\n\n');
}
const raw = (cell: Cell) => (typeof cell === 'string' ? cell : (cell?.v ?? ''));

/** Numbers and signs before the questions of a list in a text document: "1.", "(2)", "•", "৩।". */
const BULLET = /^(?:[-–•*▪◦·]|\(?[\d০-৯]{1,3}[.)।:]?|\(?[a-zA-Z][.)])$/;
const BULLET_BEFORE = /^(?:[-–•*▪◦·]|\(?[\d০-৯]{1,3}[.)।:]|\(?[a-zA-Z][.)])\s+/;

/**
 * Reads what was copied in a spreadsheet or a text: a table with headers as in XLSForm, rows of one without them, or
 * one wording in each line, which becomes a question for text.
 */
export function clipFromText(text: string): Clip | null {
    const table = readTable(text);
    if (!table.length) return null;
    const isType = (cell: string | undefined) => {
        const { type, begin, end } = readType(cell ?? '');
        return !!(begin ?? end) || TYPES.has(type);
    };
    const survey = headed(table, 'survey', 'type');
    const choicesAt = table.findIndex((_, i) => headed(table.slice(i), 'choices', 'list_name'));
    if (survey) {
        const rows = table.slice(1, choicesAt < 0 ? undefined : choicesAt);
        const choices = choicesAt < 0 ? [] : table.slice(choicesAt);
        // A second table of choices belongs to select_one_external.
        const next = choices.findIndex((_, i) => i > 0 && headed(choices.slice(i), 'choices', 'list_name'));
        const [own, external] = next < 0 ? [choices, []] : [choices.slice(0, next), choices.slice(next)];
        const lists = ([headers = [], ...all]: string[][]) => ({ headers, rows: all });
        return rows.length
            ? { rows: { headers: table[0]!, rows }, choices: lists(own), external: lists(external) }
            : null;
    }
    if (choicesAt === 0) return null;
    // Without the line of headers: the first columns are those that nearly every form begins with.
    if (
        table[0]!.length > 1 &&
        isType(table[0]![0]) &&
        table.every((row) => !row[0] || /^[\w-]+( \S+)*$/.test(row[0]))
    )
        return {
            rows: { headers: ['type', 'name', 'label'], rows: table.map((row) => row.slice(0, 3)) },
            choices: NOTHING,
            external: NOTHING,
        };
    const wording = table
        .map((row) => row.filter((cell) => cell && !BULLET.test(cell)).join(' '))
        .map((line) => line.replace(BULLET_BEFORE, '').trim())
        .filter(Boolean);
    return wording.length
        ? {
              rows: { headers: ['type', 'label'], rows: wording.map((line) => ['text', line]) },
              choices: NOTHING,
              external: NOTHING,
          }
        : null;
}

/** Whether the first line has the headers of a sheet: this column and another one that is known. */
function headed(table: readonly string[][], role: SheetRole, key: string): boolean {
    const keys = (table[0] ?? []).filter(Boolean).map((cell) => meaningOf(role, cell).key);
    return keys.includes(key) && keys.some((other) => other === 'name' || other === 'label');
}

/** The clip as a small form of its own, in which names and lists can be changed like in any other. */
function formOf(clip: Clip): Workbook {
    const sheet = (role: SheetRole, { headers, rows }: ClipSheet): Sheet[] =>
        headers.length
            ? [
                  {
                      name: role,
                      role,
                      columns: headers.map((header) => ({ header })),
                      rows: rows.map((cells) => withCells({ cells: [] }, cells)),
                  },
              ]
            : [];
    return {
        schema: 'obhijatra-workbook/1',
        sheets: [
            ...sheet('survey', clip.rows),
            ...sheet('choices', clip.choices),
            ...sheet('external_choices', clip.external),
        ],
    };
}

/** Where a column of copied questions goes in this form. That may be nowhere, or into several. */
type Place = (column: Meaning) => readonly Meaning[];

/**
 * Finds the languages of copied questions among those of the form: by name, by code, and what has no language in the
 * main one. A form without any wording takes over all of them.
 */
function languagesFor(book: Workbook, from: Workbook): { place: Place; left: readonly string[] } {
    const mine = languagesOf(book);
    const theirs = languagesOf(from);
    const empty = mine.length === 1 && mine[0]!.name === null && !hasWording(book);
    const plainName = (name: string) => name.replace(/\(.*/, '').trim().toLowerCase();
    const into = new Map<string | null, string | null>();
    const match = (others: readonly Language[], same: (one: Language, other: Language) => boolean) => {
        for (const other of others) {
            if (into.has(other.name)) continue;
            const found = mine.find((one) => ![...into.values()].includes(one.name) && same(one, other));
            if (found) into.set(other.name, found.name);
        }
    };
    if (empty) for (const { name } of theirs) into.set(name, name);
    match(theirs, (one, other) => one.name === other.name);
    match(theirs, (one, other) => !!other.code && one.code === other.code);
    match(theirs, (one, other) => !!other.title && plainName(one.title) === plainName(other.title));
    // Only one side names its language: then the main one is most probably meant.
    match(
        theirs.slice(0, 1),
        (one, other) => one === mine[0] && (one.name === null) !== (other.name === null),
    );
    const names = theirs.map((x) => x.name);
    const files = empty ? (names.includes(null) ? [null] : names) : languagesForFile(book);
    return {
        place: (column) => {
            const { key } = column;
            if (!TRANSLATED.includes(key)) return [column];
            // A picture for all languages stays one.
            if (column.language === null && isFile(key)) return files.map((language) => ({ key, language }));
            const language = into.get(column.language);
            return language === undefined ? [] : [{ key, language }];
        },
        left: theirs.flatMap(({ name }) => (name === null || into.has(name) ? [] : [name])),
    };
}

const hasWording = (book: Workbook): boolean => {
    const sheet = sheetOf(book, 'survey');
    return !!sheet?.rows.some((row) => valueOf(sheet, row, 'label'));
};

/** Columns in which KoboToolbox numbers its questions; a copy with the same number would confuse it. */
const NUMBERED = /^(\$.*|kuid)$/;

/** Copied questions with names that are free in the form, also where one of them asks for another. */
function withFreeNames(book: Workbook, from: Workbook): Workbook {
    const survey = sheetOf(from, 'survey')!;
    const there = sheetOf(book, 'survey');
    const entities = sheetOf(book, 'entities')?.rows.length;
    const taken = new Set([...takenNames(book), ...takenNames(from)]);
    const inForm = takenNames(book);
    const names = new Map<string, string>();
    for (const row of survey.rows) {
        const name = valueOf(survey, row, 'name');
        // The log of a visit has to be called "audit".
        if (!name || !inForm.has(name) || names.has(name) || valueOf(survey, row, 'type') === 'audit')
            continue;
        const free = numbered(name, taken);
        taken.add(free);
        names.set(name, free);
    }
    const items = outlineOf(from).byId;
    const saved = new Set(there?.rows.map((row) => valueOf(there, row, 'save_to')));
    const rename = (name: string) => names.get(name) ?? null;
    const places = {
        name: placesOf(survey, 'name'),
        saveTo: placesOf(survey, 'save_to'),
    };
    return {
        ...from,
        sheets: from.sheets.map((sheet) => ({
            ...sheet,
            rows: sheet.rows.map((row) => {
                const cells: Cell[] = withNames(row, rename).cells.map((cell, i) =>
                    NUMBERED.test(columnsOf(sheet)[i]?.key ?? '') ? null : cell,
                );
                if (sheet.role !== 'survey') return withCells(row, cells);
                const free = names.get(valueOf(survey, row, 'name'));
                if (free) for (const i of places.name) if (textOf(cells[i])) cells[i] = free;
                // A property of a shared list takes its value from one question, and needs the sheet "entities".
                const to = valueOf(survey, row, 'save_to');
                if (to && (!entities || saved.has(to))) for (const i of places.saveTo) cells[i] = null;
                const item = items.get(idOf(row));
                const label = valueOf(survey, row, 'label');
                if (item && !item.name && item.type && item.type !== 'note' && item.kind !== 'stray') {
                    const name = makeName(item.id, label, fallbackFor(item.type), taken);
                    taken.add(name);
                    cells[places.name[0] ?? survey.columns.length] = name;
                }
                return withCells(
                    row,
                    Array.from(cells, (cell) => cell ?? null),
                );
            }),
            ...(sheet.role === 'survey' &&
                !places.name.length && { columns: [...sheet.columns, { header: 'name' }] }),
        })),
    };
}

/** What a list says in the columns that the copied one has, to tell whether two are the same. */
function contentOf(sheet: Sheet, list: List, columns: readonly Meaning[]): string {
    return JSON.stringify(
        list.choices.map(({ row }) =>
            columns.map(({ key, language }) => valueOf(sheet, sheet.rows[row], key, language)),
        ),
    );
}

/** Puts rows into a sheet, each cell into the column that has the same meaning there. */
function putRows(
    book: Workbook,
    from: Sheet,
    rows: readonly SheetRow[],
    place: Place,
    at?: number,
): Workbook {
    const { role } = from;
    const wanted = columnsOf(from).map((column, i) =>
        column && rows.some((row) => textOf(row.cells[i])) ? place(column) : [],
    );
    const next = wanted
        .flat()
        .reduce((b, column) => withColumn(b, role, column.key, column.language).book, withRole(book, role));
    const sheet = sheetOf(next, role)!;
    const forAll = ({ i }: { i: number }) => Number(columnsOf(from)[i]!.language === null);
    const places = wanted
        .flatMap((all, i) => all.map((x) => ({ i, to: placesOf(sheet, x.key, x.language)[0]! })))
        // A picture of one language goes before the one for all.
        .sort((a, b) => forAll(a) - forAll(b));
    const put = rows.map((row) => {
        const cells: Cell[] = sheet.columns.map(() => null);
        for (const { i, to } of places) cells[to] ||= row.cells[i] ?? null;
        return withCells(row, cells);
    });
    return insertRows(next, role, at ?? sheet.rows.length, put);
}

/**
 * Puts copied questions into a form. Names and lists that are there already get another name; a list with the same
 * choices is shared. `left` names the languages that this form does not have: their wording stays out. `own` says that
 * the questions are from this form as it is now.
 */
export function pasteClip(
    book: Workbook,
    clip: Clip,
    to: Position,
    own = false,
): { book: Workbook; ids: number[]; left: readonly string[] } {
    let from = formOf(clip);
    if (!sheetOf(from, 'survey')?.rows.length) return { book, ids: [], left: [] };
    const { place, left } = languagesFor(book, from);
    from = withFreeNames(book, from);
    let next = book;
    for (const role of ['choices', 'external_choices'] as const) {
        const theirs = sheetOf(from, role);
        if (!theirs) continue;
        const mine = sheetOf(book, role);
        const there = listsOf(book, role);
        const lists = [...listsOf(from, role).values()];
        const taken = new Set([...there.keys(), ...lists.map(({ name }) => name)]);
        const named = columnsOf(theirs).filter(
            (column) => column && column.key !== 'list_name' && !NUMBERED.test(column.key),
        ) as Meaning[];
        const compared = named.flatMap((column) => place(column).map(() => column));
        const placed = named.flatMap(place);
        const wording = compared.filter(({ key }) => key === 'label');
        const called = lists.map((list) => {
            const content = contentOf(theirs, list, compared);
            // Many lists have the codes 1 and 2: without a wording that is the same they can be about anything.
            const worded =
                own ||
                list.choices.some(({ row }) =>
                    wording.some(({ key, language }) => valueOf(theirs, theirs.rows[row], key, language)),
                );
            const same = (other: List | undefined) =>
                worded && !!other && contentOf(mine!, other, placed) === content;
            // A list that got another name when it was pasted before is found by what is in it.
            const shared = same(there.get(list.name))
                ? list.name
                : [...there.values()].find((other) => isListName(other.name) && same(other))?.name;
            // One with an apostrophe is no name to give.
            const free = () => numbered(list.name.replace(/['‘’]/g, ''), taken);
            const name = shared ?? (there.has(list.name) ? free() : list.name);
            taken.add(name);
            return { list, name, shared: shared !== undefined };
        });
        const rows = called.flatMap(({ list, name, shared }) =>
            shared
                ? []
                : list.choices.map(({ row }) => {
                      const cells = theirs.rows[row]!.cells.slice();
                      cells[placesOf(theirs, 'list_name')[0]!] = name;
                      return withCells(theirs.rows[row]!, cells);
                  }),
        );
        if (rows.length) next = putRows(next, theirs, rows, place);
        // In two steps, so that two lists can change their names over.
        const other = called.filter(({ list, name }) => list.name !== name);
        other.forEach(({ list }, i) => (from = renameList(from, list.name, `~${i}`)));
        other.forEach(({ name }, i) => (from = renameList(from, `~${i}`, name)));
    }
    const survey = sheetOf(from, 'survey')!;
    const ids = outlineOf(from).items.map((item) => item.id);
    return { book: putRows(next, survey, survey.rows, place, rowAt(book, to)), ids, left };
}
