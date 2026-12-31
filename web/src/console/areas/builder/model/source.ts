// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { setSource } from './choices';
import { fitted } from './files';
import { type Item, outlineOf } from './outline';
import { sheetOf, valueOf, withValue } from './sheets';

// Where the choices of a question come from.

/**
 * list: the sheet "choices"; file: a table that goes along with the form, also a shared list of the project; repeat:
 * what people have answered in a repeat; external: the sheet "external_choices", an older way to have long lists.
 */
export type Source = 'list' | 'file' | 'repeat' | 'external';

const FILE = /_from_file$/;
export const isFileOfChoices = (name: string): boolean => /\.(csv|xml|geojson)$/i.test(name);

/**
 * The name for a table that the type of a question can say: without spaces, and with one dot. Signs such as an
 * apostrophe would break the formulas that read the table.
 */
export function tableName(name: string): string {
    const dot = name.lastIndexOf('.');
    const words = name.slice(0, dot).match(/[\p{L}\p{M}\p{N}\p{Join_Control}_-]+/gu) ?? ['choices'];
    return fitted(words.join('_') + name.slice(dot).toLowerCase()).join('');
}

export const sourceOf = ({ type, list }: Item): Source =>
    type === 'select_one_external'
        ? 'external'
        : FILE.test(type)
          ? 'file'
          : list.startsWith('${')
            ? 'repeat'
            : 'list';

/** The name of the question whose answers are the choices: "child" for ${child}. */
export const repeatedIn = (list: string): string =>
    /^\$\{\s*(?:last-saved#)?([^}\s]+)\s*\}$/.exec(list)?.[1] ?? '';

/** Lets the choices of a question come from somewhere else. `from` is the list, the file or the question. */
export function chooseSource(
    book: Workbook,
    id: number,
    kind: Exclude<Source, 'external'>,
    from: string,
): Workbook {
    const item = outlineOf(book).byId.get(id);
    if (!item) return book;
    const list = kind === 'repeat' ? `\${${from}}` : from;
    const plain = item.type.replace(FILE, '').replace(/_external$/, '');
    // A ranking has no type of its own for files; its choices always stand in the form.
    const type = kind === 'file' && plain !== 'rank' ? `${plain}_from_file` : plain;
    const next = setSource(book, id, {
        list,
        ...(type !== item.type && { type }),
        ...(kind !== 'list' && { other: false }),
    });
    if (kind === 'file' || !FILE.test(item.type)) return next;
    // Which columns of the file hold the code and the wording says nothing about a list.
    const sheet = sheetOf(next, 'survey')!;
    const parameters = valueOf(sheet, sheet.rows[item.row], 'parameters');
    const left = parameters.replace(/(^|\s)(?:value|label)\s*=\s*\S+/g, '').trim();
    return withValue(next, 'survey', item.row, 'parameters', left);
}

/** The questions inside a repeat whose answers can be choices for this one: those that people write or work out. */
export function repeatedAnswers(book: Workbook, item: Item): Item[] {
    const around = new Set<Item>();
    for (let one = item.parent; one; one = one.parent) around.add(one);
    return outlineOf(book).all.filter((x) => {
        if (!x.name || !['text', 'calculate', 'barcode', 'integer'].includes(x.type)) return false;
        for (let one = x.parent; one; one = one.parent) if (one.kind === 'repeat') return !around.has(one);
        return false;
    });
}
