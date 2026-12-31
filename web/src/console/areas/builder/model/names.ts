// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Cell, SheetRole, SheetRow, Workbook } from '@/converter/types';
import { composed } from '@/lib/search';
import { type Item, outlineOf } from './outline';
import { columnsOf, idOf, sheetOf, textOf, valueOf, withCells, withValue } from './sheets';
import { endOf } from './tree';
import { TYPES } from './types';

// The names of questions, groups and repeats, and every place where a form uses them.

/**
 * The scripts whose letters a name can have: those that the programs which read a form know in the name of an XML
 * element. Within them they refuse a few rare letters, which the converter reports.
 */
const SCRIPTS =
    'Latin Greek Cyrillic Armenian Hebrew Arabic Devanagari Bengali Gurmukhi Gujarati Oriya Tamil Telugu Kannada Malayalam Thai Lao Tibetan Georgian Hangul Hiragana Katakana Bopomofo Han'
        .split(' ')
        .map((script) => String.raw`\p{Script=${script}}`)
        .join('');
const LETTER = String.raw`(?![ৎঽ])(?=\p{L})[${SCRIPTS}]`;
const NAME = new RegExp(String.raw`^(?:_|${LETTER})(?:[-_.·]|${LETTER}|\p{M}|\p{Nd})*$`, 'u');

/** Whether the converter takes this as a name: letters, digits, _ - and . and no digit at the beginning. */
export const isName = (text: string): boolean => NAME.test(text);

/** Bangla in Latin letters. A consonant has an o after it unless a sign says something else. */
const VOWELS: Record<string, string> = {
    অ: 'o',
    আ: 'a',
    ই: 'i',
    ঈ: 'i',
    উ: 'u',
    ঊ: 'u',
    ঋ: 'ri',
    এ: 'e',
    ঐ: 'oi',
    ও: 'o',
    ঔ: 'ou',
    'া': 'a',
    'ি': 'i',
    'ী': 'i',
    'ু': 'u',
    'ূ': 'u',
    'ৃ': 'ri',
    'ে': 'e',
    'ৈ': 'oi',
    'ো': 'o',
    'ৌ': 'ou',
};
const CONSONANTS: Record<string, string> = {
    ক: 'k',
    খ: 'kh',
    গ: 'g',
    ঘ: 'gh',
    ঙ: 'ng',
    চ: 'ch',
    ছ: 'chh',
    জ: 'j',
    ঝ: 'jh',
    ঞ: 'n',
    ট: 't',
    ঠ: 'th',
    ড: 'd',
    ঢ: 'dh',
    ণ: 'n',
    ত: 't',
    থ: 'th',
    দ: 'd',
    ধ: 'dh',
    ন: 'n',
    প: 'p',
    ফ: 'f',
    ব: 'b',
    ভ: 'bh',
    ম: 'm',
    য: 'j',
    র: 'r',
    ল: 'l',
    শ: 'sh',
    ষ: 'sh',
    স: 's',
    হ: 'h',
    // The three with a dot, each as the one sign that composed() makes of it.
    '\u09DC': 'r',
    '\u09DD': 'rh',
    '\u09DF': 'y',
};
const HASANTA = '্';
const SIGNS: Record<string, string> = { 'ং': 'ng', 'ঃ': '', 'ঁ': '', ৎ: 't', [HASANTA]: '' };
const isBangla = (letter: string | undefined) => !!letter && /[ঁ-ৱ]/.test(letter);

function latinWord(word: string): string {
    const letters = [...word];
    return letters
        .map((letter, i) => {
            const before = letters[i - 1];
            const after = letters[i + 1];
            if (letter >= '০' && letter <= '৯') return String(letter.charCodeAt(0) - 0x9e6);
            const consonant = CONSONANTS[letter];
            if (!consonant) return VOWELS[letter] ?? SIGNS[letter] ?? letter;
            const sound = letter === 'য' && before === HASANTA ? 'y' : consonant;
            const vowelFollows = after === HASANTA || after === '়' || (!!after && /[া-ৌ]/.test(after));
            // At the end of a word it is silent, except after two consonants: নাম, but যুক্ত.
            const silent = !isBangla(after) && before !== HASANTA && before !== 'ং';
            return vowelFollows || silent ? sound : `${sound}o`;
        })
        .join('');
}

/** Letters that Unicode does not take apart into a plain one and an accent. */
const JOINED: Record<string, string> = { æ: 'ae', œ: 'oe', ø: 'o', đ: 'd', ł: 'l', ı: 'i', ß: 'ss' };
/** Programs for statistics cut longer names, or refuse them. */
const LONGEST = 32;

