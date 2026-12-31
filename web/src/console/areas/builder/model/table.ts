// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

// Tables as spreadsheet programs put them into the clipboard: tabs between the cells, a line for each row, and
// quotes around a cell that has a tab, a line break or a quote in it.

/** Empty lines are left out. A row can be shorter than the others. */
export function readTable(text: string): string[][] {
    const rows: string[][] = [];
    let row: string[] = [];
    let cell = '';
    let quoted = false;
    const endCell = () => {
        row.push(cell.trim());
        cell = '';
    };
    const endRow = () => {
        endCell();
        if (row.some(Boolean)) rows.push(row);
        row = [];
    };
    const s = text.replace(/^\uFEFF/, '').replace(/\r\n?/g, '\n');
    for (let i = 0; i < s.length; i++) {
        const c = s[i]!;
        if (quoted) {
            if (c !== '"') cell += c;
            else if (s[i + 1] === '"') cell += s[++i];
            else quoted = false;
        } else if (c === '"' && !cell && closes(s, i)) quoted = true;
        else if (c === '\t') endCell();
        else if (c === '\n') endRow();
        else cell += c;
    }
    endRow();
    return rows;
}

/** Whether a quote at the beginning of a cell has its partner at the end of one. Otherwise it is only a sign. */
const closes = (s: string, at: number): boolean => /^"(?:[^"]|"")*"(?=[\t\n]|$)/.test(s.slice(at));

export const writeTable = (rows: readonly (readonly string[])[]): string =>
    rows
        .map((row) =>
            row.map((cell) => (/[\t\n\r"]/.test(cell) ? `"${cell.replaceAll('"', '""')}"` : cell)).join('\t'),
        )
        .join('\n');
