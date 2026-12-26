// SPDX-FileCopyrightText: 2026 Aninda Studio (GRU953)
// SPDX-License-Identifier: PolyForm-Noncommercial-1.0.0 OR LicenseRef-Obhijatra-Commercial

import { ApiError } from '@/lib/api/client';
import { clockSerial, daySerial, momentSerial } from './serial';
import { type Cell, keeps, Names, type Table } from './tables';
import { ZipFile } from './zip';

// Writes tables as CSV or as a spreadsheet (ISO/IEC 29500), like the server's (package export in
// server/, csv.go and xlsx.go).

export interface Sheets {
    row(table: Table, cells: readonly Cell[]): void;
    end(): Promise<Blob>;
}

/** Collects small pieces of text, so that each is not packed on its own. */
class Text {
    private pieces: string[] = [];
    private length = 0;
    constructor(private readonly give: (text: string, last?: boolean) => void) {}
    write(text: string): void {
        this.pieces.push(text);
        this.length += text.length;
        if (this.length > 64_000) this.flush();
    }
    flush(last = false): void {
        this.give(this.pieces.join(''), last);
        this.pieces = [];
        this.length = 0;
    }
}

// CSV

/** Numbers, also those of telephones. */
const HARMLESS = /^[+-]?\d[\d .]*$/;
const FORMULA = /^['"]*[=+\-@]/;

/**
 * Keeps spreadsheets from taking what somebody typed for a formula, which could send data elsewhere.
 * In many countries they split a file at semicolons, whatever it was written with; the reasons for the
 * rest are with the server's (package csvguard in server/).
 */
export function guard(text: string): string {
    const out = text
        .split(/([;\t\r\n])/)
        .map((part) => (FORMULA.test(part) && !HARMLESS.test(part) ? `'${part}` : part))
        .join('');
    return /^'*[\t\r\n]/.test(text) ? `'${out}` : out;
}
const quoted = (text: string) => (/[",\r\n]|^\s/.test(text) ? `"${text.replaceAll('"', '""')}"` : text);

/** One CSV file, or a ZIP with one for each table. */
export class CsvFiles implements Sheets {
    private readonly zip: ZipFile | null;
    private readonly files = new Map<Table, Text>();
    private readonly parts: string[] = [];

    /** `mark` is what Excel needs at the beginning of a file to read it as UTF-8. */
    constructor(tables: readonly Table[], mark: boolean) {
        const zip = (this.zip = tables.length > 1 ? new ZipFile() : null);
        for (const table of tables) {
            const file = new Text(zip ? zip.text(`${table.name}.csv`) : (text) => this.parts.push(text));
            this.files.set(table, file);
            if (mark) file.write('\uFEFF');
            this.line(
                file,
                table.columns.map((c) => ({ kind: 'text', text: c.name })),
            );
        }
    }
    private line(file: Text, cells: readonly Cell[]): void {
        const say = (c: Cell) => (c ? quoted(c.kind === 'text' ? guard(c.text) : c.text) : '');
        file.write(`${cells.map(say).join(',')}\n`);
    }
    row(table: Table, cells: readonly Cell[]): void {
        this.line(this.files.get(table)!, cells);
    }
    async end(): Promise<Blob> {
        for (const file of this.files.values()) file.flush(true);
        return this.zip ? await this.zip.end() : new Blob(this.parts, { type: 'text/csv;charset=utf-8' });
    }
}

// XLSX

const MOST_COLUMNS = 16_384;
const MOST_ROWS = 1_048_576;
const LONGEST = 32_767;
const NAME = 31;
const HEAD = '<?xml version="1.0" encoding="UTF-8" standalone="yes"?>\n';
const MAIN = 'http://schemas.openxmlformats.org/spreadsheetml/2006/main';
const PACKAGE = 'http://schemas.openxmlformats.org/package/2006';
const DOCUMENT = 'http://schemas.openxmlformats.org/officeDocument/2006/relationships';
const TYPES = 'application/vnd.openxmlformats-officedocument.spreadsheetml';

/** Cell styles, in the order of the cellXfs in STYLES. */
const STYLE = { head: 1, date: 2, moment: 3, time: 4, line: 0 } as const;

const escaped = (text: string) =>
    text
        // Characters that XML does not allow, and halves of one that takes two places.
        .replace(/[^\t\n\r\u0020-\uD7FF\uE000-\uFFFD\u{10000}-\u{10FFFF}]/gu, '\uFFFD')
        .replace(
            /[&<>"\r]/g,
            (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', '\r': '&#13;' })[c]!,
        );

/** Turns 0, 25, 26 into A, Z, AA. */
export function columnName(i: number): string {
    let name = '';
    for (let n = i + 1; n > 0; n = Math.floor((n - 1) / 26))
        name = String.fromCharCode(65 + ((n - 1) % 26)) + name;
    return name;
}

interface Sheet {
    name: string;
    text: Text;
    rows: number;
}

export class Workbook implements Sheets {
    private readonly zip = new ZipFile();
    private readonly names = new Names('history');
    private readonly sheets: Sheet[] = [];
    private readonly open = new Map<Table, Sheet>();

    /** `cut` ends a text that is longer than a cell can hold. */
    constructor(
        tables: readonly Table[],
        private readonly cut: string,
    ) {
        if (tables.some((t) => t.columns.length > MOST_COLUMNS))
            throw new ApiError(400, 'invalid', { fields: 'too_many' });
        for (const table of tables) this.begin(table);
    }

    private begin(table: Table): Sheet {
        const text = new Text(this.zip.text(`xl/worksheets/sheet${this.sheets.length + 1}.xml`));
        const sheet = { name: this.sheetName(table.name), text, rows: 0 };
        this.sheets.push(sheet);
        this.open.set(table, sheet);
        const chosen = this.sheets.length === 1 ? ' tabSelected="1"' : '';
        text.write(
            `${HEAD}<worksheet xmlns="${MAIN}"><sheetViews><sheetView${chosen} workbookViewId="0">` +
                '<pane ySplit="1" topLeftCell="A2" activePane="bottomLeft" state="frozen"/></sheetView></sheetViews>' +
                `<cols><col min="1" max="${table.columns.length}" width="18" customWidth="1"/></cols><sheetData>`,
        );
        this.write(
            sheet,
            table.columns.map((c) => ({ kind: 'text', text: c.name })),
            STYLE.head,
        );
        return sheet;
    }

    private sheetName(name: string): string {
        for (let i = 1; ; i++) {
            const end = i > 1 ? ` (${i})` : '';
            const free = name.slice(0, NAME - end.length) + end;
            if (!this.names.has(free)) return this.names.take(free);
        }
    }

    private write(sheet: Sheet, cells: readonly Cell[], style = 0): void {
        const n = ++sheet.rows;
        let row = `<row r="${n}">`;
        cells.forEach((c, i) => {
            if (c) row += this.cell(`${columnName(i)}${n}`, c, style);
        });
        sheet.text.write(`${row}</row>`);
    }

    private cell(at: string, { kind, text }: NonNullable<Cell>, style: number): string {
        let value: string | null = null;
        if (kind === 'number') value = keeps(text) ? text : null;
        else if (kind === 'date') value = daySerial(text);
        else if (kind === 'moment') value = momentSerial(text);
        else if (kind === 'time') value = clockSerial(text);
        const look = kind === 'text' || kind === 'number' ? style : value === null ? 0 : STYLE[kind];
        const s = look ? ` s="${look}"` : '';
        if (value !== null) return `<c r="${at}"${s}><v>${value}</v></c>`;
        return `<c r="${at}" t="inlineStr"${s}><is><t xml:space="preserve">${this.words(text)}</t></is></c>`;
    }

    /** Text for a cell: not too long, and nothing that would be read as an escape. */
    private words(text: string): string {
        let t = text.replaceAll('\r\n', '\n');
        if (t.length > LONGEST) t = t.slice(0, LONGEST - this.cut.length) + this.cut;
        return escaped(t.replace(/_x[0-9A-Fa-f]{4}_/g, '_x005F$&'));
    }

    row(table: Table, cells: readonly Cell[]): void {
        let sheet = this.open.get(table)!;
        // A full sheet is continued on another.
        if (sheet.rows >= MOST_ROWS) {
            this.close(sheet);
            sheet = this.begin(table);
        }
        this.write(sheet, cells);
    }

    private close(sheet: Sheet): void {
        sheet.text.write('</sheetData></worksheet>');
        sheet.text.flush(true);
    }

    async end(): Promise<Blob> {
        for (const sheet of this.open.values()) this.close(sheet);
        const each = (of: (sheet: Sheet, n: number) => string) =>
            this.sheets.map((s, i) => of(s, i + 1)).join('');
        const relation = (id: string, type: string, target: string) =>
            `<Relationship Id="${id}" Type="${DOCUMENT}/${type}" Target="${target}"/>`;
        const parts = {
            'xl/styles.xml': STYLES,
            'xl/workbook.xml':
                `<workbook xmlns="${MAIN}" xmlns:r="${DOCUMENT}"><sheets>` +
                each((s, n) => `<sheet name="${escaped(s.name)}" sheetId="${n}" r:id="rId${n}"/>`) +
                '</sheets></workbook>',
            'xl/_rels/workbook.xml.rels':
                `<Relationships xmlns="${PACKAGE}/relationships">` +
                each((_, n) => relation(`rId${n}`, 'worksheet', `worksheets/sheet${n}.xml`)) +
                relation(`rId${this.sheets.length + 1}`, 'styles', 'styles.xml') +
                '</Relationships>',
            '_rels/.rels':
                `<Relationships xmlns="${PACKAGE}/relationships">` +
                relation('rId1', 'officeDocument', 'xl/workbook.xml') +
                '</Relationships>',
            '[Content_Types].xml':
                `<Types xmlns="${PACKAGE}/content-types">` +
                '<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>' +
                '<Default Extension="xml" ContentType="application/xml"/>' +
                `<Override PartName="/xl/workbook.xml" ContentType="${TYPES}.sheet.main+xml"/>` +
                `<Override PartName="/xl/styles.xml" ContentType="${TYPES}.styles+xml"/>` +
                each(
                    (_, n) =>
                        `<Override PartName="/xl/worksheets/sheet${n}.xml" ContentType="${TYPES}.worksheet+xml"/>`,
                ) +
                '</Types>',
        };
        for (const [name, content] of Object.entries(parts)) this.zip.text(name)(HEAD + content, true);
        return (await this.zip.end()).slice(0, undefined, `${TYPES}.sheet`);
    }
}

const xf = (format: number, font: number, more = '') =>
    `<xf numFmtId="${format}" fontId="${font}" fillId="0" borderId="0" xfId="0"${more}/>`;
const STYLES =
    `<styleSheet xmlns="${MAIN}"><numFmts count="3"><numFmt numFmtId="164" formatCode="yyyy\\-mm\\-dd"/>` +
    '<numFmt numFmtId="165" formatCode="yyyy\\-mm\\-dd\\ hh:mm:ss"/><numFmt numFmtId="166" formatCode="hh:mm:ss"/></numFmts>' +
    '<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>' +
    '<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>' +
    '<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>' +
    '<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>' +
    `<cellXfs count="5">${xf(0, 0)}${xf(0, 1, ' applyFont="1"')}` +
    `${[164, 165, 166].map((f) => xf(f, 0, ' applyNumberFormat="1"')).join('')}</cellXfs>` +
    '<cellStyles count="1"><cellStyle name="Normal" xfId="0" builtinId="0"/></cellStyles></styleSheet>';
