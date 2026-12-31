// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Workbook } from '@/converter/types';
import { takenNames } from './names';
import { type Item, outlineOf } from './outline';
import {
    columnsOf,
    insertRows,
    newRow,
    removeRows,
    sheetOf,
    textOf,
    valueOf,
    withRole,
    withValue,
} from './sheets';

// The settings of a form stand in the first row of the sheet "settings"; the converter reads no other.

export function settingOf(book: Workbook, key: string): string {
    const sheet = sheetOf(book, 'settings');
    return sheet ? valueOf(sheet, sheet.rows[0], key) : '';
}

export function setSetting(book: Workbook, key: string, text: string): Workbook {
    if (settingOf(book, key) === text) return book;
    const whole = withRole(book, 'settings');
    const rows = sheetOf(whole, 'settings')!.rows;
    return withValue(
        rows.length ? whole : insertRows(whole, 'settings', 0, [newRow()]),
        'settings',
        0,
        key,
        text,
    );
}

/** The settings that the form has, in the order of the sheet: the names of their columns, and as somebody wrote them. */
export function settingsIn(book: Workbook): { key: string; header: string }[] {
    const sheet = sheetOf(book, 'settings');
    if (!sheet) return [];
    const headers = new Map<string, string>();
    columnsOf(sheet).forEach((c, i) => {
        if (c && !headers.has(c.key)) headers.set(c.key, textOf(sheet.columns[i]!.header));
    });
    return [...headers].map(([key, header]) => ({ key, header }));
}

/** What a form can write into a record by itself, in the order in which the page offers it. */
export const KEPT = [
    'start',
    'end',
    'today',
    'username',
    'deviceid',
    'phonenumber',
    'email',
    'start-geopoint',
    'audit',
] as const;
export type Kept = (typeof KEPT)[number];

/** Older ways to write these types. */
const ALSO: Record<string, Kept> = {
    'start time': 'start',
    'get start time': 'start',
    'end time': 'end',
    'get end time': 'end',
    'get today': 'today',
    'device id': 'deviceid',
    'get device id': 'deviceid',
    'uri:deviceid': 'deviceid',
    'phone number': 'phonenumber',
    'get phone number': 'phonenumber',
    'uri:phonenumber': 'phonenumber',
    'uri:username': 'username',
    'uri:email': 'email',
    'text audit': 'audit',
};
const kept = (item: Item): string => ALSO[item.type] ?? item.type;

/** Whether the form fills it in by itself. */
export const isFilledIn = (item: Item): boolean => (KEPT as readonly string[]).includes(kept(item));

/** The questions that the form fills in by itself with this, normally none or one. */
export const keptItems = (book: Workbook, type: string): readonly Item[] =>
    outlineOf(book).all.filter((item) => !item.disabled && kept(item) === type);

/** Whether the form fills in a question of this type by itself: start, end, today, deviceid… */
export const isKept = (book: Workbook, type: string): boolean => keptItems(book, type).length > 0;

/** Adds the question behind the others of its kind at the top of the form, or takes it away. */
export function keep(book: Workbook, type: string, on: boolean): Workbook {
    const there = keptItems(book, type);
    if (on === there.length > 0) return book;
    if (!on) return there.reduceRight((b, item) => removeRows(b, 'survey', item.row), book);
    const whole = withRole(book, 'survey');
    const items = outlineOf(whole).all;
    const first = items.findIndex((item) => !isFilledIn(item));
    const last = items[(first < 0 ? items.length : first) - 1];
    const at = last ? last.row + 1 : (items[0]?.row ?? 0);
    const taken = takenNames(whole);
    // The log of a form has to be called "audit".
    let name = type.replaceAll('-', '_');
    for (let n = 2; taken.has(name); n++) name = `${type.replaceAll('-', '_')}_${n}`;
    const next = withValue(insertRows(whole, 'survey', at, [newRow()]), 'survey', at, 'type', type);
    return withValue(next, 'survey', at, 'name', name);
}
