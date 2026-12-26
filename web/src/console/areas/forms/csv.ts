// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import type { Sheet, SheetRole, Workbook } from '@/converter/types';

// Not every program can write an Excel workbook. A form can also come as text files, one for each
// sheet: survey.csv, choices.csv and, if the form has them, settings.csv and the others.

const ROLES = ['survey', 'choices', 'settings', 'external_choices', 'entities'] as const;

/** Which sheet a file holds: "choices.csv", or "Household - choices.csv" as Google Sheets saves it. */
export function sheetOf(fileName: string): { role: SheetRole; book: string } | null {
    const base = fileName.replace(/\.csv$/i, '');
    if (base === fileName) return null;
    const role = ROLES.find((r) => new RegExp(`(^|[\\s_-])${r}$`, 'i').test(base));
    // "external_choices" also ends in "choices".
    const found = role === 'choices' && /external_choices$/i.test(base) ? 'external_choices' : role;
    return found ? { role: found, book: base.slice(0, -found.length).replace(/[\s_-]+$/, '') } : null;
}

/** The rows of a text file with commas, semicolons or tabs between the cells. */
export function readCsv(text: string): string[][] {
    const s = text.replace(/^\uFEFF/, '');
    const comma = separator(s);
    const rows: string[][] = [];
    let row: string[] = [];
    let cell = '';
    let quoted = false;
    const endCell = () => {
        row.push(cell);
        cell = '';
    };
    const endRow = () => {
        endCell();
        rows.push(row);
        row = [];
    };
    for (let i = 0; i < s.length; i++) {
        const c = s[i]!;
        if (quoted) {
            if (c !== '"') cell += c;
            else if (s[i + 1] === '"') cell += s[++i];
            else quoted = false;
        } else if (c === '"' && cell === '') quoted = true;
        else if (c === comma) endCell();
        else if (c === '\n' || c === '\r') {
            if (c === '\r' && s[i + 1] === '\n') i++;
            endRow();
        } else cell += c;
    }
    if (cell !== '' || row.length) endRow();
    return rows;
}

/** Excel writes semicolons where the comma stands in numbers. The first line shows which it was. */
function separator(text: string): string {
    const line = /^[^\r\n]*/.exec(text)![0].replace(/"[^"]*"/g, '');
    const count = (c: string) => line.split(c).length;
    return [',', ';', '\t'].reduce((best, c) => (count(c) > count(best) ? c : best));
}

/** Puts the text files of one form together as the workbook they could have been. */
export function workbookOf(name: string, sheets: { role: SheetRole; text: string }[]): Workbook {
    const order = (s: { role: SheetRole }) => ROLES.findIndex((r) => r === s.role);
    return {
        schema: 'obhijatra-workbook/1',
        fileName: `${name}.xlsx`,
        sheets: [...sheets].sort((a, b) => order(a) - order(b)).map(({ role, text }) => sheet(role, text)),
    };
}

function sheet(role: SheetRole, text: string): Sheet {
    const [head = [], ...rest] = readCsv(text);
    const cells = (row: string[]) => {
        const all = row.map((c) => (c === '' ? null : c));
        while (all.length && all.at(-1) === null) all.pop();
        return all;
    };
    const rows = rest.map((r) => ({ cells: cells(r) }));
    while (rows.length && !rows.at(-1)!.cells.length) rows.pop();
    const wide = Math.max(cells(head).length, ...rows.map((r) => r.cells.length));
    const columns = Array.from({ length: wide }, (_, i) => ({ header: head[i] || null }));
    return { name: role, role, columns, rows };
}