/**
 * A name in small Latin letters, made from a wording: "How old are you?" becomes how_old_are_you, and
 * "আপনার নাম কী?" aponar_nam_ki. The fallback is for a wording in letters that this cannot read. A name that is taken
 * gets a number.
 */
export function nameFrom(wording: string, taken: ReadonlySet<string>, fallback = 'question'): string {
    const latin = composed(wording)
        .replace(/<\/?[a-z][^>]*>/gi, ' ')
        .replace(/['’‘`]/g, '')
        .replace(/অ্যা/g, 'আ')
        .replace(/[ঁ-ৱ]+/g, latinWord)
        .toLowerCase()
        .replace(/[æœøđłıß]/g, (letter) => JOINED[letter]!)
        .normalize('NFKD')
        .replace(/\p{M}/gu, '');
    const words: string[] = latin.match(/[a-z0-9]+/g) ?? [];
    // Digits alone make a name only where nothing else was there: "10-20", but not "العمر 10".
    const readable = words.some((word) => /[a-z]/.test(word)) || !/\p{L}/u.test(latin);
    if (!words.length || !readable) words.unshift(fallback);
    if (/^\d/.test(words[0]!)) words[0] = `_${words[0]}`;
    let name = words[0]!.slice(0, LONGEST);
    for (const word of words.slice(1)) {
        if (name.length + 1 + word.length > LONGEST) break;
        name += `_${word}`;
    }
    return numbered(name, new Set([...taken].map((other) => other.toLowerCase())), LONGEST);
}

/** The name itself while it is free, or else with the next free number: age, age_2, age_3. */
export function numbered(name: string, taken: ReadonlySet<string>, longest = Infinity): string {
    if (!taken.has(name)) return name;
    const base = name.replace(/_\d+$/, '') || name;
    for (let n = 2; ; n++) {
        const end = `_${n}`;
        const next = base.slice(0, longest - end.length).replace(/_+$/, '') + end;
        if (!taken.has(next)) return next;
    }
}

const taken = new WeakMap<readonly SheetRow[], ReadonlySet<string>>();

/** The names that a new question cannot have: those of the form, and two that every form keeps for itself. */
export function takenNames(book: Workbook): ReadonlySet<string> {
    const sheet = sheetOf(book, 'survey');
    if (!sheet) return new Set(['meta', 'data']);
    let names = taken.get(sheet.rows);
    if (!names) {
        // Also those within a block of KoboToolbox, which is one item of the outline.
        const all = sheet.rows.map((row) => valueOf(sheet, row, 'name')).filter(Boolean);
        taken.set(sheet.rows, (names = new Set(['meta', 'data', ...all])));
    }
    return names;
}

/** A cell that uses the answer of a question. */
export interface Use {
    /** The question or group whose row it is; missing on other sheets. */
    id?: number;
    role: SheetRole;
    row: number;
    key: string;
    language: string | null;
}

const REFERENCE = /\$\{(last-saved#)?([^}]*)\}/g;

/** The names in a text, as ${name} or ${last-saved#name}. */
export const namesIn = (text: string): string[] =>
    text.includes('${') ? [...text.matchAll(REFERENCE)].map((found) => composed(found[2]!)) : [];

type Names = readonly (readonly [column: number, names: readonly string[]])[];
const NONE: Names = [];
const found = new WeakMap<SheetRow, Names>();

/** The names that a row uses, by column. Worked out once for each row, because most rows stay as they are. */
function namesOf(row: SheetRow): Names {
    let names = found.get(row);
    if (!names) {
        const all = row.cells.flatMap((cell, column) => {
            const inside = cell ? namesIn(textOf(cell)) : [];
            return inside.length ? [[column, inside] as const] : [];
        });
        found.set(row, (names = all.length ? all : NONE));
    }
    return names;
}

/** The sheets that make the form; the others are notes. */
const sheetsOf = (book: Workbook) => book.sheets.filter((sheet) => sheet.role !== 'other');

/** Every cell of the form with ${name} or ${last-saved#name}. */
export function usesOf(book: Workbook, name: string): readonly Use[] {
    const uses: Use[] = [];
    if (!name) return uses;
    for (const sheet of sheetsOf(book)) {
        sheet.rows.forEach((row, at) => {
            for (const [column, names] of namesOf(row)) {
                const meaning = names.includes(name) && columnsOf(sheet)[column];
                if (!meaning) continue;
                const id = sheet.role === 'survey' && outlineOf(book).byId.get(idOf(row))?.id;
                uses.push({ ...(id && { id }), role: sheet.role, row: at, ...meaning });
            }
        });
    }
    return uses;
}

/** The row with other names in its references; null keeps a name. It is the same row when nothing changes. */
export function withNames(row: SheetRow, rename: (name: string) => string | null): SheetRow {
    const names = namesOf(row);
    if (!names.some(([, inside]) => inside.some((name) => rename(name) !== null))) return row;
    const cells: Cell[] = row.cells.slice();
    for (const [column] of names) {
        const cell = cells[column]!;
        const text = typeof cell === 'string' ? cell : cell.v;
        const next = text.replace(REFERENCE, (whole, last: string | undefined, name: string) => {
            const to = rename(composed(name));
            return to === null ? whole : `\${${last ?? ''}${to}}`;
        });
        if (next !== text) cells[column] = next;
    }
    return withCells(row, cells);
}

/**
 * The one of several items with one name that a cell means: the one that shares most groups with it. Where that is
 * the same for two it is the first, because a name that is there twice was mostly given to the later one by mistake.
 */
function meant(items: readonly Item[], asker: Item | undefined): Item {
    const around = new Set<Item>();
    for (let item = asker?.parent; item; item = item.parent) around.add(item);
    const shared = (item: Item) => {
        let group = item.parent;
        while (group && !around.has(group)) group = group.parent;
        return group ? group.depth + 1 : 0;
    };
    return items.reduce((best, item) => (shared(item) > shared(best) ? item : best));
}

const FALLBACKS: Record<string, string> = {
    begin_group: 'group',
    begin_repeat: 'repeat',
    note: 'note',
    calculate: 'calculation',
    hidden: 'value',
    'csv-external': 'table',
    'xml-external': 'table',
};
/** The name for something without a wording: what the form fills in by itself is called what it is. */
export const fallbackFor = (type: string): string =>
    FALLBACKS[type] ?? (TYPES.get(type)?.family === 'hidden' ? type.replaceAll('-', '_') : 'question');

/** Columns that an export has anyway: a question with such a name would give a file with two of them. */
const EXPORTED = ['key', 'status', 'edits', 'deviceid', 'instanceid'];

/**
 * The names that were made here from the wording of an item, by its number, and the language of that wording. As long
 * as an item has one of them, its name can follow the wording.
 */
const made = new Map<number, { names: Set<string>; language?: string | null }>();

/** A name for an item, made from its wording and remembered as such. */
export function makeName(
    id: number,
    wording: string,
    fallback: string,
    taken: ReadonlySet<string>,
    language?: string | null,
): string {
    const wish = nameFrom(wording, new Set(), fallback);
    const name = nameFrom(
        EXPORTED.includes(wish) && wish !== fallback ? `${wish}_answer` : wording,
        taken,
        fallback,
    );
    const known = made.get(id) ?? { names: new Set() };
    known.names.add(name);
    if (language !== undefined && wording.trim()) known.language ??= language;
    made.set(id, known);
    return name;
}

/** Whether the name of an item was made here, and in which language the wording was. */
export function madeFrom(id: number, name: string): { language?: string | null } | null {
    const known = made.get(id);
    return known?.names.has(name) ? known : null;
}

/**
 * Gives an item another name, and every reference to it too. Where several items have the old name, the references
 * that mean another one stay.
 */
export function renameItem(book: Workbook, id: number, to: string): Workbook {
    const outline = outlineOf(book);
    const item = outline.byId.get(id);
    if (!item || item.name === to) return book;
    made.delete(id);
    const from = item.name;
    let next = withValue(book, 'survey', item.row, 'name', to);
    // Some write the name of a group behind its end as well.
    const end = endOf(book, item);
    const sheet = sheetOf(next, 'survey')!;
    if (end >= 0 && from && valueOf(sheet, sheet.rows[end], 'name') === from)
        next = withValue(next, 'survey', end, 'name', to);
    if (!from || !to) return next;
    const items = outline.byName.get(from)!;
    const rename = (name: string) => (name === from ? to : null);
    return {
        ...next,
        sheets: next.sheets.map((s) => {
            if (s.role === 'other') return s;
            let changed = false;
            const rows = s.rows.map((row) => {
                const asker = s.role === 'survey' ? outline.byId.get(idOf(row)) : undefined;
                if (items.length > 1 && meant(items, asker) !== item) return row;
                const other = withNames(row, rename);
                if (other !== row) changed = true;
                return other;
            });
            return changed ? { ...s, rows } : s;
        }),
    };
}
