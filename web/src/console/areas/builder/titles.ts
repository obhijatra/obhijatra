// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Column, Sheet, SheetRow, Workbook } from '@/converter/types';
import type { Item } from './model/outline';
import { KEPT } from './model/settings';
import { sheetOf, valueOf } from './model/sheets';
import { typeName } from './typeWords';
import { b } from './words';

// How questions and groups are called on the page: by their wording, in few words.

/** Wording on one line, without what makes it bold or large. An answer in it is shown by its question's name. */
export const oneLine = (wording: string): string =>
    wording
        .replace(/\$\{\s*(?:last-saved#)?([^}\s]*)\s*\}/g, '[$1]')
        .replace(/<\/?[a-z][^>]*>/gi, ' ')
        .replace(/^\s*(?:#{1,6}|[-+*])\s+/gm, '')
        .replace(/\[([^\]]+)\]\(([^)\s]+)\)/g, '$1')
        .replace(/(\*\*|__)(?=\S)(.+?)(?<=\S)\1/g, '$2')
        .replace(/(?<![\p{L}\p{N}*_])([*_])(?=\S)(.+?)(?<=\S)\1(?![\p{L}\p{N}*_])/gu, '$2')
        .replace(/\s+/g, ' ')
        .trim();

interface Title {
    columns: readonly Column[];
    language: string | null;
    wording: string;
}
const titles = new WeakMap<SheetRow, Title>();

/** The wording of an item in this language, or else in any other one; empty when it has none. */
export function wordingOf(book: Workbook, item: Item, language: string | null): string {
    const sheet = sheetOf(book, 'survey');
    const row = sheet?.rows[item.row];
    if (!sheet || !row) return '';
    const known = titles.get(row);
    if (known && known.columns === sheet.columns && known.language === language) return known.wording;
    const wording = oneLine(valueOf(sheet, row, 'label', language) || valueOf(sheet, row, 'label'));
    titles.set(row, { columns: sheet.columns, language, wording });
    return wording;
}

/** Written into every record without asking anybody: the settings of the form turn it on and off. */
export const isKept = (item: Item): boolean => (KEPT as readonly string[]).includes(item.type);

/** How an item is called: by its wording, or else by its name. What is kept has the name of its type. */
export function titleOf(book: Workbook, item: Item | undefined, language: string | null): string {
    if (!item) return '';
    if (item.kind === 'stray') return b('stray');
    return (
        wordingOf(book, item, language) ||
        (isKept(item) && typeName(item.type)) ||
        item.name ||
        b(item.kind === 'question' ? 'no_wording' : 'group_no_wording')
    );
}

interface Signs {
    columns: readonly Column[];
    of: { required: boolean; condition: boolean };
}
const signs = new WeakMap<SheetRow, Signs>();

/** What the outline shows with small signs. */
export function signsOf(sheet: Sheet, item: Item): Signs['of'] {
    const row = sheet.rows[item.row]!;
    const known = signs.get(row);
    if (known?.columns === sheet.columns) return known.of;
    const required = valueOf(sheet, row, 'required');
    const of = {
        required: !!required && !/^(?:no|false|false\(\))$/i.test(required),
        condition: !!valueOf(sheet, row, 'relevant'),
    };
    signs.set(row, { columns: sheet.columns, of });
    return of;
}
