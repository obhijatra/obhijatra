// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Sheet, SheetRow, Workbook } from '@/converter/types';
import { type Item, outlineOf } from './outline';
import { columnsOf, sheetOf, textOf, valueOf } from './sheets';

// What is different between two states of a form, for people to read when two of them have changed it.

export interface Differences {
    /** Each question or group by its wording, or by its name when it has none. */
    added: readonly string[];
    removed: readonly string[];
    changed: readonly string[];
    /** The same questions in another order, or in another group. */
    order: boolean;
    /** Lists of choices, by name. */
    lists: readonly string[];
    /** The settings, or a sheet that is neither of these. */
    settings: boolean;
}

export const isSame = (d: Differences): boolean =>
    !d.order && !d.settings && !(d.added.length + d.removed.length + d.changed.length + d.lists.length);

export function differences(from: Workbook, to: Workbook): Differences {
    const old = entriesOf(from);
    const now = entriesOf(to);
    const before = partnersOf(old, now);
    const stayed = now.filter((entry) => before.has(entry));
    const kept = new Set(before.values());
    const parentOf = ({ item }: Entry) => item.parent?.name ?? '';
    return {
        added: now.filter((entry) => !before.has(entry)).map(titleOf),
        removed: old.filter((entry) => !kept.has(entry)).map(titleOf),
        changed: stayed.filter((entry) => !sameRows(before.get(entry)!, entry)).map(titleOf),
        order:
            stayed.some((entry) => parentOf(before.get(entry)!) !== parentOf(entry)) ||
            stayed.some((entry, i) => i > 0 && before.get(entry)!.at < before.get(stayed[i - 1]!)!.at),
        lists: listsThatDiffer(from, to),
        settings: othersDiffer(from, to),
    };
}

/** A question, or a group without what is in it. */
interface Entry {
    item: Item;
    at: number;
    sheet: Sheet;
    rows: readonly SheetRow[];
}

function entriesOf(book: Workbook): Entry[] {
    const sheet = sheetOf(book, 'survey');
    return outlineOf(book).all.map((item, at) => ({
        item,
        at,
        sheet: sheet!,
        rows: sheet!.rows.slice(item.row, item.kind === 'block' ? item.last + 1 : item.row + 1),
    }));
}

/**
 * Which of the old ones each new one was. On one page a question is known by the number of its row, also under
 * another name; what comes from the server is known by its name.
 */
function partnersOf(old: readonly Entry[], now: readonly Entry[]): Map<Entry, Entry> {
    const pairs = new Map<Entry, Entry>();
    const left = new Set(old);
    const pair = (keyOf: (entry: Entry) => string | number) => {
        const byKey = new Map<string | number, Entry[]>();
        for (const entry of left) {
            const key = keyOf(entry);
            const same = byKey.get(key);
            if (same) same.push(entry);
            else if (key) byKey.set(key, [entry]);
        }
        for (const entry of now) {
            const partner = pairs.has(entry) ? undefined : byKey.get(keyOf(entry))?.shift();
            if (!partner) continue;
            pairs.set(entry, partner);
            left.delete(partner);
        }
    };
    pair((entry) => entry.item.id);
    pair((entry) => entry.item.name);
    pair((entry) => (entry.item.name ? '' : contentOf(entry.sheet, entry.rows)));
    return pairs;
}

const sameRows = (a: Entry, b: Entry): boolean =>
    (a.sheet.columns === b.sheet.columns &&
        a.rows.length === b.rows.length &&
        a.rows.every((row, i) => row === b.rows[i])) ||
    contentOf(a.sheet, a.rows) === contentOf(b.sheet, b.rows);

/** What stands in some rows, whatever the order of the columns and however their headers are spelt. */
function contentOf(sheet: Sheet, rows: readonly SheetRow[]): string {
    const columns = columnsOf(sheet);
    return JSON.stringify(
        rows.map((row) =>
            row.cells
                .flatMap((cell, i) => {
                    const text = textOf(cell);
                    const column = columns[i];
                    return text ? [[column?.key ?? '', column?.language ?? '', text].join('\u0001')] : [];
                })
                .sort(),
        ),
    );
}

function titleOf({ sheet, rows, item }: Entry): string {
    return valueOf(sheet, rows[0], 'label') || item.name || item.type;
}

function listsThatDiffer(from: Workbook, to: Workbook): string[] {
    const [old, now] = [listsOf(from), listsOf(to)];
    return [...new Set([...old.keys(), ...now.keys()])].filter((list) => old.get(list) !== now.get(list));
}

function listsOf(book: Workbook): Map<string, string> {
    const lists = new Map<string, SheetRow[]>();
    const sheet = sheetOf(book, 'choices');
    for (const row of sheet?.rows ?? []) {
        const list = valueOf(sheet!, row, 'list_name');
        if (!list) continue;
        const rows = lists.get(list);
        if (rows) rows.push(row);
        else lists.set(list, [row]);
    }
    return new Map([...lists].map(([list, rows]) => [list, contentOf(sheet!, rows)]));
}

/** Rows without content count for nothing: an Excel program may add or drop them. */
function othersDiffer(from: Workbook, to: Workbook): boolean {
    const others = (book: Workbook) =>
        book.sheets
            .filter(({ role }) => role !== 'survey' && role !== 'choices')
            .map((sheet) => [
                sheet.role,
                sheet.name,
                contentOf(
                    sheet,
                    sheet.rows.filter((r) => r.cells.length),
                ),
            ])
            .filter(([, , content]) => content !== '[]')
            .map((parts) => parts.join('\u0002'))
            .sort()
            .join('\u0003');
    return others(from) !== others(to);
}
